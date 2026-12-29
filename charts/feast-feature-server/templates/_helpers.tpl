{{- define "feast.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* What a Service and a Deployment select, called with (list $ <component>). */ -}}
{{- define "feast.selectorLabels" -}}
{{- $root := index . 0 -}}
app.kubernetes.io/name: {{ $root.Chart.Name }}
app.kubernetes.io/instance: {{ $root.Release.Name }}
app.kubernetes.io/component: {{ index . 1 }}
{{- end }}

{{- /* The database, as YAML: the copy of postgresql, or the one of externalDatabase. */ -}}
{{- define "feast.database" -}}
{{- if .Values.postgresql.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
host: {{ printf "%s.%s.svc" $name .Release.Namespace }}
port: 5432
name: {{ .Values.postgresql.auth.database | quote }}
username: {{ .Values.postgresql.auth.username | quote }}
sslMode: disable
secret: {{ $name }}
key: password
{{- else -}}
{{- with .Values.externalDatabase -}}
host: {{ required "externalDatabase.host is empty, and postgresql.enabled is false" .host }}
port: {{ int .port }}
name: {{ .name | quote }}
username: {{ .username | quote }}
sslMode: {{ .sslMode }}
secret: {{ required "externalDatabase.passwordSecret.name is empty: it is the Secret with the database's password" .passwordSecret.name }}
key: {{ .passwordSecret.key }}
{{- end -}}
{{- end -}}
{{- end }}

{{- /*
feature_store.yaml: this chart's settings, with those of the value config over them. Feast puts the variable
DB_PASSWORD in when it reads the file, so there is no password here.
*/ -}}
{{- define "feast.config" -}}
{{- $db := include "feast.database" . | fromYaml -}}
{{- if not (regexMatch "^[a-z0-9_]+$" .Values.project) -}}
{{- fail (printf "project is %q: it may have small letters, digits and _ alone" .Values.project) -}}
{{- end -}}
{{- $url := printf "postgresql+psycopg://%s:${DB_PASSWORD}@%s:%v/%s?sslmode=%s" $db.username $db.host (int $db.port) $db.name $db.sslMode -}}
{{- $config := dict
  "project" .Values.project
  "provider" "local"
  "registry" (dict "registry_type" "sql" "path" $url "cache_ttl_seconds" (int .Values.registryCacheSeconds) "sqlalchemy_config_kwargs" (dict "echo" false "pool_pre_ping" true))
  "online_store" (dict "type" "postgres" "host" $db.host "port" (int $db.port) "database" $db.name "user" $db.username "password" "${DB_PASSWORD}" "sslmode" $db.sslMode)
  "entity_key_serialization_version" 3 -}}
{{- /* A store of another type has other settings: it takes the place of this chart's. */ -}}
{{- with .Values.config.online_store }}{{- if ne (.type | default "postgres") "postgres" }}{{- $_ := unset $config "online_store" }}{{- end }}{{- end -}}
{{- with .Values.config.registry }}{{- if kindIs "string" . }}{{- $_ := unset $config "registry" }}{{- else if ne (.registry_type | default "sql") "sql" }}{{- $_ := unset $config "registry" }}{{- end }}{{- end -}}
{{- toYaml (mergeOverwrite $config (deepCopy .Values.config)) -}}
{{- end }}

{{- /* The pod of each server, called with (list $ <component> <settings> <command> <port name> <port> <probe>). */ -}}
{{- define "feast.pod" -}}
{{- $root := index . 0 -}}
{{- $component := index . 1 -}}
{{- $settings := index . 2 -}}
{{- $probe := index . 6 -}}
{{- $db := include "feast.database" $root | fromYaml -}}
metadata:
  labels:
    {{- include "feast.selectorLabels" (list $root $component) | nindent 4 }}
  annotations:
    checksum/config: {{ include "feast.config" $root | sha256sum }}
spec:
  automountServiceAccountToken: false
  enableServiceLinks: false
  # The registry server does not stop when it is told to, and no request takes this long.
  terminationGracePeriodSeconds: 10
  {{- with $root.Values.imagePullSecrets }}
  imagePullSecrets:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $root.Values.nodeSelector }}
  nodeSelector:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  {{- with $root.Values.tolerations }}
  tolerations:
    {{- toYaml . | nindent 4 }}
  {{- end }}
  # The image's own user, and the group its files belong to.
  securityContext:
    runAsNonRoot: true
    runAsUser: 1001
    runAsGroup: 0
    seccompProfile:
      type: RuntimeDefault
  initContainers:
  # Waits for the database, and makes the registry's tables, one server after the other.
  - name: registry-tables
    {{- include "feast.container" $root | nindent 4 }}
    command: [python, /etc/feast/prepare.py]
    resources:
      {{- toYaml $settings.resources | nindent 6 }}
  containers:
  - name: {{ $component }}
    {{- include "feast.container" $root | nindent 4 }}
    command: {{ index . 3 | toJson }}
    ports:
    - name: {{ index . 4 }}
      containerPort: {{ index . 5 }}
    startupProbe:
      {{- toYaml $probe | nindent 6 }}
      periodSeconds: 5
      timeoutSeconds: 5
      failureThreshold: 60
    readinessProbe:
      {{- toYaml $probe | nindent 6 }}
      periodSeconds: 10
      timeoutSeconds: 5
    livenessProbe:
      {{- toYaml $probe | nindent 6 }}
      periodSeconds: 20
      timeoutSeconds: 10
      failureThreshold: 6
    resources:
      {{- toYaml $settings.resources | nindent 6 }}
  volumes:
  - name: config
    configMap:
      name: {{ $root.Release.Name }}
  - name: tmp
    emptyDir: {}
{{- end }}

{{- /* What every container has. */ -}}
{{- define "feast.container" -}}
{{- $db := include "feast.database" . | fromYaml -}}
image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
imagePullPolicy: {{ .Values.image.pullPolicy }}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities:
    drop: [ALL]
env:
- name: HOME
  value: /tmp
- name: DB_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.secret }}
      key: {{ $db.key }}
{{- with .Values.extraEnv }}
{{ toYaml . }}
{{- end }}
volumeMounts:
- name: config
  mountPath: /etc/feast
- name: tmp
  mountPath: /tmp
{{- end }}
