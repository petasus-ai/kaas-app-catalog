{{- /* Called with (list $ <component>): the page is one, the API another. */ -}}
{{- define "onyx.labels" -}}
{{- $root := index . 0 -}}
helm.sh/chart: {{ printf "%s-%s" $root.Chart.Name $root.Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "onyx.selectorLabels" . }}
app.kubernetes.io/version: {{ $root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ $root.Release.Service }}
{{- end }}

{{- define "onyx.selectorLabels" -}}
{{- $root := index . 0 -}}
app.kubernetes.io/name: {{ $root.Chart.Name }}
app.kubernetes.io/instance: {{ $root.Release.Name }}
app.kubernetes.io/component: {{ index . 1 }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "onyx.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "onyx.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* What both pods have. */ -}}
{{- define "onyx.pod" -}}
automountServiceAccountToken: false
enableServiceLinks: false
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



{{- define "onyx.secretEnv" -}}
- name: {{ index . 0 }}
  valueFrom:
    secretKeyRef:
      name: {{ index . 1 | quote }}
      key: {{ index . 2 | quote }}
{{- end }}

{{- /*
What the API and the background have alike: where the databases are, with their passwords from the
Secrets of the subcharts or of others, and what is set for the Community Edition. WAIT_FOR is for
setup.py: Onyx itself ends when a database is not there yet.
*/ -}}
{{- define "onyx.env" -}}
{{- $v := .Values -}}
{{- $ns := .Release.Namespace -}}
{{- $release := .Release.Name -}}
{{- $wait := list (printf "%s-models.%s.svc:9000" $release $ns) -}}
- name: HOME
  value: /tmp
- name: WEB_DOMAIN
  value: {{ $v.url | default "http://localhost:3000" | trimSuffix "/" | quote }}
- name: AUTH_TYPE
  value: basic
- name: DISABLE_TELEMETRY
  value: "true"
# Else it fetches a list of models to offer from GitHub.
- name: AUTO_LLM_CONFIG_URL
  value: ""
{{ include "onyx.secretEnv" (list "USER_AUTH_SECRET" $release "user-auth-secret") }}
{{ include "onyx.secretEnv" (list "DB_READONLY_PASSWORD" $release "db-readonly-password") }}
- name: MODEL_SERVER_HOST
  value: {{ $release }}-models.{{ $ns }}.svc
- name: MODEL_SERVER_PORT
  value: "9000"
- name: INDEXING_MODEL_SERVER_HOST
  value: {{ $release }}-models.{{ $ns }}.svc
- name: INDEXING_MODEL_SERVER_PORT
  value: "9000"
{{- if $v.postgresql.enabled }}
{{- $name := printf "%s%s" $release $v.postgresql.nameSuffix }}
{{- $wait = append $wait (printf "%s.%s.svc:5432" $name $ns) }}
- name: POSTGRES_HOST
  value: {{ $name }}.{{ $ns }}.svc
- name: POSTGRES_PORT
  value: "5432"
- name: POSTGRES_DB
  value: {{ $v.postgresql.auth.database | quote }}
- name: POSTGRES_USER
  value: {{ $v.postgresql.auth.username | quote }}
{{ include "onyx.secretEnv" (list "POSTGRES_PASSWORD" $name "password") }}
{{- else }}
{{- with $v.database }}
{{- $wait = append $wait (printf "%s:%v" (required "database.host is empty: give a PostgreSQL's address, or set postgresql.enabled" .host) .port) }}
- name: POSTGRES_HOST
  value: {{ .host | quote }}
- name: POSTGRES_PORT
  value: {{ .port | quote }}
- name: POSTGRES_DB
  value: {{ .name | quote }}
- name: POSTGRES_USER
  value: {{ .username | quote }}
{{ include "onyx.secretEnv" (list "POSTGRES_PASSWORD" (required "database.passwordSecret.name is empty: it is the Secret with the database's password" .passwordSecret.name) .passwordSecret.key) }}
{{- end }}
{{- end }}
{{- if $v.valkey.enabled }}
{{- $name := printf "%s%s" $release $v.valkey.nameSuffix }}
{{- $wait = append $wait (printf "%s.%s.svc:6379" $name $ns) }}
- name: REDIS_HOST
  value: {{ $name }}.{{ $ns }}.svc
- name: REDIS_PORT
  value: "6379"
{{ include "onyx.secretEnv" (list "REDIS_PASSWORD" $name "password") }}
{{- else }}
{{- with $v.cache }}
{{- $wait = append $wait (printf "%s:%v" (required "cache.host is empty: give a Valkey's address, or set valkey.enabled" .host) .port) }}
- name: REDIS_HOST
  value: {{ .host | quote }}
