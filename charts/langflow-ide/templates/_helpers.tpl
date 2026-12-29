{{- define "langflow-ide.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "langflow-ide.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "langflow-ide.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "langflow-ide.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The database, as YAML: the copy of postgresql, or the one of externalDatabase. */ -}}
{{- define "langflow-ide.database" -}}
{{- if .Values.postgresql.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
host: {{ printf "%s.%s.svc" $name .Release.Namespace }}
port: "5432"
name: {{ .Values.postgresql.auth.database }}
username: {{ .Values.postgresql.auth.username }}
sslMode: disable
secret: {{ $name }}
key: password
{{- else -}}
{{- with .Values.externalDatabase -}}
host: {{ required "externalDatabase.host is empty, and postgresql.enabled is false" .host }}
port: {{ .port | quote }}
name: {{ .name }}
username: {{ .username }}
sslMode: {{ .sslMode }}
secret: {{ required "externalDatabase.passwordSecret.name is empty: it is the Secret with the database's password" .passwordSecret.name }}
key: {{ .passwordSecret.key }}
{{- end -}}
{{- end -}}
{{- end }}

{{- /* An address of the values, checked: called with (list <name of the value> <address>). */ -}}
{{- define "langflow-ide.url" -}}
{{- $url := urlParse (index . 1) -}}
{{- if not (and (has $url.scheme (list "http" "https")) $url.host) -}}
{{- fail (printf "%s is %q: it has to be an address that begins with http:// or https://" (index . 0) (index . 1)) -}}
{{- end -}}
{{- end }}
