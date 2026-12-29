{{- define "catalog-flyte.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* These three are read by Flyte's own chart too, through its values that are templates. */ -}}
{{- define "catalog-flyte.databaseSecret" -}}
{{- .Values.global.database.passwordSecret.name | default (printf "%s-db" .Release.Name) -}}
{{- end }}

{{- define "catalog-flyte.s3Secret" -}}
{{- .Values.global.s3.secret | default (printf "%s-s3" .Release.Name) -}}
{{- end }}

{{- define "catalog-flyte.s3Endpoint" -}}
{{- .Values.global.s3.endpoint | default (printf "http://%s-s3.%s.svc:8333" .Release.Name .Release.Namespace) -}}
{{- end }}
