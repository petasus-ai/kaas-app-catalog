{{- /*
What asks for the model's key: HAProxy, in the frontend's pod. Dynamo's frontend has no keys, so it listens at
127.0.0.1, where only this gets to it. An answer passes through as it comes, however long it takes.
*/ -}}
{{- define "dynamo-model.haproxy" -}}
global
  # Warnings and calls that broke: never a header, a question or an answer.
  log stdout format raw local0
  maxconn 4000
  nbthread 2
  hard-stop-after {{ int .Values.drainSeconds }}s
  stats socket /run/key-proxy/admin.sock mode 600 level admin

defaults
  mode http
  log global
  log-format "%ci %HM %HPO %ST %Ta %ts"
  option dontlognull
  option dontlog-normal
  # Each piece of an answer goes on at once, and a caller that leaves takes its question along.
  option http-no-delay
  option abortonclose
  timeout connect 5s
  timeout check 10s
  timeout http-request 30s
  timeout http-keep-alive 5m
  # Without a word from either side. A long question may take minutes until the first one.
  timeout client 1h
  timeout server 1h
  timeout tunnel 24h
  http-error status 503 content-type application/json string "{\"error\":{\"message\":\"The model is not loaded yet, or its workers are gone\",\"type\":\"service_unavailable\",\"code\":503}}"

frontend api
  bind :8000
  # The hashes of the keys, which are compared in a time that tells nothing about them.
  http-request set-var(txn.given) http_auth_bearer,sha2(256),hex
  http-request set-var(txn.key) str(key),map(/run/key-proxy/keys.map)
  http-request set-var(txn.previous) str(previous),map(/run/key-proxy/keys.map)
  acl known var(txn.given),secure_memcmp(txn.key)
  acl known var(txn.given),secure_memcmp(txn.previous)
  http-request return status 401 content-type application/json hdr WWW-Authenticate Bearer string "{\"error\":{\"message\":\"The API key is missing or wrong\",\"type\":\"invalid_request_error\",\"code\":401}}" unless known
  # The key is for the model, and not for the frontend's own settings, such as /busy_threshold.
  http-request return status 404 content-type application/json string "{\"error\":{\"message\":\"There is no such path\",\"type\":\"invalid_request_error\",\"code\":404}}" if !{ path_beg /v1/ } || { path_sub .. }
  http-request del-header Authorization
  default_backend model

# For the kubelet and the cluster's Prometheus, by a port of its own.
frontend status
  bind :8081
  monitor-uri /proxy
  http-request return status 404 unless METH_GET { path /health /live /metrics }
  default_backend frontend

# Without a worker, Dynamo answers that it does not know the model, after which a gateway does not try again.
backend model
  option httpchk GET /v1/models
  http-check expect rstring "id"
  server dynamo 127.0.0.1:8001 check inter 3s fastinter 1s fall 3 rise 1

backend frontend
  server dynamo 127.0.0.1:8001
{{- end }}

{{- /* The Secret with the API key: the release's own, or the one apps share. */ -}}
{{- define "dynamo-model.keySecret" -}}
{{- (.Values.apiKeySecret | default dict).name | default .Release.Name -}}
{{- end }}

{{- /*
Whether the release makes that Secret: its own always, a shared one when there is none, or it is
the release that made it. Of another's it needs only the key in it.
*/ -}}
{{- define "dynamo-model.makesKeySecret" -}}
{{- $name := include "dynamo-model.keySecret" . -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace $name -}}
{{- if or (eq $name .Release.Name) (not $existing) -}}
true
{{- else if eq (dig "metadata" "annotations" "meta.helm.sh/release-name" "" $existing) .Release.Name -}}
true
{{- else if not (dig "data" "api-key" "" $existing) -}}
{{- fail (printf "the Secret %s of apiKeySecret has no key api-key" $name) -}}
{{- end -}}
{{- end }}

{{- /*
The API key: the Secret's when there is one, so an upgrade keeps it, else a new one. Helm's
lookup reads with the rights of whoever installs; the console's project roles that may install
an app may read the project's Secrets.
*/ -}}
{{- define "dynamo-model.apiKey" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace (include "dynamo-model.keySecret" .) -}}
{{- if and $existing $existing.data (index $existing.data "api-key") -}}
{{- index $existing.data "api-key" | b64dec -}}
{{- else -}}
{{- printf "sk-%s" (randAlphaNum 40) -}}
{{- end -}}
{{- end }}

{{- /* The frontend's pods: its own labels of Dynamo, and the app's, by which the platform knows its Service. */ -}}
{{- define "dynamo-model.frontendLabels" -}}
nvidia.com/dynamo-graph-deployment-name: {{ .Release.Name }}
nvidia.com/dynamo-component-type: frontend
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /* A NetworkPolicy's peer, called with (list <project> <app>): the app's pods there, or all without one. */ -}}
{{- define "dynamo-model.peer" -}}
namespaceSelector:
  matchLabels:
    kubernetes.io/metadata.name: {{ index . 0 }}
{{- with index . 1 }}
podSelector:
  matchLabels:
    app.kubernetes.io/name: {{ . }}
{{- end }}
{{- end }}

{{- /* The container beside Dynamo's frontend. */ -}}
{{- define "dynamo-model.keyProxy" -}}
{{- $p := .Values.keyProxy -}}
name: key-proxy
image: {{ $p.image.registry }}/{{ $p.image.repository }}:{{ $p.image.tag }}
imagePullPolicy: {{ $p.image.pullPolicy }}
command: [sh, /etc/key-proxy/key-proxy.sh]
ports:
# By this name Dynamo's own Service <release>-frontend finds it too.
- name: http
  containerPort: 8000
- name: metrics
  containerPort: 8081
readinessProbe:
  httpGet: {path: /proxy, port: metrics}
  periodSeconds: 5
livenessProbe:
  httpGet: {path: /proxy, port: metrics}
  periodSeconds: 20
  timeoutSeconds: 5
  failureThreshold: 6
# New calls go to other pods before this one takes none, and Dynamo stays until this one has none.
lifecycle:
  preStop:
    sleep:
      seconds: 5
securityContext:
  # The image's user haproxy.
  runAsUser: 99
  runAsGroup: 99
  readOnlyRootFilesystem: true
  {{- include "dynamo-model.containerSecurityContext" . | nindent 2 }}
resources:
  {{- toYaml $p.resources | nindent 2 }}
volumeMounts:
- name: key-proxy
  mountPath: /etc/key-proxy
  readOnly: true
- name: keys
  mountPath: /keys
  readOnly: true
- name: key-proxy-run
  mountPath: /run/key-proxy
{{- end }}
