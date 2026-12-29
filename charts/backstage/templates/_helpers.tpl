{{- define "catalog-backstage.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "catalog-backstage.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret, called with (list $ <Secret> <key> <new value>): the Secret's when there is one, so an
upgrade keeps it, else the new one.
*/ -}}
{{- define "catalog-backstage.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* Where the database is, as a map: the chart's own, or the one of the values. */ -}}
{{- define "catalog-backstage.database" -}}
{{- if .Values.postgresql.enabled }}
{{- $db := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix }}
host: {{ printf "%s.%s.svc" $db .Release.Namespace }}
port: 5432
name: {{ .Values.postgresql.auth.database }}
username: {{ .Values.postgresql.auth.username }}
passwordSecret: {name: {{ $db }}, key: password}
{{- else }}
{{- if or (not .Values.database.host) (not .Values.database.passwordSecret.name) }}
{{- fail "with postgresql.enabled false, give a database: database.host and database.passwordSecret.name" }}
{{- end }}
{{- toYaml .Values.database }}
{{- end }}
{{- end }}

{{- /*
Backstage's configuration. It takes ${...} from the variables of the pod, and lays the file over the
app-config.yaml in the image: a list replaces the image's, which here takes the examples away.
*/ -}}
{{- define "catalog-backstage.config" -}}
{{- $url := .Values.url | default (printf "http://%s.%s.svc:7007" .Release.Name .Release.Namespace) | trimSuffix "/" }}
app:
  title: {{ .Values.title | quote }}
  baseUrl: {{ $url | quote }}
organization:
  name: {{ .Values.organization | quote }}
backend:
  baseUrl: {{ $url | quote }}
  listen: ":7007"
  cors:
    origin: {{ $url | quote }}
  {{- if not (hasPrefix "https://" $url) }}
  # Browsers would ask for the pages' parts over https, which nothing serves.
  csp:
    upgrade-insecure-requests: false
  {{- end }}
  auth:
    # For pipelines and scripts, as Authorization: Bearer <token>.
    externalAccess:
    - type: static
      options:
        token: ${API_TOKEN}
        subject: api
  database:
    client: pg
    pluginDivisionMode: schema
    ensureExists: false
    ensureSchemaExists: true
    connection:
      host: ${POSTGRES_HOST}
      port: ${POSTGRES_PORT}
      user: ${POSTGRES_USER}
      password: ${POSTGRES_PASSWORD}
      database: ${POSTGRES_DATABASE}
auth:
  providers:
    guest:
      dangerouslyAllowOutsideDevelopment: {{ .Values.guest.enabled }}
techdocs:
  # The image has nothing to build pages with.
  builder: external
catalog:
  rules:
  - allow: [Component, System, API, Resource, Location, Template, User, Group, Domain]
  locations:
  {{- range .Values.locations }}
  - type: url
    target: {{ . | quote }}
  {{- else }} []
  {{- end }}
{{- end }}
