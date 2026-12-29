{{- define "openproject.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "openproject.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "openproject.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "openproject.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The database, as YAML: the copy of postgresql, or the one of externalDatabase. */ -}}
{{- define "openproject.database" -}}
{{- if .Values.postgresql.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
host: {{ printf "%s.%s.svc" $name .Release.Namespace }}
port: 5432
name: {{ .Values.postgresql.auth.database }}
username: {{ .Values.postgresql.auth.username }}
sslMode: disable
secret: {{ $name }}
key: password
{{- else -}}
{{- with .Values.externalDatabase -}}
host: {{ required "externalDatabase.host is empty, and postgresql.enabled is false" .host }}
port: {{ .port }}
name: {{ .name }}
username: {{ .username }}
sslMode: {{ .sslMode }}
secret: {{ required "externalDatabase.passwordSecret.name is empty: it is the Secret with the database's password" .passwordSecret.name }}
key: {{ .passwordSecret.key }}
{{- end -}}
{{- end -}}
{{- end }}

{{- /* The path of url, without a slash at the end: empty, when OpenProject has a host name of its own. */ -}}
{{- define "openproject.path" -}}
{{- (urlParse (trimSuffix "/" .Values.url)).path -}}
{{- end }}

{{- /* What each container of OpenProject has, but for its environment and its /app/tmp. */ -}}
{{- define "openproject.container" -}}
image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
imagePullPolicy: {{ .Values.image.pullPolicy }}
securityContext:
  {{- include "openproject.containerSecurityContext" . | nindent 2 }}
{{- with .Values.envSecret }}
envFrom:
- secretRef:
    name: {{ . }}
{{- end }}
{{- end }}

{{- /* The environment of each. */ -}}
{{- define "openproject.env" -}}
{{- $db := include "openproject.database" . | fromYaml -}}
- name: DATABASE_URL
  value: {{ printf "postgresql://%s@%s:%v/%s" $db.username $db.host $db.port $db.name | quote }}
- name: OPENPROJECT_DB_SSLMODE
  value: {{ $db.sslMode | quote }}
- name: PGSSLMODE
  value: {{ $db.sslMode | quote }}
# A database that restarts may leave a connection without an answer.
- name: PGCONNECT_TIMEOUT
  value: "5"
# OpenProject's own variable, and psql's, which the image's scripts run.
- name: OPENPROJECT_DB_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.secret }}
      key: {{ $db.key }}
- name: PGPASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.secret }}
      key: {{ $db.key }}
- name: SECRET_KEY_BASE
  valueFrom:
    secretKeyRef:
      name: {{ .Release.Name }}
      key: secretKeyBase
{{- $url := urlParse (.Values.url | default "http://localhost:8080" | trimSuffix "/") }}
{{- if not (and (has $url.scheme (list "http" "https")) $url.host (regexMatch "^(/[A-Za-z0-9_-]+)*$" $url.path)) }}
{{- fail (printf "url is %q: it has to be an address such as https://projects.example.com, or https://example.com/projects" .Values.url) }}
{{- end }}
- name: OPENPROJECT_HOST__NAME
  value: {{ $url.host | quote }}
# Other pods, and kubectl port-forward.
- name: OPENPROJECT_ADDITIONAL__HOST__NAMES
  value: {{ list (printf "%s.%s.svc" .Release.Name .Release.Namespace) "localhost" | toJson | quote }}
{{- with $url.path }}
- name: OPENPROJECT_RAILS__RELATIVE__URL__ROOT
  value: {{ . | quote }}
{{- end }}
- name: OPENPROJECT_HTTPS
  value: {{ eq $url.scheme "https" | quote }}
- name: OPENPROJECT_RAILS__CACHE__STORE
  value: memcache
- name: OPENPROJECT_CACHE__MEMCACHE__SERVER
  value: 127.0.0.1:11211
# The image's address of the server it does not have.
- name: OPENPROJECT_COLLABORATIVE__EDITING__HOCUSPOCUS__URL
  value: ""
# Ruby takes no directory that all may write and that has no sticky bit, as a volume's own is.
- name: TMPDIR
  value: /tmp/ruby
{{- range $name, $value := .Values.env }}
- name: {{ $name }}
  value: {{ $value | quote }}
{{- end }}
{{- end }}

{{- /* The volumes of each, called with the container's name. */ -}}
{{- define "openproject.mounts" -}}
- name: files
  mountPath: /var/openproject/assets
- name: tmp
  mountPath: /tmp
- name: tmp
  mountPath: /app/tmp
  subPath: app-{{ . }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "openproject.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}
