{{- define "chromadb.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "chromadb.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "chromadb.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "chromadb.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* The kubelet cannot reach an address inside the pod, so the probe asks from there. */ -}}
{{- define "chromadb.probe" -}}
exec:
  command:
  - bash
  - -c
  - >-
    exec 3<>/dev/tcp/127.0.0.1/8001 &&
    printf 'GET /api/v2/heartbeat HTTP/1.0\r\n\r\n' >&3 &&
    read -r -t 5 status <&3 && [[ $status == *" 200 "* ]]
timeoutSeconds: 10
{{- end }}
