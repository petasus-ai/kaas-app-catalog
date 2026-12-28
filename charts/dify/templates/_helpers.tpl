{{- /* The labels of an object, called with (list $ <component>). */ -}}
{{- define "dify.labels" -}}
{{- $root := index . 0 -}}
helm.sh/chart: {{ printf "%s-%s" $root.Chart.Name $root.Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "dify.selectorLabels" . }}
app.kubernetes.io/version: {{ $root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ $root.Release.Service }}
{{- end }}

{{- define "dify.selectorLabels" -}}
{{- $root := index . 0 -}}
app.kubernetes.io/name: {{ $root.Chart.Name }}
app.kubernetes.io/instance: {{ $root.Release.Name }}
app.kubernetes.io/component: {{ index . 1 }}
{{- end }}

{{- /*
A key of the Secret <release>, called with (list $ <key> <new value>): the Secret's when there is one,
so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever installs;
the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "dify.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace $root.Release.Name -}}
{{- if and $existing $existing.data (index $existing.data (index . 1)) -}}
{{- index $existing.data (index . 1) | b64dec -}}
{{- else -}}
{{- index . 2 -}}
{{- end -}}
{{- end }}

{{- /* An image, called with (list $ <its name under images>). */ -}}
{{- define "dify.image" -}}
{{- $image := index (index . 0).Values.images (index . 1) -}}
image: {{ $image.registry }}/{{ $image.repository }}:{{ $image.tag }}
imagePullPolicy: {{ (index . 0).Values.imagePullPolicy }}
{{- end }}

