{{- define "netbox.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "netbox.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "netbox.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "netbox.image" -}}
image: {{ .registry }}/{{ .repository }}:{{ .tag }}
imagePullPolicy: {{ .pullPolicy }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "netbox.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The database and the cache, as YAML: the copies, or the ones from outside. */ -}}
{{- define "netbox.databases" -}}
{{- $db := deepCopy .Values.externalDatabase }}
{{- if .Values.postgresql.enabled }}
{{- $n := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix }}
{{- $db = dict "host" (printf "%s.%s.svc" $n .Release.Namespace) "port" 5432 "name" .Values.postgresql.auth.database "username" .Values.postgresql.auth.username "passwordSecret" (dict "name" $n "key" "password") "sslMode" "disable" }}
{{- else if not (and $db.host $db.passwordSecret.name) }}
{{- fail "postgresql.enabled is false: set externalDatabase.host and externalDatabase.passwordSecret.name" }}
{{- end }}
{{- $cache := deepCopy .Values.externalCache }}
{{- if .Values.valkey.enabled }}
{{- $n := printf "%s%s" .Release.Name .Values.valkey.nameSuffix }}
{{- $cache = dict "host" (printf "%s.%s.svc" $n .Release.Namespace) "port" 6379 "passwordSecret" (dict "name" $n "key" "password") }}
{{- else if not $cache.host }}
{{- fail "valkey.enabled is false: set externalCache.host" }}
{{- end }}
{{- dict "db" $db "cache" $cache | toYaml }}
{{- end }}

{{- /* The path of url, such as /netbox, or nothing. */ -}}
{{- define "netbox.path" -}}
{{- (urlParse (.Values.url | default "")).path | trimSuffix "/" -}}
{{- end }}

{{- /* Settings in Python: the path, and extraConfig. */ -}}
{{- define "netbox.config" -}}
{{- with include "netbox.path" . -}}
BASE_PATH = {{ printf "%s/" (trimPrefix "/" .) | quote }}
{{ end -}}
{{- .Values.extraConfig -}}
{{- end }}

{{- /* What each container of NetBox has, but for its resources and probes. Its environment comes last, for
more of it. */ -}}
{{- define "netbox.container" -}}
{{- $d := include "netbox.databases" . | fromYaml -}}
{{ include "netbox.image" .Values.image }}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities:
    drop: [ALL]
{{- with .Values.envSecret }}
envFrom:
- secretRef:
    name: {{ . }}
{{- end }}
volumeMounts:
- name: files
  mountPath: /opt/netbox/netbox/media
  subPath: media
- name: files
  mountPath: /opt/netbox/netbox/scripts
  subPath: scripts
- name: tmp
  mountPath: /tmp
{{- if .Values.apiReader.enabled }}
- name: api-reader
  mountPath: /api-reader
{{- end }}
{{- if include "netbox.config" . }}
- name: config
  mountPath: /etc/netbox/config/zz_values.py
  subPath: zz_values.py
{{- end }}
env:
- name: DB_HOST
  value: {{ $d.db.host | quote }}
- name: DB_PORT
  value: {{ $d.db.port | quote }}
- name: DB_NAME
  value: {{ $d.db.name | quote }}
- name: DB_USER
  value: {{ $d.db.username | quote }}
- name: DB_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $d.db.passwordSecret.name }}
      key: {{ $d.db.passwordSecret.key }}
- name: DB_SSLMODE
  value: {{ $d.db.sslMode | quote }}
- name: REDIS_HOST
  value: {{ $d.cache.host | quote }}
- name: REDIS_PORT
  value: {{ $d.cache.port | quote }}
{{- with $d.cache.passwordSecret }}
{{- if .name }}
- name: REDIS_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ .name }}
      key: {{ .key }}
{{- end }}
{{- end }}
- name: SECRET_KEY
  valueFrom:
    secretKeyRef:
      name: {{ .Release.Name }}
      key: secretKey
- name: API_TOKEN_PEPPER_1
  valueFrom:
    secretKeyRef:
      name: {{ .Release.Name }}
      key: apiTokenPepper
- name: CSRF_TRUSTED_ORIGINS
  value: {{ .Values.url | default "http://localhost:8080" | trimSuffix "/" | trimSuffix (include "netbox.path" .) | quote }}
{{- range $name, $value := .Values.env }}
- name: {{ $name }}
  value: {{ $value | quote }}
{{- end }}
{{- end }}
