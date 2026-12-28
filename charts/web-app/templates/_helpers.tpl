{{- define "web-app.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "web-app.selectorLabels" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "web-app.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
How to reach the database and the cache. $(NAME) in a value is the variable of that name before it
in the list: the kubelet fills it in, so the password is in the container's environment alone and
not in the Deployment.
*/ -}}
{{- define "web-app.env" -}}
- name: PORT
  value: {{ .Values.port | quote }}
{{- with .Values.database }}
{{- if .host }}
- name: DB_HOST
  value: {{ .host | quote }}
- name: DB_PORT
  value: {{ .port | quote }}
- name: DB_NAME
  value: {{ .name | quote }}
- name: DB_USER
  value: {{ .username | quote }}
{{- if .passwordSecret.name }}
- name: DB_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ .passwordSecret.name }}
      key: {{ .passwordSecret.key }}
{{- end }}
- name: DATABASE_URL
  value: postgresql://$(DB_USER){{ if .passwordSecret.name }}:$(DB_PASSWORD){{ end }}@$(DB_HOST):$(DB_PORT)/$(DB_NAME)
{{- end }}
{{- end }}
{{- with .Values.cache }}
{{- if .host }}
- name: CACHE_HOST
  value: {{ .host | quote }}
- name: CACHE_PORT
  value: {{ .port | quote }}
{{- if .passwordSecret.name }}
- name: CACHE_PASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ .passwordSecret.name }}
      key: {{ .passwordSecret.key }}
{{- end }}
- name: REDIS_URL
  value: redis://{{ if .passwordSecret.name }}:$(CACHE_PASSWORD)@{{ end }}$(CACHE_HOST):$(CACHE_PORT)
{{- end }}
{{- end }}
{{- with .Values.env }}
{{ toYaml . }}
{{- end }}
{{- end }}

{{- /* A probe's check: a request to the path, or a connection to the port without one. */ -}}
{{- define "web-app.probe" -}}
{{- if . -}}
httpGet:
  path: {{ . | quote }}
  port: http
{{- else -}}
tcpSocket:
  port: http
{{- end }}
{{- end }}
