{{- define "vllm.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "vllm.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "vllm.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
The API key: the Secret's when there is one, so an upgrade keeps it, else a new one. Helm's
lookup reads with the rights of whoever installs; the console's project roles that may install
an app may read the project's Secrets.
*/ -}}
{{- define "vllm.apiKey" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace .Release.Name -}}
{{- if and $existing $existing.data (index $existing.data "api-key") -}}
{{- index $existing.data "api-key" | b64dec -}}
{{- else -}}
{{- printf "sk-%s" (randAlphaNum 40) -}}
{{- end -}}
{{- end }}

{{- define "vllm.servedName" -}}
{{- .Values.model.servedName | default .Values.model.id -}}
{{- end }}

{{- /* The claim of the model's volume; none when the model comes from an image. */ -}}
{{- define "vllm.claimName" -}}
{{- .Values.persistence.existingClaim | default (printf "%s-models" .Release.Name) -}}
{{- end }}

{{- /*
The size of the model's volume, in Gi alone: the wanted one, or the claim's when that is
larger, as a claim cannot shrink. A size in another unit is the claim's own from then on.
*/ -}}
{{- define "vllm.volumeSize" -}}
{{- $want := .Values.persistence.size | toString -}}
{{- $existing := lookup "v1" "PersistentVolumeClaim" .Release.Namespace (include "vllm.claimName" .) -}}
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

{{- /*
What the pod claims, as a ResourceClaimTemplate's spec. The request has the container's name, as
the ones the console writes do.
*/ -}}
{{- define "vllm.claimSpec" -}}
devices:
  requests:
  - name: vllm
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
{{- define "vllm.claimTemplateName" -}}
{{- printf "%s-gpu-%s" .Release.Name (include "vllm.claimSpec" . | sha256sum | trunc 8) -}}
{{- end }}

{{- /* The settings of vLLM, for vllm serve and for the check before it. */ -}}
{{- define "vllm.engineEnv" -}}
# The model is in the pod: nothing is looked up on Hugging Face, and no usage statistics go
# to vLLM's makers.
- name: HF_HUB_OFFLINE
  value: "1"
- name: TRANSFORMERS_OFFLINE
  value: "1"
- name: VLLM_NO_USAGE_STATS
  value: "1"
- name: HOME
  value: /home/vllm
# The CPU image has no name for the user 2000, which Python looks for.
- name: USER
  value: vllm
{{- with .Values.extraEnv }}
{{- toYaml . | nindent 0 }}
{{- end }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "vllm.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}
