{{- define "label-studio.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "label-studio.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "label-studio.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret of the release, called with (list $ <Secret> <key> <new value>): the Secret's when
there is one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of
whoever installs; the console's project roles that may install an app may read the project's
Secrets.
*/ -}}
{{- define "label-studio.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The database: the one that comes with it, or the one given. */ -}}
{{- define "label-studio.database" -}}
{{- if .Values.postgresql.enabled -}}
{{- $db := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
{{- dict "host" (printf "%s.%s.svc" $db .Release.Namespace) "port" 5432 "name" .Values.postgresql.auth.database "username" .Values.postgresql.auth.username "secret" $db "key" "password" | toYaml -}}
{{- else -}}
{{- $secret := required "database.passwordSecret.name is needed with postgresql.enabled: false" .Values.database.passwordSecret.name -}}
{{- dict "host" (required "database.host is needed with postgresql.enabled: false" .Values.database.host) "port" .Values.database.port "name" .Values.database.name "username" .Values.database.username "secret" $secret "key" .Values.database.passwordSecret.key | toYaml -}}
{{- end -}}
{{- end }}

{{- /* What every container has: the image, the profile and room for what it writes. */ -}}
{{- define "label-studio.container" -}}
image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
imagePullPolicy: {{ .Values.image.pullPolicy }}
securityContext:
  allowPrivilegeEscalation: false
  capabilities:
    drop: [ALL]
{{- end }}
