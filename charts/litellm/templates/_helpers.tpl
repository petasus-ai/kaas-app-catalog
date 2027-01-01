{{- define "litellm.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "litellm.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "litellm.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "litellm.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /*
LiteLLM's configuration file. Keys and passwords are the names of environment variables, never
values: MODEL_<n>_API_KEY is the key of the n-th model's server.
*/ -}}
{{- define "litellm.config" -}}
{{- $models := list }}
{{- range $i, $m := .Values.models }}
{{- $params := dict "model" ($m.model | default (printf "hosted_vllm/%s" $m.name)) }}
{{- if $m.baseURL }}{{ $_ := set $params "api_base" $m.baseURL }}{{ end }}
{{- if ($m.apiKeySecret | default dict).name }}{{ $_ := set $params "api_key" (printf "os.environ/MODEL_%d_API_KEY" $i) }}{{ end }}
{{- $models = append $models (dict "model_name" $m.name "litellm_params" $params) }}
{{- end }}
{{- $general := dict "master_key" "os.environ/LITELLM_MASTER_KEY" "store_model_in_db" true "database_connection_pool_limit" (int .Values.database.poolLimit) }}
{{- if gt (int .Values.requestLog.days) 0 }}
{{- $_ := set $general "maximum_spend_logs_retention_period" (printf "%dd" (int .Values.requestLog.days)) }}
{{- /* A run deletes 500 000 rows at most: once a day, which is LiteLLM's own choice, six calls a second would outgrow it. */}}
{{- $_ := set $general "maximum_spend_logs_retention_interval" "1h" }}
{{- end }}
{{- with .Values.valkey }}
{{- if .host }}
{{- $redis := dict "host" .host "port" (int .port) }}
{{- if .passwordSecret.name }}{{ $_ := set $redis "password" "os.environ/VALKEY_PASSWORD" }}{{ end }}
{{- $_ := set $general "coordination_redis" $redis }}
{{- end }}
{{- end }}
{{- /* The number of a call in the body of its error too, by which the log of calls has it. */}}
{{- $_ := set $general "include_call_id_in_error_body" true }}
{{- /*
LiteLLM takes a 404 as a sign that the model is gone, and gives it no calls for some seconds. But the model's
server also answers 404 to a call it does not know, such as a chat with an embedding model, so anybody who may
use a model could keep it from all others. No number of them pauses it now. What else pauses a model stays.

LiteLLM counts a request before it sends it, and leaves out the models of a name that are too short for it
(max_input_tokens in their model_info). It counts off its event loop, and only where a length is known.
*/}}
{{- $router := dict "allowed_fails_policy" (dict "NotFoundErrorAllowedFails" 1000000) "enable_pre_call_checks" true }}
{{- $config := mergeOverwrite (dict "model_list" $models "general_settings" $general "router_settings" $router) (deepCopy .Values.config) }}
{{- /* The callbacks of files/petasus_*.py, one by one in their order, before those of config, which would take
the place of a list here: petasus_hooks takes the workspace's salt out of what a logger such as Langfuse gets. */}}
{{- $settings := $config.litellm_settings | default dict }}
{{- $callbacks := list "petasus_errors.handler" "petasus_hooks.handler" "petasus_media.handler" "petasus_guard.handler" }}
{{- range $settings.callbacks | default list }}
{{- if or (ne (toString $.Values.tracing.enabled) "false") (not (hasPrefix "langfuse" .)) }}
{{- $callbacks = append $callbacks . }}
{{- end }}
{{- end }}
{{- if .Values.metrics.enabled }}
{{- $callbacks = concat $callbacks (list "petasus_counts.handler" "prometheus") }}
{{- $_ := set $settings "service_callback" (append ($settings.service_callback | default list) "prometheus_system" | uniq) }}
{{- if not (hasKey $settings "prometheus_initialize_budget_metrics") }}
{{- $_ := set $settings "prometheus_initialize_budget_metrics" true }}
{{- end }}
{{- end }}
{{- $_ := set $settings "callbacks" ($callbacks | uniq) }}
{{- $_ := set $config "litellm_settings" $settings }}
{{- $config | toYaml }}
{{- end }}

