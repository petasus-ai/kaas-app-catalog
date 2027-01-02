{{- define "kaas-catalog.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
The pods of the hook job and of the look for updates, which the NetworkPolicy
kaas-catalog-import-app-store lets into the App Store's S3 store.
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
The flags of every command: the level, the switches, the prefix of the catalog's images, and what the catalog remembers.
*/ -}}
{{- define "kaas-catalog.commonArgs" -}}
{{- if not (has .Values.level (list "minimal" "standard" "full")) }}
{{- fail (printf "level is minimal, standard or full, not %v" .Values.level) }}
{{- end -}}
- --level={{ .Values.level }}
- --gpu={{ .Values.gpu.enabled }}
- --image-registry={{ .Values.imageRegistry }}
- --updates={{ include "kaas-catalog.updates" . }}
- --record={{ .Release.Namespace }}/kaas-catalog-update
- --settings={{ .Release.Namespace }}/kaas-catalog-update-settings
{{- end }}

{{- /* Whether the cluster looks for updates. */ -}}
{{- define "kaas-catalog.updates" -}}
{{- and .Values.updates.enabled (not .Values.imageRegistry) | ternary "true" "false" -}}
{{- end }}

{{- /* The Lease that the import and the look for updates have while they write into the App Store. */ -}}
{{- define "kaas-catalog.lockArgs" -}}
- --lock={{ .Release.Namespace }}/kaas-catalog
{{- end }}

{{- /*
The App Store's settings and S3 keys, for the two that write into it. The volumes are optional: a pod made before the App
Store's ConfigMap and Secret starts, and the import waits for them to be filled in (a mounted ConfigMap or Secret is updated
in place).
*/ -}}
{{- define "kaas-catalog.appStoreMounts" -}}
- name: app-store-config
  mountPath: /etc/app-store
  readOnly: true
- name: app-store-keys
  mountPath: /etc/app-store-keys
  readOnly: true
- name: tmp
  mountPath: /tmp
{{- end }}

{{- define "kaas-catalog.appStoreVolumes" -}}
- name: app-store-config
  configMap:
    name: {{ .Values.appStore.configMap }}
    items:
    - key: kubesphere.yaml
      path: kubesphere.yaml
    optional: true
- name: app-store-keys
  secret:
    secretName: {{ .Values.appStore.secret }}
    items:
    - key: openpitrix.yaml
      path: openpitrix.yaml
    optional: true
- name: tmp
  emptyDir:
    medium: Memory
    sizeLimit: 16Mi
{{- end }}

{{- define "kaas-catalog.syncArgs" -}}
- sync-templates
{{ include "kaas-catalog.commonArgs" . }}
- --catalog-version={{ .Chart.Version }}
{{- end }}

{{- /*
The pod of the hook job and of the CronJobs' jobs, with the restricted Pod Security profile: the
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
