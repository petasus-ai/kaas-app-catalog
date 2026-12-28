{{- /* The official chart, whose name is slurm too, has helpers slurm.*: these are catalog.*. */ -}}
{{- define "catalog.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* The name the official chart gives its resources: the release's, with slurm in it. */ -}}
{{- define "catalog.fullname" -}}
{{- include "slurm.fullname" (dict "Values" .Values.slurm "Chart" (dict "Name" "slurm") "Release" .Release) -}}
{{- end }}
