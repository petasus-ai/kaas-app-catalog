{{- define "jitsi-meet.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "jitsi-meet.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "jitsi-meet.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "jitsi-meet.image" -}}
image: {{ .registry }}/{{ .repository }}:{{ .tag }}
imagePullPolicy: {{ .pullPolicy }}
{{- end }}

{{- /*
A key of a Secret of ours, called with (list $ <Secret> <key> <new value>): the Secret's when there is
one, so an upgrade keeps it, else the new one. Helm's lookup reads with the rights of whoever
installs; the console's project roles that may install an app may read the project's Secrets.
*/ -}}
{{- define "jitsi-meet.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- /* What each pod has: the restricted Pod Security profile, as the images' user. */ -}}
{{- define "jitsi-meet.pod" -}}
automountServiceAccountToken: false
enableServiceLinks: false
securityContext:
  runAsNonRoot: true
  runAsUser: 1000
  runAsGroup: 1000
  fsGroup: 1000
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

{{- define "jitsi-meet.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* How a host shows that he is one: internal or jwt. */ -}}
{{- define "jitsi-meet.authType" -}}
{{- $type := .Values.auth.type | default "internal" -}}
{{- if not (has $type (list "internal" "jwt")) -}}
{{- fail (printf "auth.type is %q: it has to be internal or jwt" $type) -}}
{{- end -}}
{{- $type -}}
{{- end }}

{{- /* The settings all four share. The names of Prosody's inner domains are the images' own, whatever the
address outside. More of the environment can follow. */ -}}
{{- define "jitsi-meet.env" -}}
# /run is an emptyDir, which all may write to.
- name: S6_YES_I_WANT_A_WORLD_WRITABLE_RUN_BECAUSE_KUBERNETES
  value: "1"
- name: PUBLIC_URL
  value: {{ .Values.url | default "http://localhost:8080" | quote }}
{{- if not (hasPrefix "https://" .Values.url) }}
# The page would ask for its signals at https:// and wss:// otherwise.
- name: BOSH_RELATIVE
  value: "true"
- name: ENABLE_XMPP_WEBSOCKET
  value: "false"
{{- end }}
- name: XMPP_SERVER
  value: {{ printf "%s-prosody.%s.svc" .Release.Name .Release.Namespace }}
- name: ENABLE_AUTH
  value: {{ .Values.auth.enabled | quote }}
- name: ENABLE_GUESTS
  value: {{ .Values.auth.enabled | quote }}
{{- if and .Values.auth.enabled (eq (include "jitsi-meet.authType" .) "jwt") }}
- name: AUTH_TYPE
  value: jwt
{{- end }}
- name: JVB_AUTH_USER
  value: jvb
{{- range $k, $v := .Values.prosody.env }}
- name: {{ $k }}
  value: {{ $v | quote }}
{{- end }}
{{- end }}

{{- /* A password of the parts among themselves, called with (list $ "JVB_AUTH_PASSWORD" "videobridge"). */ -}}
{{- define "jitsi-meet.password" -}}
- name: {{ index . 1 }}
  valueFrom:
    secretKeyRef:
      name: {{ (index . 0).Release.Name }}
      key: {{ index . 2 }}
{{- end }}
