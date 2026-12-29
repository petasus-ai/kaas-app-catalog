{{- define "opensearch-cluster.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
The password of the Secret <release>-<suffix>, called with a list of the chart's context and the suffix:
the Secret's when there is one, so an upgrade keeps it, else a new one, with the kinds of characters
OpenSearch asks for. Helm's lookup reads with the rights of whoever installs; the console's project roles
that may install an app may read the project's Secrets.
*/ -}}
{{- define "opensearch-cluster.password" -}}
{{- $release := (index . 0).Release -}}
{{- $existing := lookup "v1" "Secret" $release.Namespace (printf "%s-%s" $release.Name (index . 1)) -}}
{{- if and $existing $existing.data (index $existing.data "password") -}}
{{- index $existing.data "password" | b64dec -}}
{{- else -}}
{{- randAlphaNum 28 }}-aB3
{{- end -}}
{{- end }}

{{- /*
The ConfigMap with the metrics plugin, or nothing with the metrics off. OpenSearch does not start with a
plugin made for another version, so with an image.tag other than the plugin's there is none either.
*/ -}}
{{- define "opensearch-cluster.exporter" -}}
{{- $made := .Files.Get "files/exporter/plugin-descriptor.properties" | regexFind "(?m)^opensearch\\.version=.+$" | trimPrefix "opensearch.version=" | trim -}}
{{- if and .Values.metrics.enabled (eq $made (toString .Values.image.tag)) -}}
{{ .Release.Name }}-exporter-{{ $made }}
{{- end -}}
{{- end }}

{{- define "opensearch-cluster.image" -}}
{{ .registry }}/{{ .repository }}:{{ .tag }}
{{- end }}

{{- /* The restricted Pod Security profile; both images' user is 1000. */ -}}
{{- define "opensearch-cluster.podSecurityContext" -}}
runAsNonRoot: true
runAsUser: 1000
runAsGroup: 1000
fsGroup: 1000
fsGroupChangePolicy: OnRootMismatch
seccompProfile:
  type: RuntimeDefault
{{- end }}

{{- define "opensearch-cluster.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* Where the pods may run. */ -}}
{{- define "opensearch-cluster.scheduling" -}}
{{- with .Values.nodeSelector }}
nodeSelector:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- with .Values.tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}
