{{- define "metabase.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "metabase.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "metabase.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "metabase.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /*
The scripts, and each database as Metabase's API takes it; its password is put in when the pod
starts.
*/ -}}
{{- define "metabase.setup" -}}
start.sh: |
  {{- .Files.Get "files/start.sh" | nindent 2 }}
setup.sh: |
  {{- .Files.Get "files/setup.sh" | nindent 2 }}
{{- range $i, $d := .Values.databases }}
{{- $details := deepCopy ($d.details | default dict) }}
{{- /* A stack's outputs are texts, and Metabase takes a number. */}}
{{- with $details.port }}{{ $_ := set $details "port" (int .) }}{{ end }}
{{- if ($d.passwordSecret | default dict).name }}{{ $_ := set $details "password" "@PASSWORD@" }}{{ end }}
database-{{ $i }}.json: {{ dict "name" (required "databases: a name" $d.name) "engine" (required "databases: an engine" $d.engine) "details" $details "is_full_sync" true | toJson | quote }}
{{- end }}
{{- end }}
