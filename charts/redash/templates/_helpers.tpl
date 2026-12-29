{{- define "redash.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "redash.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "redash.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "redash.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /*
What the containers share, called with (list $ <their name> <database> <cache>). It ends in the list of
variables, to which each adds its own.
*/ -}}
{{- define "redash.container" -}}
{{- $root := index . 0 -}}
{{- $name := $root.Release.Name -}}
{{- $db := index . 2 -}}
{{- $cache := index . 3 -}}
name: {{ index . 1 }}
image: {{ $root.Values.image.registry }}/{{ $root.Values.image.repository }}:{{ $root.Values.image.tag }}
imagePullPolicy: {{ $root.Values.image.pullPolicy }}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities:
    drop: [ALL]
volumeMounts:
- name: config
  mountPath: /etc/redash
  readOnly: true
# Each has its own: the two groups of workers write files of the same names.
- name: tmp
  mountPath: /tmp
  subPath: {{ index . 1 }}
env:
- name: HOME
  value: /tmp
- name: PYTHONUNBUFFERED
  value: "0"
- name: REDASH_COOKIE_SECRET
  valueFrom:
    secretKeyRef:
      name: {{ $name }}-key
      key: cookie-secret
- name: REDASH_SECRET_KEY
  valueFrom:
    secretKeyRef:
      name: {{ $name }}-key
      key: secret-key
- name: DB_HOST
  value: {{ $db.host | quote }}
- name: DB_PORT
  value: {{ $db.port | quote }}
- name: DB_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.passwordSecret.name | quote }}
      key: {{ $db.passwordSecret.key | quote }}
# Kubernetes puts the passwords in: the values here have none.
- name: REDASH_DATABASE_URL
  value: {{ printf "postgresql://%s:$(DB_PASSWORD)@$(DB_HOST):$(DB_PORT)/%s" $db.username $db.name | quote }}
{{- if $cache.passwordSecret.name }}
- name: CACHE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $cache.passwordSecret.name | quote }}
      key: {{ $cache.passwordSecret.key | quote }}
{{- end }}
- name: REDASH_REDIS_URL
  value: {{ printf "redis://%s%s:%v/0" (ternary ":$(CACHE_PASSWORD)@" "" (ne $cache.passwordSecret.name "")) $cache.host $cache.port | quote }}
{{- with $root.Values.url }}
- name: REDASH_HOST
  value: {{ . | quote }}
{{- end }}
# It asks version.redash.io for a newer version otherwise, and tells it how much is used.
- name: REDASH_VERSION_CHECK
  value: "false"
- name: SQLALCHEMY_ENABLE_POOL_PRE_PING
  value: "true"
{{- with $root.Values.extraEnv }}
{{ toYaml . }}
{{- end }}
{{- end }}
