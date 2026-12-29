{{- /* Called with (list $ <component>): the servers are one, OpenSearch and MongoDB others. */ -}}
{{- define "clearml.labels" -}}
{{- $root := index . 0 -}}
helm.sh/chart: {{ printf "%s-%s" $root.Chart.Name $root.Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "clearml.selectorLabels" . }}
app.kubernetes.io/version: {{ $root.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ $root.Release.Service }}
{{- end }}

{{- define "clearml.selectorLabels" -}}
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
{{- define "clearml.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "clearml.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* What all pods have. */ -}}
{{- define "clearml.pod" -}}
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


{{- define "clearml.image" -}}
image: {{ .registry }}/{{ .repository }}:{{ .tag }}
imagePullPolicy: {{ .pullPolicy }}
{{- end }}

{{- /*
Where ClearML's Python servers find their stores and their settings. The Secret <release>-config holds the
settings; what is in a store's Secret comes from there, as a store from outside may change it.
*/ -}}
{{- define "clearml.env" -}}
{{- $name := .Release.Name -}}
{{- $db := dict "host" (printf "%s-db" $name) "port" 27017 "username" "root" "passwordSecret" (dict "name" (printf "%s-db" $name) "key" "password") "options" "authSource=admin" -}}
{{- if not .Values.mongodb.enabled -}}
{{- $db = .Values.database -}}
{{- if not (and $db.host $db.passwordSecret.name) }}{{ fail "mongodb.enabled is false: set database.host and database.passwordSecret.name" }}{{ end -}}
{{- end -}}
{{- $cacheName := printf "%s%s" $name .Values.valkey.nameSuffix -}}
{{- $cache := dict "host" $cacheName "port" 6379 "passwordSecret" (dict "name" $cacheName "key" "password") -}}
{{- if not .Values.valkey.enabled -}}
{{- $cache = .Values.externalCache -}}
{{- if not $cache.host }}{{ fail "valkey.enabled is false: set externalCache.host" }}{{ end -}}
{{- end -}}
- name: HOME
  value: /tmp
- name: PYTHONPATH
  value: /opt/clearml/apiserver
- name: PYTHONDONTWRITEBYTECODE
  value: "1"
- name: CLEARML_MONGODB_SERVICE_HOST
  value: {{ $db.host | quote }}
- name: CLEARML_MONGODB_SERVICE_PORT
  value: {{ $db.port | quote }}
- name: CLEARML_MONGODB_SERVICE_USERNAME
  value: {{ $db.username | quote }}
- name: CLEARML_MONGODB_SERVICE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $db.passwordSecret.name | quote }}
      key: {{ $db.passwordSecret.key | quote }}
{{- with $db.options }}
- name: CLEARML_MONGODB_SERVICE_QUERY
  value: {{ . | quote }}
{{- end }}
- name: CLEARML_REDIS_SERVICE_HOST
  value: {{ $cache.host | quote }}
- name: CLEARML_REDIS_SERVICE_PORT
  value: {{ $cache.port | quote }}
{{- if $cache.passwordSecret.name }}
- name: CLEARML_REDIS_SERVICE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $cache.passwordSecret.name | quote }}
      key: {{ $cache.passwordSecret.key | quote }}
{{- end }}
- name: CLEARML_ELASTIC_SERVICE_HOST
  value: {{ $name }}-search
- name: CLEARML_ELASTIC_SERVICE_PORT
  value: "9200"
- name: CLEARML_ELASTIC_SERVICE_USERNAME
  value: clearml
- name: CLEARML_ELASTIC_SERVICE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ $name }}
      key: search-password
# The addresses at which programs may have uploaded files: the job that deletes leaves files elsewhere alone. The API
# and the job read it. In a file it would have to be in a folder, and ClearML reads none in there.
- name: CLEARML__services__async_urls_delete__fileserver__url_prefixes
  value: {{ list (printf "%s/files" (.Values.url | default "http://localhost:8080" | trimSuffix "/")) (printf "http://%s.%s.svc/files" $name .Release.Namespace) | toJson | quote }}
{{- with .Values.s3 }}
{{- if .endpoints }}
{{- $region := .region }}
{{- $stores := list }}
{{- range .endpoints }}
{{- $store := urlParse (trimSuffix "/" .) }}
{{- if not (and (has $store.scheme (list "http" "https")) $store.host (not $store.path)) }}
{{- fail (printf "s3.endpoints: %q has to be an address such as http://seaweedfs.my-project.svc:8333" .) }}
{{- end }}
{{- $secure := eq $store.scheme "https" }}
{{- /* An address of a file always has the port, as ClearML takes one without it for Amazon's. */}}
{{- $host := ternary $store.host (printf "%s:%s" $store.host (ternary "443" "80" $secure)) (regexMatch ":[0-9]+$" $store.host) }}
{{- $stores = append $stores (dict "host" $host "key" "$(S3_ACCESS_KEY)" "secret" "$(S3_SECRET_KEY)" "region" $region "secure" $secure "multipart" false) }}
{{- end }}
- name: S3_ACCESS_KEY
  valueFrom:
    secretKeyRef:
      name: {{ required "s3.endpoints is set: set s3.secret, the Secret with the keys" .secret | quote }}
      key: accessKey
- name: S3_SECRET_KEY
  valueFrom:
    secretKeyRef:
      name: {{ .secret | quote }}
      key: secretKey
- name: CLEARML__services__storage_credentials__aws__s3__credentials
  value: {{ $stores | toJson | quote }}
{{- end }}
{{- end }}
{{- with .Values.extraEnv }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{- /*
The image's folder /opt/clearml is closed to all but root, who owns it: so the Python servers run as root,
without any of root's capabilities and with a file system they cannot write. This is what needs the Pod
Security profile baseline; the page's nginx and the other pods pass restricted.
*/ -}}
{{- define "clearml.serverSecurityContext" -}}
runAsUser: 0
runAsGroup: 0
runAsNonRoot: false
{{ include "clearml.containerSecurityContext" . }}
{{- end }}

{{- define "clearml.mounts" -}}
- name: config
  mountPath: /opt/clearml/config
  readOnly: true
- name: tmp
  mountPath: /tmp
  subPath: {{ . }}
- name: tmp
  mountPath: /var/log/clearml
  subPath: log-{{ . }}
# Python files that each server writes at its start, from the list of errors in the image.
- name: tmp
  mountPath: /opt/clearml/apiserver/apierrors/errors
  subPath: errors-{{ . }}
{{- end }}
