{{- /* Labels, called with (list <context> <component>). */ -}}
{{- define "lmcache.selectorLabels" -}}
app.kubernetes.io/name: {{ (index . 0).Chart.Name }}
app.kubernetes.io/instance: {{ (index . 0).Release.Name }}
app.kubernetes.io/component: {{ index . 1 }}
{{- end }}

{{- define "lmcache.labels" -}}
{{- $ctx := index . 0 -}}
helm.sh/chart: {{ printf "%s-%s" $ctx.Chart.Name $ctx.Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "lmcache.selectorLabels" . }}
app.kubernetes.io/version: {{ $ctx.Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ $ctx.Release.Service }}
{{- end }}

{{- /* What a Secret of the release has under a key, or a new random value: called with (list <context> <secret> <key>). */ -}}
{{- define "lmcache.kept" -}}
{{- $existing := lookup "v1" "Secret" (index . 0).Release.Namespace (index . 1) | default dict -}}
{{- $have := dig "data" (index . 2) "" $existing -}}
{{- if $have -}}
{{- $have | b64dec -}}
{{- else -}}
{{- randBytes 32 -}}
{{- end -}}
{{- end }}

{{- define "lmcache.image" -}}
{{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
{{- end }}

{{- /* What both pods have. */ -}}
{{- define "lmcache.pod" -}}
automountServiceAccountToken: false
enableServiceLinks: false
# The image's user vllm, in group 0 as the image has it.
securityContext:
  runAsNonRoot: true
  runAsUser: 2000
  runAsGroup: 0
  fsGroup: 2000
  # The cache has millions of files: change their group only when the volume's top has another.
  fsGroupChangePolicy: OnRootMismatch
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

{{- define "lmcache.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- define "lmcache.env" -}}
- name: HOME
  value: /tmp
- name: PYTHONPATH
  value: /petasus
- name: PYTHONDONTWRITEBYTECODE
  value: "1"
# LMCache tells its makers about each start otherwise.
- name: LMCACHE_TRACK_USAGE
  value: "false"
- name: LMCACHE_DISABLE_BANNER
  value: "1"
# From INFO on, it logs the salts of the workspaces and what is stored for them.
- name: LMCACHE_LOG_LEVEL
  value: WARNING
- name: NO_COLOR
  value: "1"
{{- end }}

{{- /* The rule that lets a pod ask for names: at any address, as a cluster may have a cache for names on each node. */ -}}
{{- define "lmcache.dns" -}}
ports:
- port: 53
  protocol: UDP
- port: 53
  protocol: TCP
{{- end }}
