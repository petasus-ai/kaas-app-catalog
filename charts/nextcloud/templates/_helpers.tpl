{{- define "nextcloud.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "nextcloud.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "nextcloud.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of the Secret <release>-admin, called with (list $ <key> <new value>): the Secret's when there
is one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "nextcloud.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (printf "%s-admin" $root.Release.Name) -}}
{{- if and $existing $existing.data (index $existing.data (index . 1)) -}}
{{- index $existing.data (index . 1) | b64dec -}}
{{- else -}}
{{- index . 2 -}}
{{- end -}}
{{- end }}

{{- /* The address inside the cluster, without the port, which is 80. */ -}}
{{- define "nextcloud.host" -}}
{{- printf "%s.%s.svc" .Release.Name .Release.Namespace -}}
{{- end }}

{{- /* The database, its own or another: host, port, name, username, secret and key, as YAML. */ -}}
{{- define "nextcloud.database" -}}
{{- $db := .Values.database -}}
{{- if .Values.postgresql.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
host: {{ printf "%s.%s.svc" $name .Release.Namespace }}
port: 5432
name: {{ .Values.postgresql.auth.database | quote }}
username: {{ .Values.postgresql.auth.username | quote }}
secret: {{ $name }}
key: password
{{- else -}}
host: {{ required "database.host is empty: give a PostgreSQL's address, or set postgresql.enabled" $db.host | quote }}
port: {{ $db.port }}
name: {{ $db.name | quote }}
username: {{ $db.username | quote }}
secret: {{ required "database.passwordSecret.name is empty: it is the Secret with the database's password" $db.passwordSecret.name | quote }}
key: {{ $db.passwordSecret.key | quote }}
{{- end -}}
{{- end }}

{{- /* The cache, its own or another: host, port, secret and key, as YAML; {} without one. */ -}}
{{- define "nextcloud.cache" -}}
{{- $cache := .Values.cache -}}
{{- if .Values.valkey.enabled -}}
{{- $name := printf "%s%s" .Release.Name .Values.valkey.nameSuffix -}}
host: {{ printf "%s.%s.svc" $name .Release.Namespace }}
port: 6379
secret: {{ $name }}
key: password
{{- else if $cache.host -}}
host: {{ $cache.host | quote }}
port: {{ $cache.port }}
secret: {{ $cache.passwordSecret.name | quote }}
key: {{ $cache.passwordSecret.key | quote }}
{{- else -}}
{}
{{- end -}}
{{- end }}

{{- /* What each container of PHP has. */ -}}
{{- define "nextcloud.phpContainer" -}}
{{- $db := include "nextcloud.database" . | fromYaml -}}
{{- $cache := include "nextcloud.cache" . | fromYaml -}}
{{- $s3 := .Values.objectStorage -}}
image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
imagePullPolicy: {{ .Values.image.pullPolicy }}
env:
# Where fontconfig, for previews, may write.
- name: XDG_CACHE_HOME
  value: /tmp
- name: PHP_MEMORY_LIMIT
  value: {{ .Values.phpMemoryLimit | quote }}
- name: PHP_UPLOAD_LIMIT
  value: {{ .Values.maxUploadSize | quote }}
- name: DATABASE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.secret | quote }}
      key: {{ $db.key | quote }}
{{- if $cache.host }}
- name: CACHE_HOST
  value: {{ printf "%s:%v" $cache.host $cache.port | quote }}
{{- if $cache.secret }}
- name: CACHE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $cache.secret | quote }}
      key: {{ $cache.key | quote }}
{{- end }}
{{- end }}
{{- if $s3.bucket }}
- name: S3_ACCESS_KEY
  valueFrom:
    secretKeyRef:
      name: {{ required "objectStorage.accessKeySecret is empty: it is the Secret with the bucket's keys" $s3.accessKeySecret | quote }}
      key: accessKey
- name: S3_SECRET_KEY
  valueFrom:
    secretKeyRef:
      name: {{ $s3.accessKeySecret | quote }}
      key: secretKey
{{- end }}
- name: CLUSTER_URL
  value: {{ printf "http://%s" (include "nextcloud.host" .) | quote }}
- name: OFFICE_URL
  value: {{ trimSuffix "/" .Values.office.url | quote }}
- name: OFFICE_APP_VERSION
  value: {{ .Values.office.app.version | quote }}
- name: OFFICE_APP_URL
  value: {{ .Values.office.app.url | quote }}
- name: OFFICE_APP_SHA256
  value: {{ .Values.office.app.sha256 | quote }}
{{- end }}

{{- define "nextcloud.phpMounts" -}}
volumeMounts:
- name: files
  mountPath: /var/www/html
- name: setup
  mountPath: /usr/local/etc/php/conf.d/zz-catalog.ini
  subPath: php.ini
  readOnly: true
