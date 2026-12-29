{{- /* Called with (list $ <component>): RAGFlow is one, OpenSearch another. */ -}}
{{- define "ragflow.labels" -}}
{{- $root := index . 0 -}}
helm.sh/chart: {{ printf "%s-%s" $root.Chart.Name $root.Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "ragflow.selectorLabels" . }}
app.kubernetes.io/version: {{ $root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ $root.Release.Service }}
{{- end }}

{{- define "ragflow.selectorLabels" -}}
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
{{- define "ragflow.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "ragflow.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* What both pods have. */ -}}
{{- define "ragflow.pod" -}}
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


{{- /*
What start.sh writes into RAGFlow's configuration: where the databases are, and their passwords, from
the Secrets of the subcharts or of others.
*/ -}}
{{- define "ragflow.secretEnv" -}}
- name: {{ index . 0 }}
  valueFrom:
    secretKeyRef:
      name: {{ index . 1 | quote }}
      key: {{ index . 2 | quote }}
{{- end }}

{{- define "ragflow.storesEnv" -}}
{{- $v := .Values -}}
{{- if $v.mariadb.enabled }}
{{- $name := printf "%s%s" .Release.Name $v.mariadb.nameSuffix }}
- name: DB_HOST
  value: {{ printf "%s.%s.svc" $name .Release.Namespace }}
- name: DB_PORT
  value: "3306"
- name: DB_NAME
  value: {{ $v.mariadb.auth.database | quote }}
- name: DB_USER
  value: {{ $v.mariadb.auth.username | quote }}
{{ include "ragflow.secretEnv" (list "DB_PASSWORD" $name "password") }}
{{- else }}
{{- with $v.database }}
- name: DB_HOST
  value: {{ required "database.host is empty: give a MySQL's address, or set mariadb.enabled" .host | quote }}
- name: DB_PORT
  value: {{ .port | quote }}
- name: DB_NAME
  value: {{ .name | quote }}
- name: DB_USER
  value: {{ .username | quote }}
{{ include "ragflow.secretEnv" (list "DB_PASSWORD" (required "database.passwordSecret.name is empty: it is the Secret with the database's password" .passwordSecret.name) .passwordSecret.key) }}
{{- end }}
{{- end }}
{{- if $v.valkey.enabled }}
{{- $name := printf "%s%s" .Release.Name $v.valkey.nameSuffix }}
- name: CACHE_HOST
  value: {{ printf "%s.%s.svc" $name .Release.Namespace }}
- name: CACHE_PORT
  value: "6379"
{{ include "ragflow.secretEnv" (list "CACHE_PASSWORD" $name "password") }}
{{- else }}
{{- with $v.cache }}
- name: CACHE_HOST
  value: {{ required "cache.host is empty: give a Valkey's address, or set valkey.enabled" .host | quote }}
- name: CACHE_PORT
  value: {{ .port | quote }}
{{- if .passwordSecret.name }}
{{ include "ragflow.secretEnv" (list "CACHE_PASSWORD" .passwordSecret.name .passwordSecret.key) }}
{{- else }}
- name: CACHE_PASSWORD
  value: ""
{{- end }}
{{- end }}
{{- end }}
{{- if $v.seaweedfs.enabled }}
{{- $name := printf "%s%s" .Release.Name $v.seaweedfs.nameSuffix }}
{{- $address := printf "%s.%s.svc:8333" $name .Release.Namespace }}
- name: S3_WAIT
  value: {{ $address }}
- name: S3_ENDPOINT
  value: http://{{ $address }}
- name: S3_REGION
  value: us-east-1
- name: S3_BUCKET
  value: {{ first $v.seaweedfs.buckets | required "seaweedfs.buckets is empty: RAGFlow wants one" | quote }}
{{ include "ragflow.secretEnv" (list "S3_ACCESS_KEY" $name "accessKey") }}
{{ include "ragflow.secretEnv" (list "S3_SECRET_KEY" $name "secretKey") }}
{{- else }}
{{- with $v.objectStorage }}
- name: S3_WAIT
  value: ""
- name: S3_ENDPOINT
  value: {{ .endpoint | quote }}
- name: S3_REGION
  value: {{ .region | quote }}
- name: S3_BUCKET
  value: {{ required "objectStorage.bucket is empty: give a bucket, or set seaweedfs.enabled" .bucket | quote }}
{{- $secret := required "objectStorage.accessKeySecret is empty: it is the Secret with the bucket's keys" .accessKeySecret }}
{{ include "ragflow.secretEnv" (list "S3_ACCESS_KEY" $secret "accessKey") }}
{{ include "ragflow.secretEnv" (list "S3_SECRET_KEY" $secret "secretKey") }}
{{- end }}
{{- end }}
{{- if $v.opensearch.enabled }}
{{- $name := printf "%s-search" .Release.Name }}
- name: OPENSEARCH_URL
  value: http://{{ $name }}.{{ .Release.Namespace }}.svc:9200
- name: OPENSEARCH_USERNAME
  value: admin
- name: OPENSEARCH_INSECURE
  value: "false"
{{ include "ragflow.secretEnv" (list "OPENSEARCH_PASSWORD" $name "password") }}
{{- else }}
{{- with $v.externalOpensearch }}
- name: OPENSEARCH_URL
  value: {{ required "externalOpensearch.url is empty: give an OpenSearch's address, or set opensearch.enabled" .url | trimSuffix "/" | quote }}
- name: OPENSEARCH_USERNAME
  value: {{ .username | quote }}
- name: OPENSEARCH_INSECURE
  value: {{ .insecureSkipVerify | quote }}
{{ include "ragflow.secretEnv" (list "OPENSEARCH_PASSWORD" (required "externalOpensearch.passwordSecret.name is empty: it is the Secret with the password" .passwordSecret.name) .passwordSecret.key) }}
{{- end }}
{{- end }}
{{- end }}
