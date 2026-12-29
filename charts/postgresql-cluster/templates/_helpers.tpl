{{- define "postgresql-cluster.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
The password in a Secret, called with (list $ <Secret>): the Secret's when there is one, so an
upgrade keeps it, else a new one. Helm's lookup reads with the rights of whoever installs; the console's project roles that may install
an app may read the project's Secrets.
*/ -}}
{{- define "postgresql-cluster.password" -}}
{{- $existing := lookup "v1" "Secret" (index . 0).Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data "password") -}}
{{- index $existing.data "password" | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /* The exporter's own, in the same way. */ -}}
{{- define "postgresql-cluster.metricsPassword" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace (printf "%s-metrics" .Release.Name) -}}
{{- if and $existing $existing.data (index $existing.data "password") -}}
{{- index $existing.data "password" | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /* What stays when the release goes, unless keepOnDelete is false. */ -}}
{{- define "postgresql-cluster.keep" -}}
{{- if .Values.keepOnDelete }}
annotations:
  helm.sh/resource-policy: keep
{{- end }}
{{- end }}
