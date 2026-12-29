{{- define "erpnext.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "erpnext.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "erpnext.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "erpnext.image" -}}
image: {{ .registry }}/{{ .repository }}:{{ .tag }}
imagePullPolicy: {{ .pullPolicy }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "erpnext.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /*
Valkey, for Frappe: the work that waits is in its database 0, what is remembered for a while in 1.
*/ -}}
{{- define "erpnext.valkeyEnv" -}}
{{- $at := .Values.externalValkey -}}
{{- if .Values.valkey.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.valkey.nameSuffix -}}
{{- $at = dict "host" (printf "%s.%s.svc" $name .Release.Namespace) "port" 6379 "passwordSecret" (dict "name" $name "key" "password") -}}
{{- else if not $at.host -}}
{{- fail "valkey.enabled is false: set externalValkey.host" -}}
{{- end -}}
{{- $sign := "" -}}
{{- if $at.passwordSecret.name -}}
{{- $sign = ":$(VALKEY_PASSWORD)@" -}}
- name: VALKEY_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $at.passwordSecret.name }}
      key: {{ $at.passwordSecret.key }}
{{ end -}}
- name: FRAPPE_REDIS_QUEUE
  value: "redis://{{ $sign }}{{ $at.host }}:{{ $at.port }}/0"
- name: FRAPPE_REDIS_CACHE
  value: "redis://{{ $sign }}{{ $at.host }}:{{ $at.port }}/1"
{{- end }}

{{- /* What the containers have: the image, the site's files, and where the database and Valkey are. More
of the environment can follow. The image's programs write beside themselves, so their root is not
read-only. */ -}}
{{- define "erpnext.container" -}}
{{ include "erpnext.image" .Values.image }}
securityContext:
  allowPrivilegeEscalation: false
  capabilities:
    drop: [ALL]
volumeMounts:
- name: sites
  mountPath: /home/frappe/frappe-bench/sites
  subPath: sites
- name: logs
  mountPath: /home/frappe/frappe-bench/logs
- name: scripts
  mountPath: /scripts
env:
{{- $db := .Values.externalDatabase }}
{{- if .Values.mariadb.enabled }}
{{- $name := printf "%s%s" .Release.Name .Values.mariadb.nameSuffix }}
{{- $db = dict "host" (printf "%s.%s.svc" $name .Release.Namespace) "port" 3306 "name" .Values.mariadb.auth.database "username" .Values.mariadb.auth.username "passwordSecret" (dict "name" $name "key" "password") }}
{{- else if not $db.host }}
{{- fail "mariadb.enabled is false: set externalDatabase.host" }}
{{- end }}
- name: FRAPPE_DB_HOST
  value: {{ $db.host | quote }}
- name: FRAPPE_DB_PORT
  value: {{ $db.port | quote }}
- name: FRAPPE_DB_NAME
  value: {{ $db.name | quote }}
- name: FRAPPE_DB_USER
  value: {{ $db.username | quote }}
- name: FRAPPE_DB_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ required "externalDatabase.passwordSecret.name is empty: it is the Secret with the database's password" $db.passwordSecret.name }}
      key: {{ $db.passwordSecret.key }}
{{ include "erpnext.valkeyEnv" . }}
{{- end }}
