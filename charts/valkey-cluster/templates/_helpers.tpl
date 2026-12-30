{{- define "valkey-cluster.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
The labels of the servers' pods are those of the app valkey, not of this chart's name: a StatefulSet's
selector cannot change, and a release of valkey becomes one of this chart in place.
*/ -}}
{{- define "valkey-cluster.serverLabels" -}}
app.kubernetes.io/name: valkey
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "valkey-cluster.proxyLabels" -}}
app.kubernetes.io/name: valkey-proxy
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /*
The password: the Secret's when there is one, so an upgrade keeps it, else a new one. Helm's
lookup reads with the rights of whoever installs; the console's project roles that may install
an app may read the project's Secrets.
*/ -}}
{{- define "valkey-cluster.password" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace .Release.Name -}}
{{- if and $existing $existing.data (index $existing.data "password") -}}
{{- index $existing.data "password" | b64dec -}}
{{- else -}}
{{- randAlphaNum 32 -}}
{{- end -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "valkey-cluster.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* One pod of a kind on a node, where there are nodes enough. */ -}}
{{- define "valkey-cluster.spread" -}}
podAntiAffinity:
  preferredDuringSchedulingIgnoredDuringExecution:
  - weight: 100
    podAffinityTerm:
      topologyKey: kubernetes.io/hostname
      labelSelector:
        matchLabels:
          {{- . | nindent 10 }}
{{- end }}

{{- define "valkey-cluster.podCommon" -}}
automountServiceAccountToken: false
enableServiceLinks: false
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
