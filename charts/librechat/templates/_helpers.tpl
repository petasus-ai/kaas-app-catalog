{{- /* Called with (list $ <component>): the page is one, MongoDB another. */ -}}
{{- define "librechat.labels" -}}
{{- $root := index . 0 -}}
helm.sh/chart: {{ printf "%s-%s" $root.Chart.Name $root.Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "librechat.selectorLabels" . }}
app.kubernetes.io/version: {{ $root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ $root.Release.Service }}
{{- end }}

{{- define "librechat.selectorLabels" -}}
{{- $root := index . 0 -}}
app.kubernetes.io/name: {{ $root.Chart.Name }}
app.kubernetes.io/instance: {{ $root.Release.Name }}
app.kubernetes.io/component: {{ index . 1 }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "librechat.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "librechat.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* What both pods have. */ -}}
{{- define "librechat.pod" -}}
automountServiceAccountToken: false
enableServiceLinks: false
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

{{- /* The address of the database: its password first, which the address names. */ -}}
{{- define "librechat.databaseEnv" -}}
{{- $secret := printf "%s-db" .Release.Name -}}
{{- $key := "password" -}}
{{- $uri := printf "mongodb://root:$(MONGO_PASSWORD)@%s-db.%s.svc:27017/librechat?authSource=admin" .Release.Name .Release.Namespace -}}
{{- if not .Values.mongodb.enabled -}}
{{- with .Values.database -}}
{{- $host := required "database.host is empty, and mongodb.enabled is false" .host -}}
{{- $secret = required "database.passwordSecret.name is empty: it is the Secret with the database's password" .passwordSecret.name -}}
{{- $key = .passwordSecret.key -}}
{{- $uri = printf "mongodb://%s:$(MONGO_PASSWORD)@%s:%v/%s%s" .username $host .port .name (empty .options | ternary "" (printf "?%s" .options)) -}}
{{- end -}}
{{- end -}}
- name: MONGO_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $secret | quote }}
      key: {{ $key | quote }}
- name: MONGO_URI
  value: {{ $uri | quote }}
{{- end }}

{{- /* librechat.yaml: the chart's part, and config over it. A list of config's would take the place of
the chart's, so the providers are put together first. */ -}}
{{- define "librechat.config" -}}
{{- $config := deepCopy .Values.config -}}
{{- if .Values.openai.baseURL -}}
{{- /* LibreChat wants a name here, which it shows when the address gives it no list of models. */ -}}
{{- $models := dict "default" (list "no-answer-from-the-model-address") "fetch" true -}}
{{- with .Values.openai.models -}}
{{- $models = dict "default" . "fetch" false -}}
{{- end -}}
{{- $own := dict "name" .Values.openai.name "apiKey" (empty .Values.openai.apiKeySecret.name | ternary "none" "${OPENAI_COMPATIBLE_API_KEY}") "baseURL" .Values.openai.baseURL "models" $models "titleConvo" true "titleModel" "current_model" "modelDisplayLabel" .Values.openai.name -}}
{{- $endpoints := $config.endpoints | default dict -}}
{{- $_ := set $endpoints "custom" (prepend ($endpoints.custom | default list) $own) -}}
{{- $_ := set $config "endpoints" $endpoints -}}
{{- end -}}
{{- mergeOverwrite (dict "version" "1.3.19" "cache" true) $config | toYaml -}}
{{- end }}

{{- /* LibreChat's environment, beside the database. */ -}}
{{- define "librechat.env" -}}
{{- $url := .Values.url | default "http://localhost:3080" | trimSuffix "/" -}}
- name: NODE_ENV
  value: production
- name: HOST
  value: 0.0.0.0
- name: PORT
  value: "3080"
- name: HOME
  value: /tmp
- name: DOMAIN_CLIENT
  value: {{ $url | quote }}
- name: DOMAIN_SERVER
  value: {{ $url | quote }}
# By itself, LibreChat wants https for every name but localhost.
- name: SESSION_COOKIE_SECURE
  value: {{ hasPrefix "https://" $url | quote }}
# The gateway before it.
- name: TRUST_PROXY
  value: "1"
- name: CONFIG_PATH
  value: /etc/librechat/librechat.yaml
- name: LOG_TO_FILE
  value: "false"
- name: ALLOW_EMAIL_LOGIN
  value: "true"
- name: ALLOW_REGISTRATION
  value: {{ .Values.registration | quote }}
# Without a mail server nobody could confirm an address.
- name: ALLOW_UNVERIFIED_EMAIL_LOGIN
  value: "true"
- name: SEARCH
  value: "false"
# There is one pod, and never two: with more, scheduled chats need a Redis.
- name: SCHEDULES_SINGLE_PROCESS
  value: "true"
{{- range $variable, $key := dict "CREDS_KEY" "creds-key" "CREDS_IV" "creds-iv" "JWT_SECRET" "jwt-secret" "JWT_REFRESH_SECRET" "jwt-refresh-secret" }}
- name: {{ $variable }}
  valueFrom:
    secretKeyRef:
      name: {{ $.Release.Name }}
      key: {{ $key }}
{{- end }}
{{- with .Values.openai.apiKeySecret }}
{{- if and .name $.Values.openai.baseURL }}
- name: OPENAI_COMPATIBLE_API_KEY
  valueFrom:
    secretKeyRef:
      name: {{ .name | quote }}
      key: {{ .key | quote }}
{{- end }}
{{- end }}
{{- with .Values.extraEnv }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{- define "librechat.mounts" -}}
- name: config
  mountPath: /etc/librechat
  readOnly: true
- name: files
  mountPath: /app/uploads
  subPath: uploads
- name: files
  mountPath: /app/client/public/images
  subPath: images
- name: files
  mountPath: /app/data
  subPath: data
- name: tmp
  mountPath: /tmp
{{- end }}