- name: setup
  mountPath: /usr/local/etc/php-fpm.d/zzz-catalog.conf
  subPath: php-fpm.conf
  readOnly: true
- name: setup
  mountPath: /setup
  readOnly: true
- name: tmp
  mountPath: /tmp
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "nextcloud.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* Nextcloud's settings, without the passwords, which files/config.php adds. */ -}}
{{- define "nextcloud.settings" -}}
{{- $db := include "nextcloud.database" . | fromYaml -}}
{{- $cache := include "nextcloud.cache" . | fromYaml -}}
{{- $url := trimSuffix "/" .Values.url -}}
{{- $at := urlParse $url -}}
{{- if and $url (not (and (has $at.scheme (list "http" "https")) $at.host (not $at.path))) -}}
{{- fail (printf "url: %q is not an address such as https://files.example.com" $url) -}}
{{- end -}}
{{- $name := .Release.Name -}}
{{- $names := list $name (printf "%s.%s" $name .Release.Namespace) (include "nextcloud.host" .) (printf "%s.cluster.local" (include "nextcloud.host" .)) -}}
{{- $set := dict
  "dbtype" "pgsql"
  "dbhost" (printf "%s:%v" $db.host $db.port)
  "dbname" $db.name
  "dbuser" $db.username
  "setup_create_db_user" false
  "trusted_domains" (concat (ternary (list $at.host) list (ne $url "")) $names .Values.trustedDomains)
  "trusted_proxies" .Values.trustedProxies
  "memcache.local" "\\OC\\Memcache\\APCu"
  "memcache.distributed" (ternary "\\OC\\Memcache\\Redis" nil (not (empty $cache.host)))
  "memcache.locking" (ternary "\\OC\\Memcache\\Redis" nil (not (empty $cache.host)))
  "log_type" "errorlog"
  "upgrade.disable-web" true
  "updatechecker" false
  "maintenance_window_start" 1
-}}
{{- if $url -}}
{{- $_ := set $set "overwriteprotocol" $at.scheme -}}
{{- $_ := set $set "overwrite.cli.url" $url -}}
{{- end -}}
{{- if $cache.host -}}
{{- $_ := set $set "redis" (dict "host" $cache.host "port" ($cache.port | int)) -}}
{{- end -}}
{{- with .Values.objectStorage -}}
{{- if .bucket -}}
{{- $s3 := urlParse (required "objectStorage.endpoint is empty: it is the S3 server's address" .endpoint) -}}
{{- $host := splitList ":" $s3.host -}}
{{- $port := ternary 443 80 (eq $s3.scheme "https") -}}
{{- if gt (len $host) 1 -}}
{{- $port = index $host 1 | int -}}
{{- end -}}
{{- $_ := set $set "objectstore" (dict "class" "\\OC\\Files\\ObjectStore\\S3" "arguments" (dict
  "bucket" .bucket "hostname" (index $host 0) "port" $port "region" .region
  "use_ssl" (eq $s3.scheme "https") "use_path_style" true "autocreate" false "verify_bucket_exists" false)) -}}
{{- end -}}
{{- end -}}
{{- if .Values.offline -}}
{{- $_ := set $set "has_internet_connection" false -}}
{{- $_ := set $set "appstoreenabled" false -}}
{{- end -}}
{{- mustMergeOverwrite $set .Values.config | toPrettyJson -}}
{{- end }}

{{- /* The files of the ConfigMap. */ -}}
{{- define "nextcloud.setup" -}}
{{- range $file := list "config.php" "wait.php" "install.sh" "office.sh" "cron.sh" }}
{{ $file }}: |
  {{- $.Files.Get (printf "files/%s" $file) | nindent 2 }}
{{- end }}
nginx.conf: |
  {{- .Files.Get "files/nginx.conf" | replace "MAX_UPLOAD_SIZE" .Values.maxUploadSize | nindent 2 }}
settings.json: |
  {{- include "nextcloud.settings" . | nindent 2 }}
php.ini: |
  max_execution_time = 3600
  output_buffering = 0
  {{- if (include "nextcloud.cache" . | fromYaml).host }}
  session.save_handler = redis
  session.save_path = "tcp://${CACHE_HOST}?auth=${CACHE_PASSWORD}"
  redis.session.locking_enabled = 1
  redis.session.lock_retries = -1
  redis.session.lock_wait_time = 10000
  {{- end }}
php-fpm.conf: |
  [www]
  ; nginx is in the same pod.
  listen = 127.0.0.1:9000
  pm = dynamic
  pm.max_children = {{ .Values.phpWorkers }}
  pm.start_servers = 2
  pm.min_spare_servers = 1
  pm.max_spare_servers = {{ min 4 .Values.phpWorkers }}
  pm.max_requests = 500
  ; nginx logs the requests.
  access.log = /dev/null
{{- end }}
