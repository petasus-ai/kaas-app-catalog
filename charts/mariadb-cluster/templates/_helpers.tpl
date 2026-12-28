{{- define "mariadb-cluster.labels" -}}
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
{{- define "mariadb-cluster.password" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace $root.Release.Name -}}
{{- if and $existing $existing.data (index $existing.data (index . 1)) -}}
{{- index $existing.data (index . 1) | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "mariadb-cluster.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* Of the operator's own small containers beside MariaDB. */ -}}
{{- define "mariadb-cluster.sidecar" -}}
image: {{ .Values.operatorImage.registry }}/{{ .Values.operatorImage.repository }}:{{ .Values.operatorImage.tag }}
securityContext:
  {{- include "mariadb-cluster.containerSecurityContext" . | nindent 2 }}
resources:
  requests:
    cpu: 10m
    memory: 32Mi
  limits:
    memory: 128Mi
{{- end }}
