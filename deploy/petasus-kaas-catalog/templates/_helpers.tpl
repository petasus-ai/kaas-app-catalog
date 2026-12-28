{{- define "kaas-catalog.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
The hook job's pod, which the NetworkPolicy kaas-catalog-import-app-store lets into the App
Store's S3 store.
*/ -}}
{{- define "kaas-catalog.importPodLabels" -}}
app.kubernetes.io/name: kaas-catalog-import
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "kaas-catalog.image" -}}
{{ .Values.image.repository }}:{{ .Values.image.tag | default .Chart.AppVersion }}
{{- end }}

{{- define "kaas-catalog.pullPolicy" -}}
{{- if .Values.image.pullPolicy -}}
{{ .Values.image.pullPolicy }}
{{- else if eq (.Values.image.tag | default .Chart.AppVersion) "dev" -}}
Always
{{- else -}}
IfNotPresent
{{- end -}}
{{- end }}

{{- /*
The flags of both commands: the level, the switches and the prefix of the catalog's images.
*/ -}}
{{- define "kaas-catalog.commonArgs" -}}
{{- if not (has .Values.level (list "minimal" "standard" "full")) }}
{{- fail (printf "level is minimal, standard or full, not %v" .Values.level) }}
{{- end -}}
- --level={{ .Values.level }}
- --gpu={{ .Values.gpu.enabled }}
- --image-registry={{ .Values.imageRegistry }}
{{- end }}

{{- define "kaas-catalog.syncArgs" -}}
- sync-templates
{{ include "kaas-catalog.commonArgs" . }}
- --catalog-version={{ .Chart.Version }}
{{- end }}

{{- /*
The pod of the hook job and of the CronJob's jobs, with the restricted Pod Security profile: the
image's user (distroless nonroot), a read-only root, and /tmp in memory.
*/ -}}
{{- define "kaas-catalog.podSecurityContext" -}}
runAsNonRoot: true
runAsUser: 65532
runAsGroup: 65532
seccompProfile:
  type: RuntimeDefault
{{- end }}

{{- define "kaas-catalog.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- define "kaas-catalog.podScheduling" -}}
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

{{- /* What sync-templates needs beside reading the App Store: rbac.yaml. */ -}}
{{- define "kaas-catalog.syncRules" }}
- apiGroups: [stacks.petasus.io]
  resources: [stacktemplates]
  verbs: [get, list, create, patch]
- apiGroups: [apiextensions.k8s.io]
  resources: [customresourcedefinitions]
  verbs: [get]
- apiGroups: [gateway.networking.k8s.io]
  resources: [gateways]
  resourceNames: [kubelb]
  verbs: [get]
{{- end }}
