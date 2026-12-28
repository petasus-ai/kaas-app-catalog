{{- define "catalog-openbao.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* The Service of the official chart, <release> or <release>-openbao. */ -}}
{{- define "catalog-openbao.host" -}}
{{- printf "%s.%s.svc" (include "openbao.fullname" .Subcharts.openbao) .Release.Namespace -}}
{{- end }}
