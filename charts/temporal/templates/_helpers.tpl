{{- define "temporal.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "temporal.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "temporal.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "temporal.image" -}}
image: {{ .registry }}/{{ .repository }}:{{ .tag }}
imagePullPolicy: {{ .pullPolicy }}
{{- end }}

{{- /* The database, as YAML: the copy of postgresql, or the one of externalDatabase. */ -}}
{{- define "temporal.database" -}}
{{- if .Values.postgresql.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
host: {{ printf "%s.%s.svc" $name .Release.Namespace }}
port: 5432
name: {{ .Values.postgresql.auth.database }}
visibilityName: {{ printf "%s_visibility" .Values.postgresql.auth.database }}
create: true
username: {{ .Values.postgresql.auth.username }}
secret: {{ $name }}
key: password
tls: {enabled: false, verify: false}
{{- else -}}
{{- with .Values.externalDatabase -}}
host: {{ required "externalDatabase.host is empty, and postgresql.enabled is false" .host }}
port: {{ .port }}
name: {{ .name }}
visibilityName: {{ .visibilityName }}
create: {{ .create }}
username: {{ .username }}
secret: {{ required "externalDatabase.passwordSecret.name is empty: it is the Secret with the database's password" .passwordSecret.name }}
key: {{ .passwordSecret.key }}
tls: {{ toJson .tls }}
{{- end -}}
{{- end -}}
{{- end }}

{{- /* What each pod has: the restricted Pod Security profile, as the images' user temporal. */ -}}
{{- define "temporal.pod" -}}
automountServiceAccountToken: false
enableServiceLinks: false
securityContext:
  runAsNonRoot: true
  runAsUser: 1000
  runAsGroup: 1000
  seccompProfile:
    type: RuntimeDefault
{{- with .Values.imagePullSecrets }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}

{{- define "temporal.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}
