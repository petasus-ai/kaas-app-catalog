{{- define "yugabyte.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "yugabyte.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
The password: the Secret's when there is one, so an upgrade keeps it, else a new one.
*/ -}}
{{- define "yugabyte.password" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace .Release.Name -}}
{{- if and $existing $existing.data (index $existing.data "password") -}}
{{- index $existing.data "password" | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /* The addresses of the masters: each server has to know all of them. */ -}}
{{- define "yugabyte.masters" -}}
{{- $masters := list }}
{{- range until (int .Values.replicationFactor) }}
{{- $masters = append $masters (printf "%s-master-%d.%s-masters.%s.svc:7100" $.Release.Name . $.Release.Name $.Release.Namespace) }}
{{- end }}
{{- join "," $masters }}
{{- end }}

{{- /* What a pod of either kind has. */ -}}
{{- define "yugabyte.pod" -}}
automountServiceAccountToken: false
enableServiceLinks: false
# The image's yugabyte user.
securityContext:
  runAsNonRoot: true
  runAsUser: 10001
  runAsGroup: 10001
  fsGroup: 10001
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
terminationGracePeriodSeconds: 120
{{- end }}
