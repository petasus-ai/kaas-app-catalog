{{- define "catalog-gitlab.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
The storage's keys, as "<access key> <secret key>", in place of the template of the same name in
charts/seaweedfs (a chart's templates go before those of its subcharts): the Secret's when there is one, else
new ones, which are remembered in the subchart's values for the next call of the same rendering.
*/ -}}
{{- define "seaweedfs.keys" -}}
{{- if not (hasKey .Values "madeKeys") }}
{{- $existing := lookup "v1" "Secret" .Release.Namespace (printf "%s%s" .Release.Name .Values.nameSuffix) }}
{{- if and $existing $existing.data (index $existing.data "accessKey") (index $existing.data "secretKey") }}
{{- $_ := set .Values "madeKeys" (printf "%s %s" (index $existing.data "accessKey" | b64dec) (index $existing.data "secretKey" | b64dec)) }}
{{- else }}
{{- $_ := set .Values "madeKeys" (printf "%s %s" (randAlphaNum 20 | upper) (randAlphaNum 40)) }}
{{- end }}
{{- end }}
{{- .Values.madeKeys -}}
{{- end }}
