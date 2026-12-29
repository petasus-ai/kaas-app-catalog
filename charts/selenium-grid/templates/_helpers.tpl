{{- define "catalog-selenium-grid.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
A key of a Secret, called with (list $ <Secret> <key> <new value>): the Secret's when there is one, so an
upgrade keeps it, else the new one.
*/ -}}
{{- define "catalog-selenium-grid.keep" -}}
{{- $root := index . 0 -}}
{{- $existing := lookup "v1" "Secret" $root.Release.Namespace (index . 1) -}}
{{- if and $existing $existing.data (index $existing.data (index . 2)) -}}
{{- index $existing.data (index . 2) | b64dec -}}
{{- else -}}
{{- index . 3 -}}
{{- end -}}
{{- end }}

{{- define "catalog-selenium-grid.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /* What the pods of the hub and of the browsers have in common. */ -}}
{{- define "catalog-selenium-grid.pod" -}}
automountServiceAccountToken: false
# Off, or the Service's variables would be taken for the images' settings.
enableServiceLinks: false
# The images' user seluser.
securityContext:
  runAsNonRoot: true
  runAsUser: 1200
  runAsGroup: 1201
  fsGroup: 1201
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

{{- define "catalog-selenium-grid.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* The variables all the images take. Without a server for traces there is nowhere to send them. */ -}}
{{- define "catalog-selenium-grid.env" -}}
- name: SE_ENABLE_TRACING
  value: "false"
- name: SE_REGISTRATION_SECRET
  valueFrom:
    secretKeyRef:
      name: {{ .Release.Name }}-internal
      key: registrationSecret
{{- end }}
