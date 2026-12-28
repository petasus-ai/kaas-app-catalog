{{- define "wordpress.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "wordpress.selectorLabels" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "wordpress.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of the Secret <release>-admin, called with (list $ <key> <new value>): the Secret's when there
is one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "wordpress.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (printf "%s-admin" $root.Release.Name) -}}
{{- if and $existing $existing.data (index $existing.data (index . 1)) -}}
{{- index $existing.data (index . 1) | b64dec -}}
{{- else -}}
{{- index . 2 -}}
{{- end -}}
{{- end }}

{{- /*
The type of the Service. petasus-resource-manager makes the Gateway kubelb/kubelb on a cluster it
binds to a Service Hub, and takes it away with the binding; the hub is what gives a LoadBalancer
its address. Without one, such a Service would wait for an address for good, and the install with
it. A lookup of a kind the cluster does not serve is an error, so the kind is asked for first.
*/ -}}
{{- define "wordpress.serviceType" -}}
{{- $type := .Values.service.type -}}
{{- if eq $type "Auto" -}}
{{- $type = "NodePort" -}}
{{- if .Capabilities.APIVersions.Has "gateway.networking.k8s.io/v1/Gateway" -}}
{{- if lookup "gateway.networking.k8s.io/v1" "Gateway" "kubelb" "kubelb" -}}
{{- $type = "LoadBalancer" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $type -}}
{{- end }}

{{- /* What each container of PHP has: WordPress reads its settings from the environment. */ -}}
{{- define "wordpress.phpContainer" -}}
image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
imagePullPolicy: {{ .Values.image.pullPolicy }}
env:
- name: WORDPRESS_DB_HOST
  value: {{ printf "%s:%v" (required "database.host is empty: install the app mariadb first, and give its host" .Values.database.host) .Values.database.port | quote }}
- name: WORDPRESS_DB_NAME
  value: {{ .Values.database.name | quote }}
- name: WORDPRESS_DB_USER
  value: {{ .Values.database.username | quote }}
- name: WORDPRESS_DB_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ required "database.passwordSecret.name is empty: it is the Secret with the database's password" .Values.database.passwordSecret.name | quote }}
      key: {{ .Values.database.passwordSecret.key | quote }}
- name: WORDPRESS_CONFIG_EXTRA
  valueFrom:
    configMapKeyRef:
      name: {{ .Release.Name }}
      key: config.php
- name: SITE_URL
  value: {{ trimSuffix "/" .Values.url | quote }}
- name: SITE_HOST
  value: {{ printf "%s.%s.svc" .Release.Name .Release.Namespace | quote }}
- name: SITE_OFFLINE
  value: {{ .Values.offline | quote }}
- name: PHP_MEMORY_LIMIT
  value: {{ .Values.phpMemoryLimit | quote }}
{{- end }}

{{- define "wordpress.phpMounts" -}}
volumeMounts:
- name: site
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
{{- define "wordpress.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* The files of the ConfigMap. */ -}}
{{- define "wordpress.setup" -}}
install.php: |
  {{- .Files.Get "files/install.php" | nindent 2 }}
config.php: |
  {{- .Files.Get "files/config.php" | nindent 2 }}
nginx.conf: |
  {{- .Files.Get "files/nginx.conf" | replace "MAX_UPLOAD_SIZE" .Values.maxUploadSize | nindent 2 }}
php.ini: |
  upload_max_filesize = {{ .Values.maxUploadSize }}
  post_max_size = {{ .Values.maxUploadSize }}
  memory_limit = {{ .Values.phpMemoryLimit }}
  max_execution_time = 300
php-fpm.conf: |
  [www]
  ; nginx is in the same pod.
  listen = 127.0.0.1:9000
  pm = dynamic
  pm.max_children = {{ .Values.phpWorkers }}
  pm.start_servers = 1
  pm.min_spare_servers = 1
  pm.max_spare_servers = {{ min 3 .Values.phpWorkers }}
  pm.max_requests = 500
  ; A page that hangs gives its worker back.
  request_terminate_timeout = 300
  ; nginx logs the requests.
  access.log = /dev/null
{{- end }}
