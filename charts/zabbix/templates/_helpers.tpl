{{- define "zabbix.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "zabbix.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "zabbix.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "zabbix.image" -}}
image: {{ .registry }}/{{ .repository }}:{{ .tag }}
imagePullPolicy: {{ .pullPolicy }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "zabbix.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The database, as YAML: the copy of postgresql, or the one of externalDatabase. */ -}}
{{- define "zabbix.database" -}}
{{- if .Values.postgresql.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
host: {{ printf "%s.%s.svc" $name .Release.Namespace }}
port: 5432
name: {{ .Values.postgresql.auth.database }}
username: {{ .Values.postgresql.auth.username }}
secret: {{ $name }}
key: password
tls: false
{{- else -}}
{{- with .Values.externalDatabase -}}
host: {{ required "externalDatabase.host is empty, and postgresql.enabled is false" .host }}
port: {{ .port }}
name: {{ .name }}
username: {{ .username }}
secret: {{ required "externalDatabase.passwordSecret.name is empty: it is the Secret with the database's password" .passwordSecret.name }}
key: {{ .passwordSecret.key }}
tls: {{ .tls }}
{{- end -}}
{{- end -}}
{{- end }}

{{- /* How the server and the web page reach the database, as the images' variables. */ -}}
{{- define "zabbix.databaseEnv" -}}
{{- $db := include "zabbix.database" . | fromYaml -}}
- name: DB_SERVER_HOST
  value: {{ $db.host | quote }}
- name: DB_SERVER_PORT
  value: {{ $db.port | quote }}
- name: POSTGRES_DB
  value: {{ $db.name | quote }}
- name: POSTGRES_USER
  value: {{ $db.username | quote }}
- name: POSTGRES_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.secret }}
      key: {{ $db.key }}
{{- if $db.tls }}
- name: ZBX_DBTLSCONNECT
  value: required
- name: ZBX_DB_ENCRYPTION
  value: "true"
{{- end }}
{{- end }}

{{- /* What each pod has: the restricted Pod Security profile, as the images' user zabbix. */ -}}
{{- define "zabbix.pod" -}}
automountServiceAccountToken: false
enableServiceLinks: false
securityContext:
  runAsNonRoot: true
  runAsUser: 1997
  runAsGroup: 1995
  fsGroup: 1995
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

{{- /* The images write their configuration files at the start, so their root is not read-only. */ -}}
{{- define "zabbix.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* What the import from NetBox reads, by its Job and its CronJob. */ -}}
{{- define "zabbix.netboxImportEnv" -}}
{{- with .Values.netboxImport -}}
- name: NETBOX_URL
  value: {{ .url | quote }}
- name: NETBOX_PUBLIC_URL
  value: {{ .publicUrl | quote }}
- name: NETBOX_TOKEN
  valueFrom:
    secretKeyRef:
      name: {{ .tokenSecret.name | quote }}
      key: {{ .tokenSecret.key | quote }}
- name: ZABBIX_API
  value: {{ printf "http://%s-web.%s.svc/api_jsonrpc.php" $.Release.Name $.Release.Namespace | quote }}
- name: HOST_GROUP
  value: {{ .hostGroup | quote }}
- name: TEMPLATES
  value: {{ toJson .templates | quote }}
- name: IMPORT_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $.Release.Name }}-netbox-import
      key: password
{{- end }}
{{- end }}

{{- define "zabbix.netboxImportContainer" -}}
{{- with .Values.netboxImport -}}
{{ include "zabbix.image" .image }}
resources:
  {{- toYaml .resources | nindent 2 }}
securityContext:
  {{- include "zabbix.containerSecurityContext" $ | nindent 2 }}
  readOnlyRootFilesystem: true
volumeMounts:
- name: program
  mountPath: /app
{{- end }}
{{- end }}
