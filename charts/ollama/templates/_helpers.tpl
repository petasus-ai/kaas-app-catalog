{{- define "ollama.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "ollama.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "ollama.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "ollama.claimName" -}}
{{- .Values.persistence.existingClaim | default (printf "%s-models" .Release.Name) -}}
{{- end }}

{{- /*
The size of the volume, in Gi alone: the wanted one, or the claim's when that is larger, as a claim
cannot shrink. A size in another unit is the claim's own from then on.
*/ -}}
{{- define "ollama.volumeSize" -}}
{{- $want := .Values.persistence.size | toString -}}
{{- $existing := lookup "v1" "PersistentVolumeClaim" .Release.Namespace (include "ollama.claimName" .) -}}
{{- if $existing -}}
{{- $have := $existing.spec.resources.requests.storage -}}
{{- if and (hasSuffix "Gi" $want) (hasSuffix "Gi" $have) (gt (trimSuffix "Gi" $want | int) (trimSuffix "Gi" $have | int)) -}}
{{- $want -}}
{{- else -}}
{{- $have -}}
{{- end -}}
{{- else -}}
{{- $want -}}
{{- end -}}
{{- end }}

{{- define "ollama.claimSpec" -}}
devices:
  requests:
  - name: ollama
    exactly:
      deviceClassName: {{ .Values.gpu.deviceClass | quote }}
      allocationMode: ExactCount
      count: {{ int .Values.gpu.count }}
      {{- with .Values.gpu.selectors }}
      selectors:
      {{- range . }}
      - cel:
          expression: {{ . | quote }}
      {{- end }}
      {{- end }}
{{- end }}

{{- /*
A ResourceClaimTemplate cannot change, so its name has the hash of what it asks for: an upgrade
that asks for something else makes a new one, and the pod is made again on it.
*/ -}}
{{- define "ollama.claimTemplateName" -}}
{{- printf "%s-gpu-%s" .Release.Name (include "ollama.claimSpec" . | sha256sum | trunc 8) -}}
{{- end }}

{{- /* What the server and the init container that downloads share. */ -}}
{{- define "ollama.container" -}}
image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
imagePullPolicy: {{ .Values.image.pullPolicy }}
securityContext:
  allowPrivilegeEscalation: false
  capabilities:
    drop: [ALL]
volumeMounts:
# Its home: the models, and the key it makes for itself to push with.
- name: models
  mountPath: /ollama
- name: tmp
  mountPath: /tmp
{{- end }}

{{- define "ollama.env" -}}
- name: HOME
  value: /ollama
- name: OLLAMA_MODELS
  value: /ollama/models
# Models that run at ollama.com, and web search there, are off.
- name: OLLAMA_NO_CLOUD
  value: "1"
{{- with .Values.extraEnv }}
{{ toYaml . }}
{{- end }}
{{- end }}