- name: REDIS_PORT
  value: {{ .port | quote }}
{{- if .passwordSecret.name }}
{{ include "onyx.secretEnv" (list "REDIS_PASSWORD" .passwordSecret.name .passwordSecret.key) }}
{{- end }}
{{- end }}
{{- end }}
- name: FILE_STORE_BACKEND
  value: s3
{{- if $v.seaweedfs.enabled }}
{{- $name := printf "%s%s" $release $v.seaweedfs.nameSuffix }}
{{- $wait = append $wait (printf "%s.%s.svc:8333" $name $ns) }}
- name: S3_ENDPOINT_URL
  value: http://{{ $name }}.{{ $ns }}.svc:8333
- name: AWS_REGION_NAME
  value: us-east-1
- name: S3_FILE_STORE_BUCKET_NAME
  value: {{ first $v.seaweedfs.buckets | required "seaweedfs.buckets is empty: Onyx wants one" | quote }}
{{ include "onyx.secretEnv" (list "S3_AWS_ACCESS_KEY_ID" $name "accessKey") }}
{{ include "onyx.secretEnv" (list "S3_AWS_SECRET_ACCESS_KEY" $name "secretKey") }}
{{- else }}
{{- with $v.objectStorage }}
{{- if .endpoint }}
- name: S3_ENDPOINT_URL
  value: {{ .endpoint | quote }}
{{- end }}
- name: AWS_REGION_NAME
  value: {{ .region | quote }}
- name: S3_FILE_STORE_BUCKET_NAME
  value: {{ required "objectStorage.bucket is empty: give a bucket, or set seaweedfs.enabled" .bucket | quote }}
{{- $secret := required "objectStorage.accessKeySecret is empty: it is the Secret with the bucket's keys" .accessKeySecret }}
{{ include "onyx.secretEnv" (list "S3_AWS_ACCESS_KEY_ID" $secret "accessKey") }}
{{ include "onyx.secretEnv" (list "S3_AWS_SECRET_ACCESS_KEY" $secret "secretKey") }}
{{- end }}
{{- end }}
{{- if $v.opensearch.enabled }}
{{- $name := printf "%s-search" $release }}
{{- $wait = append $wait (printf "%s.%s.svc:9200" $name $ns) }}
- name: OPENSEARCH_HOST
  value: {{ $name }}.{{ $ns }}.svc
- name: OPENSEARCH_REST_API_PORT
  value: "9200"
- name: OPENSEARCH_USE_SSL
  value: "false"
- name: OPENSEARCH_ADMIN_USERNAME
  value: admin
{{ include "onyx.secretEnv" (list "OPENSEARCH_ADMIN_PASSWORD" $name "password") }}
{{- else }}
{{- with $v.externalOpensearch }}
{{- $url := urlParse (required "externalOpensearch.url is empty: give an OpenSearch's address, or set opensearch.enabled" .url) }}
{{- $tls := eq $url.scheme "https" }}
{{- $port := regexFind "[0-9]+$" (regexFind ":[0-9]+$" $url.host) | default (ternary "443" "80" $tls) }}
{{- $wait = append $wait (printf "%s:%s" $url.hostname $port) }}
- name: OPENSEARCH_HOST
  value: {{ $url.hostname | quote }}
- name: OPENSEARCH_REST_API_PORT
  value: {{ $port | quote }}
- name: OPENSEARCH_USE_SSL
  value: {{ $tls | quote }}
- name: OPENSEARCH_VERIFY_CERTS
  value: {{ .verifyCertificate | quote }}
- name: OPENSEARCH_ADMIN_USERNAME
  value: {{ .username | quote }}
{{ include "onyx.secretEnv" (list "OPENSEARCH_ADMIN_PASSWORD" (required "externalOpensearch.passwordSecret.name is empty: it is the Secret with the password" .passwordSecret.name) .passwordSecret.key) }}
{{- end }}
{{- end }}
- name: WAIT_FOR
  value: {{ join " " $wait | quote }}
{{- with $v.extraEnv }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{- /*
The volumes of the API and the background. The empty one over /app/ee hides the code of the Enterprise
Edition: without it, Onyx's server is the Community Edition, as in its own image without that directory.
*/ -}}
{{- define "onyx.mounts" -}}
- name: no-enterprise-code
  mountPath: /app/ee
  readOnly: true
- name: config
  mountPath: /etc/onyx
  readOnly: true
- name: tmp
  mountPath: /tmp
- name: logs
  mountPath: /var/log/onyx
{{- end }}

{{- define "onyx.volumes" -}}
- name: no-enterprise-code
  emptyDir: {}
- name: config
  configMap:
    name: {{ .Release.Name }}
- name: tmp
  emptyDir: {}
- name: logs
  emptyDir: {}
{{- end }}