{{- define "litellm.databaseEnv" -}}
- name: DATABASE_HOST
  value: {{ .Values.database.host | quote }}
- name: DATABASE_PORT
  value: {{ .Values.database.port | quote }}
- name: DATABASE_NAME
  value: {{ .Values.database.name | quote }}
- name: DATABASE_USER
  value: {{ .Values.database.user | quote }}
- name: DATABASE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ .Values.database.passwordSecret.name | quote }}
      key: {{ .Values.database.passwordSecret.key | quote }}
{{- end }}

{{- /*
No calls outside: LiteLLM takes the lists it would fetch at its start (model prices, news, the
newest release) from its own package, and sends no telemetry.
*/ -}}
{{- define "litellm.offlineEnv" -}}
- name: LITELLM_OFFLINE_MODE
  value: "true"
- name: LITELLM_TELEMETRY_DISABLED
  value: "true"
{{- end }}

{{- define "litellm.podSettings" -}}
automountServiceAccountToken: false
enableServiceLinks: false
# The image's user nonroot.
securityContext:
  runAsNonRoot: true
  runAsUser: 65532
  runAsGroup: 65532
  seccompProfile:
    type: RuntimeDefault
{{- with .Values.imagePullSecrets }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "litellm.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* The paths of the calls to models, as JSON: what the keys of people and apps may call. */ -}}
{{- define "litellm.apiPaths" -}}
{{- $paths := list }}
{{- range .Values.route.paths }}{{ $paths = append $paths .value }}{{ end }}
{{- if not $paths }}
{{- /* A key without a list may call everything. */}}
{{- fail "route.paths is empty: the clients' key may call these paths, with a hostname or without" }}
{{- end }}
{{- toJson $paths }}
{{- end }}

{{- /*
The container that makes keys (files/keys.py), called with (list $ <name> <seconds to wait for
LiteLLM> <whether it makes the keys of the clients and of the metrics too>).
*/ -}}
{{- define "litellm.keysContainer" -}}
{{- $root := index . 0 -}}
{{- $name := $root.Release.Name -}}
- name: {{ index . 1 }}
  image: {{ $root.Values.image.registry }}/{{ $root.Values.image.repository }}:{{ $root.Values.image.tag }}
  imagePullPolicy: {{ $root.Values.image.pullPolicy }}
  command: [python, /etc/litellm/keys.py]
  env:
  - name: LITELLM_URL
    value: {{ printf "http://%s.%s.svc:4000" $name $root.Release.Namespace | quote }}
  - name: WAIT_SECONDS
    value: {{ index . 2 | quote }}
  - name: LITELLM_MASTER_KEY
    valueFrom:
      secretKeyRef:
        name: {{ $name }}
        key: master-key
  {{- if index . 3 }}
  - name: KEY_ALIAS
    value: {{ $name | quote }}
  - name: LITELLM_API_KEY
    valueFrom:
      secretKeyRef:
        name: {{ $name }}-api-key
        key: api-key
  - name: LITELLM_API_PATHS
    value: {{ include "litellm.apiPaths" $root | quote }}
  {{- if $root.Values.metrics.enabled }}
  - name: LITELLM_METRICS_KEY
    valueFrom:
      secretKeyRef:
        name: {{ $name }}-metrics-key
        key: api-key
  {{- end }}
  {{- end }}
  {{- if $root.Values.registration.enabled }}
  - name: LITELLM_REGISTRATION_KEY
    valueFrom:
      secretKeyRef:
        name: {{ $name }}-registration-key
        key: api-key
  {{- end }}
  {{- if $root.Values.management.enabled }}
  - name: LITELLM_MANAGEMENT_KEY
    valueFrom:
      secretKeyRef:
        name: {{ $name }}-management-key
        key: api-key
  {{- end }}
  resources:
    requests:
      cpu: 10m
      memory: 32Mi
    limits:
      memory: 128Mi
  securityContext:
    {{- include "litellm.containerSecurityContext" $root | nindent 4 }}
  volumeMounts:
  - name: config
    mountPath: /etc/litellm
    readOnly: true
{{- end }}

{{- define "litellm.keysVolume" -}}
- name: config
  configMap:
    name: {{ .Release.Name }}
    items:
    - {key: keys.py, path: keys.py}
{{- end }}
