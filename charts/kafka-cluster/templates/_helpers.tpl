{{- define "kafka-cluster.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /* What stays when the release goes, unless keepOnDelete is false. */ -}}
{{- define "kafka-cluster.keep" -}}
{{- if .Values.keepOnDelete }}
annotations:
  helm.sh/resource-policy: keep
{{- end }}
{{- end }}

{{- /*
Where the pods may run: Strimzi's pod templates have no nodeSelector. Called with a list of the chart's
context and whether the pods are Kafka's nodes, which keep away from each other.
*/ -}}
{{- define "kafka-cluster.scheduling" -}}
{{- $ := index . 0 -}}
{{- $nodes := index . 1 -}}
{{- if or $nodes $.Values.nodeSelector }}
affinity:
  {{- with $.Values.nodeSelector }}
  nodeAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      nodeSelectorTerms:
      - matchExpressions:
        {{- range $key, $value := . }}
        - key: {{ $key }}
          operator: In
          values: [{{ $value | quote }}]
        {{- end }}
  {{- end }}
  {{- if $nodes }}
  podAntiAffinity:
    preferredDuringSchedulingIgnoredDuringExecution:
    - weight: 100
      podAffinityTerm:
        topologyKey: kubernetes.io/hostname
        labelSelector:
          matchLabels:
            strimzi.io/cluster: {{ $.Release.Name }}
            strimzi.io/pool-name: {{ $.Release.Name }}-nodes
  {{- end }}
{{- end }}
{{- with $.Values.tolerations }}
tolerations:
  {{- toYaml . | nindent 2 }}
{{- end }}
{{- end }}
