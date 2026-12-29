{{- define "tei.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "tei.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "tei.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "tei.claimName" -}}
{{- .Values.persistence.existingClaim | default (printf "%s-models" .Release.Name) -}}
{{- end }}

{{- /*
The size of the volume, in Gi alone: the wanted one, or the claim's when that is larger, as a claim
cannot shrink. A size in another unit is the claim's own from then on.
*/ -}}
{{- define "tei.volumeSize" -}}
{{- $want := .Values.persistence.size | toString -}}
{{- $existing := lookup "v1" "PersistentVolumeClaim" .Release.Namespace (include "tei.claimName" .) -}}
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

{{- define "tei.claimSpec" -}}
devices:
  requests:
  - name: tei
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
{{- define "tei.claimTemplateName" -}}
{{- printf "%s-gpu-%s" .Release.Name (include "tei.claimSpec" . | sha256sum | trunc 8) -}}
{{- end }}
