{{- define "zammad.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "zammad.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "zammad.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "zammad.image" -}}
image: {{ .registry }}/{{ .repository }}:{{ .tag }}
imagePullPolicy: {{ .pullPolicy }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "zammad.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* What Zammad's containers have: the image, and where the database and Valkey are. More of the
environment can follow. */ -}}
{{- define "zammad.container" -}}
{{ include "zammad.image" .Values.image }}
securityContext:
  allowPrivilegeEscalation: false
  capabilities:
    drop: [ALL]
volumeMounts:
# What all of them remember for a while, in files.
- name: cache
  mountPath: /opt/zammad/tmp/cache_file_store_production
- name: scripts
  mountPath: /scripts
env:
{{- $db := .Values.externalDatabase }}
{{- if .Values.postgresql.enabled }}
{{- $name := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix }}
{{- $db = dict "host" (printf "%s.%s.svc" $name .Release.Namespace) "port" 5432 "name" .Values.postgresql.auth.database "username" .Values.postgresql.auth.username "passwordSecret" (dict "name" $name "key" "password") "pool" 25 }}
{{- else if not $db.host }}
{{- fail "postgresql.enabled is false: set externalDatabase.host" }}
{{- end }}
- name: POSTGRESQL_HOST
  value: {{ $db.host | quote }}
- name: POSTGRESQL_PORT
  value: {{ $db.port | quote }}
- name: POSTGRESQL_DB
  value: {{ $db.name | quote }}
- name: POSTGRESQL_USER
  value: {{ $db.username | quote }}
- name: POSTGRESQL_PASS
  valueFrom:
    secretKeyRef:
      name: {{ required "externalDatabase.passwordSecret.name is empty: it is the Secret with the database's password" $db.passwordSecret.name }}
      key: {{ $db.passwordSecret.key }}
- name: POSTGRESQL_OPTIONS
  value: "?pool={{ $db.pool }}"
- name: POSTGRESQL_DB_CREATE
  value: "false"
{{- $cache := .Values.externalCache }}
{{- if .Values.valkey.enabled }}
{{- $name := printf "%s%s" .Release.Name .Values.valkey.nameSuffix }}
{{- $cache = dict "host" (printf "%s.%s.svc" $name .Release.Namespace) "port" 6379 "passwordSecret" (dict "name" $name "key" "password") }}
{{- else if not $cache.host }}
{{- fail "valkey.enabled is false: set externalCache.host" }}
{{- end }}
{{- if $cache.passwordSecret.name }}
- name: CACHE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $cache.passwordSecret.name }}
      key: {{ $cache.passwordSecret.key }}
- name: REDIS_URL
  value: "redis://:$(CACHE_PASSWORD)@{{ $cache.host }}:{{ $cache.port }}"
{{- else }}
- name: REDIS_URL
  value: "redis://{{ $cache.host }}:{{ $cache.port }}"
{{- end }}
- name: MEMCACHE_SERVERS
  value: ""
- name: ELASTICSEARCH_ENABLED
  value: {{ ternary "true" "false" (ne .Values.elasticsearch.host "") | quote }}
{{- with .Values.elasticsearch }}
{{- if .host }}
- name: ELASTICSEARCH_HOST
  value: {{ .host | quote }}
- name: ELASTICSEARCH_PORT
  value: {{ .port | quote }}
- name: ELASTICSEARCH_SCHEMA
  value: {{ .scheme | quote }}
- name: ELASTICSEARCH_NAMESPACE
  value: {{ .index | quote }}
{{- if .passwordSecret.name }}
- name: ELASTICSEARCH_USER
  value: {{ .username | quote }}
- name: ELASTICSEARCH_PASS
  valueFrom:
    secretKeyRef:
      name: {{ .passwordSecret.name }}
      key: {{ .passwordSecret.key }}
{{- end }}
{{- end }}
{{- end }}
# All of one pod.
- name: ZAMMAD_RAILSSERVER_HOST
  value: 127.0.0.1
- name: ZAMMAD_WEBSOCKET_HOST
  value: 127.0.0.1
# The gateway in front ends the HTTPS: Zammad has to know that people came by it.
- name: NGINX_SERVER_SCHEME
  value: {{ ternary "https" "http" (hasPrefix "https://" .Values.url) }}
- name: TZ
  value: {{ .Values.timezone | quote }}
{{- range $k, $v := .Values.env }}
- name: {{ $k }}
  value: {{ $v | quote }}
{{- end }}
{{- end }}
