{{- define "langfuse.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* Called with (list $ <component>), web or worker. */ -}}
{{- define "langfuse.selectorLabels" -}}
{{- $root := index . 0 -}}
app.kubernetes.io/name: {{ $root.Chart.Name }}
app.kubernetes.io/instance: {{ $root.Release.Name }}
app.kubernetes.io/component: {{ index . 1 }}
{{- end }}

{{- /*
A key of a Secret, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "langfuse.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* An environment variable from a Secret, called with (list <variable> <Secret> <key>). */ -}}
{{- define "langfuse.secretEnv" -}}
- name: {{ index . 0 }}
  valueFrom:
    secretKeyRef:
      name: {{ index . 1 | quote }}
      key: {{ index . 2 | quote }}
{{- end }}

{{- /*
Where the databases are, as YAML: the bundled copy's names when it is enabled, else the external
one's, which then must be given.
*/ -}}
{{- define "langfuse.databases" -}}
{{- $v := .Values }}
{{- $name := .Release.Name }}
{{- $ns := .Release.Namespace }}
{{- $db := deepCopy $v.externalPostgresql }}
{{- if $v.postgresql.enabled }}
{{- $n := printf "%s%s" $name $v.postgresql.nameSuffix }}
{{- $db = dict "host" (printf "%s.%s.svc" $n $ns) "port" 5432 "database" $v.postgresql.auth.database "username" $v.postgresql.auth.username "passwordSecret" (dict "name" $n "key" "password") }}
{{- else if not (and $db.host $db.passwordSecret.name) }}
{{- fail "postgresql.enabled is false: set externalPostgresql.host and externalPostgresql.passwordSecret.name" }}
{{- end }}
{{- $cache := deepCopy $v.externalValkey }}
{{- if $v.valkey.enabled }}
{{- $n := printf "%s%s" $name $v.valkey.nameSuffix }}
{{- $cache = dict "host" (printf "%s.%s.svc" $n $ns) "port" 6379 "passwordSecret" (dict "name" $n "key" "password") }}
{{- else if not $cache.host }}
{{- fail "valkey.enabled is false: set externalValkey.host" }}
{{- end }}
{{- $ch := deepCopy $v.externalClickhouse }}
{{- if $v.clickhouse.enabled }}
{{- $n := printf "%s%s" $name $v.clickhouse.nameSuffix }}
{{- $ch = dict "host" (printf "%s.%s.svc" $n $ns) "httpPort" 8123 "nativePort" 9000 "database" $v.clickhouse.auth.database "username" $v.clickhouse.auth.username "passwordSecret" (dict "name" $n "key" "password") "cluster" false }}
{{- else if not (and $ch.host $ch.passwordSecret.name) }}
{{- fail "clickhouse.enabled is false: set externalClickhouse.host and externalClickhouse.passwordSecret.name" }}
{{- end }}
{{- $s3 := deepCopy $v.externalS3 }}
{{- if $v.seaweedfs.enabled }}
{{- $n := printf "%s%s" $name $v.seaweedfs.nameSuffix }}
{{- if not (has $v.s3.bucket $v.seaweedfs.buckets) }}
{{- fail (printf "seaweedfs.buckets has no %q, the bucket of s3.bucket" $v.s3.bucket) }}
{{- end }}
{{- $s3 = dict "endpoint" (printf "http://%s.%s.svc:8333" $n $ns) "region" "us-east-1" "accessKeySecret" (dict "name" $n "accessKey" "accessKey" "secretKey" "secretKey") "caConfigMap" "" }}
{{- else if not (and $s3.endpoint $s3.accessKeySecret.name) }}
{{- fail "seaweedfs.enabled is false: set externalS3.endpoint and externalS3.accessKeySecret.name" }}
{{- end }}
{{- dict "postgresql" $db "valkey" $cache "clickhouse" $ch "s3" $s3 | toYaml }}
{{- end }}

{{- /* What the web server, the migrations and the worker all need. */ -}}
{{- define "langfuse.env" -}}
{{- $d := include "langfuse.databases" . | fromYaml }}
- name: NEXTAUTH_URL
  value: {{ required "url: the address users open Langfuse at" .Values.url | trimSuffix "/" | quote }}
{{ include "langfuse.secretEnv" (list "SALT" .Release.Name "salt") }}
{{ include "langfuse.secretEnv" (list "ENCRYPTION_KEY" .Release.Name "encryption-key") }}
# No calls outside from the servers: no usage reports to Langfuse.
- name: TELEMETRY_ENABLED
  value: "false"
- name: DATABASE_HOST
  value: {{ $d.postgresql.host | quote }}
- name: DATABASE_PORT
  value: {{ $d.postgresql.port | toString | quote }}
- name: DATABASE_NAME
  value: {{ $d.postgresql.database | quote }}
- name: DATABASE_USERNAME
  value: {{ $d.postgresql.username | quote }}
{{ include "langfuse.secretEnv" (list "DATABASE_PASSWORD" $d.postgresql.passwordSecret.name $d.postgresql.passwordSecret.key) }}
- name: REDIS_HOST
  value: {{ $d.valkey.host | quote }}
- name: REDIS_PORT
  value: {{ $d.valkey.port | toString | quote }}
{{- with $d.valkey.passwordSecret }}
{{- if .name }}
{{ include "langfuse.secretEnv" (list "REDIS_AUTH" .name .key) }}
{{- end }}
{{- end }}
- name: CLICKHOUSE_URL
  value: {{ printf "http://%s:%v" $d.clickhouse.host $d.clickhouse.httpPort | quote }}
- name: CLICKHOUSE_MIGRATION_URL
  value: {{ printf "clickhouse://%s:%v" $d.clickhouse.host $d.clickhouse.nativePort | quote }}
- name: CLICKHOUSE_DB
  value: {{ $d.clickhouse.database | quote }}
- name: CLICKHOUSE_USER
  value: {{ $d.clickhouse.username | quote }}
{{ include "langfuse.secretEnv" (list "CLICKHOUSE_PASSWORD" $d.clickhouse.passwordSecret.name $d.clickhouse.passwordSecret.key) }}
- name: CLICKHOUSE_CLUSTER_ENABLED
  value: {{ $d.clickhouse.cluster | quote }}
{{- if $d.s3.caConfigMap }}
- name: NODE_EXTRA_CA_CERTS
  value: /etc/langfuse/s3-ca/ca.crt
{{- end }}
{{- range list "EVENT" "MEDIA" }}
- name: LANGFUSE_S3_{{ . }}_UPLOAD_BUCKET
  value: {{ $.Values.s3.bucket | quote }}
- name: LANGFUSE_S3_{{ . }}_UPLOAD_PREFIX
  value: {{ ternary "events/" "media/" (eq . "EVENT") }}
- name: LANGFUSE_S3_{{ . }}_UPLOAD_REGION
  value: {{ $d.s3.region | quote }}
{{- if and (eq . "MEDIA") $.Values.s3.publicEndpoint }}
- name: LANGFUSE_S3_MEDIA_UPLOAD_ENDPOINT
  value: {{ $.Values.s3.publicEndpoint | quote }}
- name: LANGFUSE_S3_MEDIA_UPLOAD_INTERNAL_ENDPOINT
  value: {{ $d.s3.endpoint | quote }}
{{- else }}
- name: LANGFUSE_S3_{{ . }}_UPLOAD_ENDPOINT
  value: {{ $d.s3.endpoint | quote }}
{{- end }}
- name: LANGFUSE_S3_{{ . }}_UPLOAD_FORCE_PATH_STYLE
  value: "true"
{{ include "langfuse.secretEnv" (list (printf "LANGFUSE_S3_%s_UPLOAD_ACCESS_KEY_ID" .) $d.s3.accessKeySecret.name $d.s3.accessKeySecret.accessKey) }}
{{ include "langfuse.secretEnv" (list (printf "LANGFUSE_S3_%s_UPLOAD_SECRET_ACCESS_KEY" .) $d.s3.accessKeySecret.name $d.s3.accessKeySecret.secretKey) }}
{{- end }}
{{- end }}

{{- /* The certificate of the storage's own authority, called with what langfuse.databases gives. */ -}}
{{- define "langfuse.caVolume" -}}
{{- if .s3.caConfigMap -}}
volumes:
- name: s3-ca
  configMap:
    name: {{ .s3.caConfigMap | quote }}
{{- end }}
{{- end }}

{{- define "langfuse.caMount" -}}
{{- if .s3.caConfigMap -}}
volumeMounts:
- name: s3-ca
  mountPath: /etc/langfuse/s3-ca
  readOnly: true
{{- end }}
{{- end }}

{{- define "langfuse.podSettings" -}}
automountServiceAccountToken: false
# A Service named database would give a DATABASE_PORT of its own.
enableServiceLinks: false
securityContext:
  runAsNonRoot: true
  runAsUser: 1001
  runAsGroup: 1001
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

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "langfuse.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}
