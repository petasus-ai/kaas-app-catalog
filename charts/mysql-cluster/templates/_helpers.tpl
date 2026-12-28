{{- define "mysql-cluster.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
A password, called with (list $ <key>): the Secret's when there is one, so an upgrade keeps it,
else a new one. Helm's lookup reads with the rights of whoever installs; the console's project
roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "mysql-cluster.password" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace $root.Release.Name -}}
{{- if and $existing $existing.data (index $existing.data (index . 1)) -}}
{{- index $existing.data (index . 1) | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /* What the operator leaves out of its pods, for the restricted Pod Security profile. */ -}}
{{- define "mysql-cluster.podSecurityContext" -}}
seccompProfile:
  type: RuntimeDefault
{{- end }}

{{- define "mysql-cluster.scheduling" -}}
{{- with .Values.nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{- /* The containers beside the database. */ -}}
{{- define "mysql-cluster.sidecarResources" -}}
requests:
  cpu: 20m
  memory: 256Mi
limits:
  memory: 512Mi
{{- end }}
