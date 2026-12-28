{{- define "coder.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "coder.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "coder.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "coder.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* Where the database is, as a map: the chart's own, or the one of the values. */ -}}
{{- define "coder.database" -}}
{{- if .Values.postgresql.enabled }}
{{- $db := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix }}
host: {{ printf "%s.%s.svc" $db .Release.Namespace }}
port: 5432
name: {{ .Values.postgresql.auth.database }}
username: {{ .Values.postgresql.auth.username }}
sslMode: disable
passwordSecret: {name: {{ $db }}, key: password}
{{- else }}
{{- if not .Values.database.host }}
{{- fail "with postgresql.enabled false, give a database: database.host and database.passwordSecret.name" }}
{{- end }}
{{- toYaml .Values.database }}
{{- end }}
{{- end }}

{{- define "coder.url" -}}
{{- .Values.url | default (printf "http://%s.%s.svc" .Release.Name .Release.Namespace) | trimSuffix "/" -}}
{{- end }}

{{- /* What the pod reads from the ConfigMap. */ -}}
{{- define "coder.files" -}}
setup.sh: |
  {{- .Files.Get "files/setup.sh" | nindent 2 }}
{{- with .Values.terraformConfig }}
terraform.rc: |
  {{- . | nindent 2 }}
{{- end }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "coder.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}
