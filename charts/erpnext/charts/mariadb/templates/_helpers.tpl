{{- define "mariadb.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "mariadb.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "mariadb.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A password, called with (list $ <key>): the Secret's when there is one, so an upgrade keeps it,
else a new one. Helm's lookup reads with the rights of whoever installs; the console's project
roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "mariadb.password" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (printf "%s%s" $root.Release.Name $root.Values.nameSuffix) -}}
{{- if and $existing $existing.data (index $existing.data (index . 1)) -}}
{{- index $existing.data (index . 1) | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "mariadb.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}
