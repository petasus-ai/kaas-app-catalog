{{- define "superset.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "superset.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "superset.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /* The path of the value url, such as /superset: Superset answers below it alone. Empty for none. */ -}}
{{- define "superset.root" -}}
{{- (urlParse .Values.url).path | trimSuffix "/" -}}
{{- end }}

{{- /*
A key of a Secret, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "superset.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /*
What the three containers share, called with (list $ <name> <database> <cache>). It ends in the list of
variables, to which each adds its own.
*/ -}}
{{- define "superset.container" -}}
{{- $root := index . 0 -}}
{{- $name := index . 1 -}}
{{- $db := index . 2 -}}
{{- $cache := index . 3 -}}
image: {{ $root.Values.image.registry }}/{{ $root.Values.image.repository }}:{{ $root.Values.image.tag }}
imagePullPolicy: {{ $root.Values.image.pullPolicy }}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities:
    drop: [ALL]
volumeMounts:
- name: config
  mountPath: /app/pythonpath/superset_config.py
  subPath: superset_config.py
  readOnly: true
- name: config
  mountPath: /etc/superset
  readOnly: true
- name: tmp
  mountPath: /tmp
- name: tmp
  mountPath: /app/superset_home
  subPath: home
- name: drivers
  mountPath: /drivers
env:
- name: SUPERSET_SECRET_KEY
  valueFrom:
    secretKeyRef:
      name: {{ $name }}-key
      key: secret-key
- name: SUPERSET_URL
  value: {{ $root.Values.url | trimSuffix "/" | quote }}
{{- with include "superset.root" $root }}
- name: SUPERSET_APP_ROOT
  value: {{ . | quote }}
{{- end }}
- name: DB_HOST
  value: {{ $db.host | quote }}
- name: DB_PORT
  value: {{ $db.port | quote }}
- name: DB_NAME
  value: {{ $db.name | quote }}
- name: DB_USER
  value: {{ $db.username | quote }}
- name: DB_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.passwordSecret.name | quote }}
      key: {{ $db.passwordSecret.key | quote }}
- name: CACHE_HOST
  value: {{ $cache.host | quote }}
- name: CACHE_PORT
  value: {{ $cache.port | quote }}
{{- if $cache.passwordSecret.name }}
- name: CACHE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $cache.passwordSecret.name | quote }}
      key: {{ $cache.passwordSecret.key | quote }}
{{- end }}
{{- with $root.Values.extraEnv }}
{{ toYaml . }}
{{- end }}
{{- end }}