{{- /* The restricted Pod Security profile. */ -}}
{{- define "dify.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* What every pod has, called with (list $ <user>). */ -}}
{{- define "dify.pod" -}}
automountServiceAccountToken: false
enableServiceLinks: false
securityContext:
  runAsNonRoot: true
  runAsUser: {{ index . 1 }}
  runAsGroup: {{ index . 1 }}
  fsGroup: {{ index . 1 }}
  fsGroupChangePolicy: OnRootMismatch
  seccompProfile:
    type: RuntimeDefault
{{- include "dify.placement" (index . 0) }}
{{- end }}

{{- define "dify.placement" -}}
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

{{- /* The databases: the bundled ones, whose names are as their charts make them, or those given. */ -}}
{{- define "dify.database" -}}
{{- if .Values.postgresql.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
{{- dict "host" (printf "%s.%s.svc" $name .Release.Namespace) "port" 5432 "name" .Values.postgresql.auth.database "username" .Values.postgresql.auth.username "secret" $name "key" "password" | toYaml -}}
{{- else -}}
{{- $db := .Values.database -}}
{{- dict "host" (required "postgresql.enabled is false: give the database's address in database.host" $db.host) "port" $db.port "name" $db.name "username" $db.username "secret" (required "database.passwordSecret.name is empty: it is the Secret with the database's password" $db.passwordSecret.name) "key" $db.passwordSecret.key | toYaml -}}
{{- end -}}
{{- end }}

{{- define "dify.cache" -}}
{{- if .Values.valkey.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.valkey.nameSuffix -}}
{{- dict "host" (printf "%s.%s.svc" $name .Release.Namespace) "port" 6379 "secret" $name "key" "password" | toYaml -}}
{{- else -}}
{{- $cache := .Values.cache -}}
{{- dict "host" (required "valkey.enabled is false: give the cache's address in cache.host" $cache.host) "port" $cache.port "secret" (required "cache.passwordSecret.name is empty: it is the Secret with the cache's password" $cache.passwordSecret.name) "key" $cache.passwordSecret.key | toYaml -}}
{{- end -}}
{{- end }}

{{- define "dify.vectorStore" -}}
{{- if .Values.qdrant.enabled -}}
{{- $name := include "qdrant.fullname" .Subcharts.qdrant.Subcharts.qdrant -}}
{{- dict "url" (printf "http://%s.%s.svc:6333" $name .Release.Namespace) "secret" (printf "%s-apikey" $name) "key" "api-key" | toYaml -}}
{{- else -}}
{{- $store := .Values.vectorStore -}}
{{- dict "url" (required "qdrant.enabled is false: give a Qdrant's address in vectorStore.url" $store.url) "secret" $store.apiKeySecret.name "key" $store.apiKeySecret.key | toYaml -}}
{{- end -}}
{{- end }}

{{- /* The address people open; the Service's when none is given. */ -}}
{{- define "dify.url" -}}
{{- .Values.url | default (printf "http://%s.%s.svc" .Release.Name .Release.Namespace) | trimSuffix "/" -}}
{{- end }}

{{- /* A variable from a Secret, called with (list <variable> <Secret> <key>). */ -}}
{{- define "dify.secretEnv" -}}
- name: {{ index . 0 }}
  valueFrom:
    secretKeyRef:
      name: {{ index . 1 | quote }}
      key: {{ index . 2 | quote }}
{{- end }}

{{- /* The databases' variables, which the API and the plugin daemon read by the same names. */ -}}
{{- define "dify.databaseEnv" -}}
{{- $db := include "dify.database" . | fromYaml -}}
{{- $cache := include "dify.cache" . | fromYaml -}}
- name: DB_TYPE
  value: postgresql
- name: DB_HOST
  value: {{ $db.host | quote }}
- name: DB_PORT
  value: {{ $db.port | quote }}
- name: DB_USERNAME
  value: {{ $db.username | quote }}
{{ include "dify.secretEnv" (list "DB_PASSWORD" $db.secret $db.key) }}
- name: REDIS_HOST
  value: {{ $cache.host | quote }}
- name: REDIS_PORT
  value: {{ $cache.port | quote }}
{{ include "dify.secretEnv" (list "REDIS_PASSWORD" $cache.secret $cache.key) }}
{{- end }}

{{- /* What the API, the worker and the scheduler are told, called with (list $ <MODE>). */ -}}
{{- define "dify.apiEnv" -}}
{{- $root := index . 0 -}}
{{- $v := $root.Values -}}
{{- $name := $root.Release.Name -}}
{{- $url := include "dify.url" $root -}}
{{- $given := trimSuffix "/" $v.url -}}
{{- $db := include "dify.database" $root | fromYaml -}}
{{- $cache := include "dify.cache" $root | fromYaml -}}
{{- $store := include "dify.vectorStore" $root | fromYaml -}}
- name: MODE
  value: {{ index . 1 }}
- name: HOME
  value: /tmp
{{ include "dify.secretEnv" (list "SECRET_KEY" $name "secret-key") }}
{{ include "dify.secretEnv" (list "INIT_PASSWORD" $name "init-password") }}
{{ include "dify.databaseEnv" $root }}
- name: DB_DATABASE
  value: {{ $db.name | quote }}
# PostgreSQL gives 100 connections by default, to share with the plugin daemon.
- name: SQLALCHEMY_POOL_SIZE
  value: "15"
- name: SQLALCHEMY_MAX_OVERFLOW
  value: "10"
- name: CELERY_BROKER_URL
  value: {{ printf "redis://:$(REDIS_PASSWORD)@%s:%v/1" $cache.host $cache.port | quote }}
- name: VECTOR_STORE
  value: qdrant
- name: QDRANT_URL
  value: {{ $store.url | quote }}
{{- if $store.secret }}
{{ include "dify.secretEnv" (list "QDRANT_API_KEY" $store.secret $store.key) }}
{{- end }}
{{- if $v.s3.endpoint }}
{{- $s3 := required "s3.secret.name is empty: it is the Secret with the keys of the S3 storage" $v.s3.secret.name }}
- name: STORAGE_TYPE
  value: s3
- name: S3_ENDPOINT
  value: {{ $v.s3.endpoint | quote }}
- name: S3_REGION
  value: {{ $v.s3.region | quote }}
- name: S3_BUCKET_NAME
  value: {{ $v.s3.bucket | quote }}
- name: S3_ADDRESS_STYLE
  value: path
{{ include "dify.secretEnv" (list "S3_ACCESS_KEY" $s3 $v.s3.secret.accessKey) }}
{{ include "dify.secretEnv" (list "S3_SECRET_KEY" $s3 $v.s3.secret.secretKey) }}
{{- else }}
- name: STORAGE_TYPE
  value: opendal
- name: OPENDAL_SCHEME
  value: fs
- name: OPENDAL_FS_ROOT
  value: /app/api/storage
{{- end }}
- name: CONSOLE_API_URL
  value: {{ $given | quote }}
- name: CONSOLE_WEB_URL
  value: {{ $given | quote }}
- name: APP_WEB_URL
  value: {{ $given | quote }}
- name: FILES_URL
  value: {{ $given | quote }}
- name: SERVICE_API_URL
  value: {{ $url | quote }}
- name: TRIGGER_URL
  value: {{ $url | quote }}
- name: ENDPOINT_URL_TEMPLATE
  value: {{ printf "%s/e/{hook_id}" $url | quote }}
- name: INTERNAL_FILES_URL
  value: {{ printf "http://%s-api.%s.svc:5001" $name $root.Release.Namespace | quote }}
- name: CONSOLE_CORS_ALLOW_ORIGINS
  value: {{ $given | default "*" | quote }}
- name: RESPECT_XFORWARD_HEADERS_ENABLED
  value: "true"
- name: ENABLE_COLLABORATION_MODE
  value: {{ not (empty $given) | quote }}
- name: PLUGIN_DAEMON_URL
  value: {{ printf "http://%s-plugin-daemon:5002" $name | quote }}
{{ include "dify.secretEnv" (list "PLUGIN_DAEMON_KEY" $name "plugin-daemon-key") }}
{{ include "dify.secretEnv" (list "INNER_API_KEY_FOR_PLUGIN" $name "inner-api-key") }}
- name: CODE_EXECUTION_ENDPOINT
  value: {{ printf "http://%s-sandbox:8194" $name | quote }}
{{ include "dify.secretEnv" (list "CODE_EXECUTION_API_KEY" $name "sandbox-key") }}
- name: SSRF_PROXY_HTTP_URL
  value: {{ printf "http://%s-ssrf-proxy:3128" $name | quote }}
- name: SSRF_PROXY_HTTPS_URL
  value: {{ printf "http://%s-ssrf-proxy:3128" $name | quote }}
- name: UPLOAD_FILE_SIZE_LIMIT
  value: {{ $v.uploadLimitMB | quote }}
# Nothing asks the Internet by itself: the marketplace, templates, a newer version, reports of use.
- name: MARKETPLACE_ENABLED
  value: {{ $v.marketplace | quote }}
- name: ENABLE_CHECK_UPGRADABLE_PLUGIN_TASK
  value: {{ $v.marketplace | quote }}
- name: CREATORS_PLATFORM_FEATURES_ENABLED
  value: "false"
- name: HOSTED_FETCH_APP_TEMPLATES_MODE
  value: builtin
- name: HOSTED_FETCH_PIPELINE_TEMPLATES_MODE
  value: builtin
- name: ENABLE_LEARN_APP
  value: "false"
- name: CHECK_UPDATE_URL
  value: ""
- name: DISABLE_TELEMETRY
  value: "true"
- name: DO_NOT_TRACK
  value: "true"
- name: SCARF_NO_ANALYTICS
  value: "true"
{{- with $v.extraEnv }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{- /* The API's and the worker's places to write to, and the volume of files where there is no S3. */ -}}
{{- define "dify.apiMounts" -}}
- name: tmp
  mountPath: /tmp
{{- if not .Values.s3.endpoint }}
- name: files
  mountPath: /app/api/storage
{{- end }}
{{- end }}

{{- define "dify.apiVolumes" -}}
- name: tmp
  emptyDir: {}
{{- if not .Values.s3.endpoint }}
- name: files
  persistentVolumeClaim:
    claimName: {{ .Release.Name }}-files
{{- end }}
{{- end }}

{{- /*
Waits in an init container of the API's image, called with (list $ <Python that fails until it is time>).
*/ -}}
{{- define "dify.wait" -}}
- name: wait
  {{- include "dify.image" (list (index . 0) "api") | nindent 2 }}
  command:
  - python3
  - -c
  - |
    import os, socket, time, urllib.request
    while True:
        try:
            {{- index . 1 | nindent 12 }}
            break
        except OSError as error:
            print("waiting:", error, flush=True)
            time.sleep(3)
  env:
    {{- include "dify.databaseEnv" (index . 0) | nindent 4 }}
  resources:
    requests:
      cpu: 10m
      memory: 32Mi
    limits:
      memory: 128Mi
  securityContext:
    {{- include "dify.containerSecurityContext" . | nindent 4 }}
{{- end }}

{{- define "dify.waitForDatabases" -}}
for name in ("DB", "REDIS"):
    socket.create_connection((os.environ[name + "_HOST"], int(os.environ[name + "_PORT"])), 3).close()
{{- end }}

{{- /* The API answers once it has brought the database to its version. */ -}}
{{- define "dify.waitForAPI" -}}
urllib.request.urlopen("http://{{ .Release.Name }}-api:5001/health", timeout=3).close()
{{- end }}
