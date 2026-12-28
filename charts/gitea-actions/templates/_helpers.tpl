{{- define "gitea-actions.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "gitea-actions.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "gitea-actions.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "gitea-actions.jobsNamespace" -}}
{{- .Values.jobs.namespace | default .Release.Namespace -}}
{{- end }}

{{- /*
The runner's configuration file. Each label sends its jobs to a pod of its image. The comment above the
labels names the images as a registry has them: the catalog's image list, which a site mirrors, is
read from it.
*/ -}}
{{- define "gitea-actions.config" -}}
{{- $labels := list }}
{{- $images := list }}
{{- range $label, $image := .Values.jobs.images }}
{{- if $image }}
{{- $ref := printf "%s/%s:%s" $image.registry $image.repository (toString $image.tag) }}
{{- $labels = append $labels (printf "%s:kubernetes://%s" $label $ref) }}
{{- $images = append $images $ref }}
{{- end }}
{{- end }}
{{- $container := dict "resources" .Values.jobs.resources "securityContext" .Values.jobs.containerSecurityContext }}
{{- $job := merge (dict "name" "job") $container }}
{{- /* The job's directory is a volume, which root owns, and git refuses the directory of another user
unless it is told not to. The pod is the job's own. */}}
{{- $git := list
  (dict "name" "GIT_CONFIG_COUNT" "value" "1")
  (dict "name" "GIT_CONFIG_KEY_0" "value" "safe.directory")
  (dict "name" "GIT_CONFIG_VALUE_0" "value" "*") }}
{{- $_ := set $job "env" (concat $git .Values.jobs.env) }}
{{- $service := merge (dict "name" "$services") $container }}
{{- $pod := dict "securityContext" .Values.jobs.podSecurityContext "containers" (list $job $service) }}
{{- with .Values.imagePullSecrets }}{{ $_ := set $pod "imagePullSecrets" . }}{{ end }}
{{- $kubernetes := dict "namespace" (include "gitea-actions.jobsNamespace" .) "pod_template" (dict "spec" $pod) }}
{{- /* With a template of its own under a label's name, the runner puts it over pod_template. */}}
{{- with .Values.jobs.podTemplate }}
{{- $templates := dict }}
{{- $extra := . }}
{{- range $label, $image := $.Values.jobs.images }}{{ $_ := set $templates $label $extra }}{{ end }}
{{- $_ := set $kubernetes "pod_templates" $templates }}
{{- end }}
{{- $runner := dict
  "capacity" (int .Values.capacity)
  "labels" $labels
  "node_download" false
  "shutdown_timeout" "5m" }}
{{- $config := dict
  "runner" $runner
  "cache" (dict "dir" "/data/cache")
  "kubernetes" $kubernetes
  "metrics" (dict "enabled" true "addr" ":9101") -}}
# The jobs' images:
{{- range uniq $images }}
#   {{ . }}
{{- end }}
{{ mergeOverwrite $config (deepCopy .Values.config) | toYaml }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "gitea-actions.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}
