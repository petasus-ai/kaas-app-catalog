{{- define "label-studio.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "label-studio.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "label-studio.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
A key of a Secret of the release, called with (list $ <Secret> <key> <new value>): the Secret's when
there is one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of
whoever installs; the console's project roles that may install an app may read the project's
Secrets.
*/ -}}
{{- define "label-studio.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The database: the one that comes with it, or the one given. */ -}}
{{- define "label-studio.database" -}}
{{- if .Values.postgresql.enabled -}}
{{- $db := printf "%s%s" .Release.Name .Values.postgresql.nameSuffix -}}
{{- dict "host" (printf "%s.%s.svc" $db .Release.Namespace) "port" 5432 "name" .Values.postgresql.auth.database "username" .Values.postgresql.auth.username "secret" $db "key" "password" | toYaml -}}
{{- else -}}
{{- $secret := required "database.passwordSecret.name is needed with postgresql.enabled: false" .Values.database.passwordSecret.name -}}
{{- dict "host" (required "database.host is needed with postgresql.enabled: false" .Values.database.host) "port" .Values.database.port "name" .Values.database.name "username" .Values.database.username "secret" $secret "key" .Values.database.passwordSecret.key | toYaml -}}
{{- end -}}
{{- end }}

{{- /* What every container has: the image, the profile and room for what it writes. */ -}}
{{- define "label-studio.container" -}}
image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
imagePullPolicy: {{ .Values.image.pullPolicy }}
securityContext:
  allowPrivilegeEscalation: false
  capabilities:
    drop: [ALL]
{{- end }}

{{- /*
The signed addresses of files in S3 under <url>/signed/, called with the host of s3Endpoint, with its port, and the
path of url. Label Studio answers a request for a file with a redirect to the address it signed, at s3Endpoint:
nginx sends the browser to itself instead, and asks S3 with the host that was signed. An address without a signature
gets nowhere, and neither do the browser's cookies.
*/ -}}
{{- define "label-studio.signed" -}}
script: |
  #!/bin/sh
  set -e
  conf=$OPT_DIR/nginx/nginx.conf
  # nginx's resolver takes whole names alone: x.y.svc gets the cluster's domain.
  host={{ .host | quote }}
  port=:${host##*:}
  [ "$port" != ":$host" ] || port=
  name=${host%:*}
  case $name in
    *.svc) name=$name$(awk '$1 == "search" { for (i = 2; i <= NF; i++) if (sub(/^svc\./, ".", $i)) { print $i; exit } }' /etc/resolv.conf) ;;
  esac
  sed "s|@S3@|$name$port|" /etc/label-studio-signed/location > "$OPT_DIR/nginx/signed.conf"
  cp /etc/label-studio-signed/map "$OPT_DIR/nginx/signed-map.conf"
  sed -i \
    -e 's|include resolv.conf;|include resolv.conf; include signed-map.conf;|' \
    -e 's|^\( *\)\(location .*/nginx_health \)|\1include signed.conf;\n\1\2|' \
    -e 's|proxy_redirect off;|proxy_redirect http://{{ .host }}/ {{ .prefix }}/signed/;|' "$conf"
  [ "$(grep -c 'signed-map.conf;\|include signed.conf;\|proxy_redirect http' "$conf")" = 3 ] || { echo "nginx.conf is not as expected" >&2; exit 1; }
map: |
  # The path as it was signed, before nginx takes its escapes off.
  map $request_uri $signed_uri {
    "~^{{ .prefix }}/signed/(?<rest>.*)$" $rest;
  }
location: |
  location {{ .prefix }}/signed/ {
    limit_except GET { deny all; }
    if ($args !~ "X-Amz-Signature=") { return 403; }
    access_log off;
    proxy_set_header Host {{ trimSuffix ":80" .host }};
    proxy_set_header Authorization "";
    proxy_set_header Cookie "";
    proxy_set_header X-Forwarded-Host "";
    proxy_set_header X-Forwarded-Port "";
    proxy_set_header X-Forwarded-Proto "";
    proxy_max_temp_file_size 0;
    # A page or a drawing with a script in it, opened by itself, must not act as the person who is signed in.
    add_header Content-Security-Policy $uploaded_file_csp always;
    add_header X-Content-Type-Options nosniff always;
    proxy_pass http://@S3@/$signed_uri;
  }
{{- end }}
