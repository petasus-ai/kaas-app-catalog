{{- define "seaweedfs.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "seaweedfs.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "seaweedfs.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
The keys, as "<access key> <secret key>": the Secret's when there is one, so an upgrade keeps
them, else new ones. Helm's lookup reads with the rights of whoever installs; the console's
project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "seaweedfs.keys" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace (printf "%s%s" .Release.Name .Values.nameSuffix) -}}
{{- if and $existing $existing.data (index $existing.data "accessKey") (index $existing.data "secretKey") -}}
{{- index $existing.data "accessKey" | b64dec }} {{ index $existing.data "secretKey" | b64dec -}}
{{- else -}}
{{- randAlphaNum 20 | upper }} {{ randAlphaNum 40 -}}
{{- end -}}
{{- end }}

{{- /* The buckets, separated by spaces, each a name S3 allows. */ -}}
{{- define "seaweedfs.buckets" -}}
{{- range .Values.buckets }}
{{- if not (regexMatch "^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$" .) }}
{{- fail (printf "buckets: %q is not a bucket's name: 3 to 63 small letters, digits, dots and hyphens" .) }}
{{- end }}
{{- end }}
{{- join " " .Values.buckets }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "seaweedfs.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}
