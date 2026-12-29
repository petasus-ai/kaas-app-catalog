{{- define "llm-d.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* Of the model's servers: the router's modelServers.matchLabels in values.yaml finds them by these. */ -}}
{{- define "llm-d.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: server
{{- end }}

{{- /*
The API key: the Secret's when there is one, so an upgrade keeps it, else a new one. Helm's
lookup reads with the rights of whoever installs; the console's project roles that may install
an app may read the project's Secrets.
*/ -}}
{{- define "llm-d.apiKey" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace .Release.Name -}}
{{- if and $existing $existing.data (index $existing.data "api-key") -}}
{{- index $existing.data "api-key" | b64dec -}}
{{- else -}}
{{- printf "sk-%s" (randAlphaNum 40) -}}
{{- end -}}
{{- end }}

{{- define "llm-d.servedName" -}}
{{- .Values.model.servedName | default .Values.model.id -}}
{{- end }}

{{- /*
What the pod claims, as a ResourceClaimTemplate's spec. The request has the container's name, as
the ones the console writes do.
*/ -}}
{{- define "llm-d.claimSpec" -}}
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
{{- define "llm-d.claimTemplateName" -}}
{{- printf "%s-gpu-%s" .Release.Name (include "llm-d.claimSpec" . | sha256sum | trunc 8) -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "llm-d.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}
