{{- /* The names begin with catalog, as the official chart, a subchart, has trino.*. */ -}}
{{- define "catalog-trino.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
The Secret's data, called with (list $ <Secret>), as JSON: that of the Secret when it is there, so
an upgrade keeps it, else nothing. Helm's lookup reads with the rights of whoever installs; the
console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "catalog-trino.existing" -}}
{{- $root := index . 0 -}}
{{- $data := dict -}}
{{- with lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- range $k, $v := .data -}}
{{- $_ := set $data $k ($v | b64dec) -}}
{{- end -}}
{{- end -}}
{{- $data | toJson -}}
{{- end }}
