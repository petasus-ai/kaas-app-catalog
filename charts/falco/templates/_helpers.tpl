{{- /* Of Falcosidekick. The subchart has the name falco for itself, and Falco's Service must not find this pod. */ -}}
{{- define "catalog-falco.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{ include "catalog-falco.selectorLabels" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "catalog-falco.selectorLabels" -}}
app.kubernetes.io/name: falcosidekick
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}
