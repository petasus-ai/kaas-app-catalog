{{- define "llamacpp.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end }}

{{- define "llamacpp.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- define "llamacpp.labels" -}}
helm.sh/chart: {{ include "llamacpp.chart" . }}
{{ include "llamacpp.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
The settings of a profile, as JSON: those of the values, then modelDefaults, the profile and overrides, a later one over an
earlier one; extraArgs add up. What would count for nothing stops the install.
*/ -}}
{{- define "llamacpp.run" -}}
{{- $keys := list "cpu" "memory" "contextLength" "parallel" "batchSize" "pooling" "promptCacheMiB" "reasoningByDefault" "extraArgs" -}}
{{- $run := pick .Values "cpu" "memory" "contextLength" "parallel" "batchSize" "pooling" "promptCacheMiB" "reasoningByDefault" -}}
{{- $args := .Values.extraArgs | default list -}}
{{- $name := .Values.profile | default "" -}}
{{- $profiles := .Values.profiles | default dict -}}
{{- if or $name $profiles .Values.modelDefaults .Values.overrides -}}
{{- if not (hasKey $profiles $name) -}}
{{- fail (printf "profile is one of %s, not %q" (keys $profiles | sortAlpha | join ", ") $name) -}}
{{- end -}}
{{- $layers := dict "modelDefaults" .Values.modelDefaults "profiles" (index $profiles $name) "overrides" .Values.overrides -}}
{{- range $where := list "modelDefaults" "profiles" "overrides" -}}
{{- range $key, $value := index $layers $where | default dict -}}
{{- if not (has $key $keys) -}}
{{- fail (printf "%s has %s, which is not one of %s" $where $key (join ", " $keys)) -}}
{{- end -}}
{{- if eq $key "extraArgs" -}}
{{- $args = concat $args $value -}}
{{- else -}}
{{- $_ := set $run $key $value -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $_ := set $run "extraArgs" $args -}}
{{- if or (lt (int $run.cpu) 1) (ne (toString $run.cpu) (int $run.cpu | toString)) -}}
{{- fail (printf "cpu is a number of whole cores, 1 or more, not %v" $run.cpu) -}}
{{- end -}}
{{- if lt (int $run.parallel) 1 -}}
{{- fail "parallel is 1 or more" -}}
{{- end -}}
{{- if not (has $run.pooling (list "" "mean" "cls" "last")) -}}
{{- fail (printf "pooling is mean, cls, last or empty, not %s" $run.pooling) -}}
{{- end -}}
{{- range $args -}}
{{- $name := regexFind "^-[^=\\s]*" (toString .) | lower | replace "_" "-" -}}
{{- if has $name (list "-m" "--model" "-mu" "--model-url" "-hf" "--hf-repo" "-hff" "--hf-file" "-hft" "--hf-token" "-a" "--alias" "--host" "--port" "--api-key" "--api-key-file" "-t" "--threads" "-c" "--ctx-size" "-np" "--parallel" "-b" "--batch-size" "-ub" "--ubatch-size" "-cram" "--cache-ram" "--embedding" "--embeddings" "--pooling" "--metrics" "-rea" "--reasoning" "--tools" "--webui" "--ui" "--slot-save-path" "--media-path" "--path") -}}
{{- fail (printf "extraArgs has %s, which the chart sets itself or does not offer" $name) -}}
{{- end -}}
{{- end -}}
{{- toJson $run -}}
{{- end }}

{{- define "llamacpp.servedName" -}}
{{- .Values.model.servedName | default .Values.model.id -}}
{{- end }}

{{- define "llamacpp.keySecret" -}}
{{- .Values.apiKeySecret.name | default .Release.Name -}}
{{- end }}

{{- /*
Whether the release makes that Secret: its own always, a shared one when there is none, or it is
the release that made it. Of another's it needs only the key in it.
*/ -}}
{{- define "llamacpp.makesKeySecret" -}}
{{- $name := include "llamacpp.keySecret" . -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace $name -}}
{{- if or (eq $name .Release.Name) (not $existing) -}}
true
{{- else if eq (dig "metadata" "annotations" "meta.helm.sh/release-name" "" $existing) .Release.Name -}}
true
{{- else if not (dig "data" "api-key" "" $existing) -}}
{{- fail (printf "the Secret %s of apiKeySecret has no key api-key" $name) -}}
{{- end -}}
{{- end }}

{{- /*
The API key: the Secret's when there is one, so an upgrade keeps it, else a new one. Helm's
lookup reads with the rights of whoever installs; the console's project roles that may install
an app may read the project's Secrets.
*/ -}}
{{- define "llamacpp.apiKey" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace (include "llamacpp.keySecret" .) -}}
{{- if and $existing $existing.data (index $existing.data "api-key") -}}
{{- index $existing.data "api-key" | b64dec -}}
{{- else -}}
{{- printf "sk-%s" (randAlphaNum 40) -}}
{{- end -}}
{{- end }}

{{- define "llamacpp.claimName" -}}
{{- with .Values.persistence -}}
{{- if .existingClaim -}}
{{- .existingClaim -}}
{{- else if .sharedStorageClass -}}
{{- printf "%s-models-%s" $.Release.Name .sharedStorageClass -}}
{{- else -}}
{{- printf "%s-models" $.Release.Name -}}
{{- end -}}
{{- end -}}
{{- end }}

{{- /* The models on the claim, for its annotation: see the chart vllm. */ -}}
{{- define "llamacpp.modelsOnClaim" -}}
{{- $claim := include "llamacpp.claimName" . -}}
{{- $have := dig "metadata" "annotations" "models.petasus.io/models" "" (lookup "v1" "PersistentVolumeClaim" .Release.Namespace $claim | default dict) | splitList "," | compact -}}
{{- $id := .Values.model.id -}}
{{- if and $have .Release.IsInstall (not .Values.persistence.allowOtherModel) (not (has $id $have)) -}}
{{- fail (printf "the volume %s of an earlier app has the model %s, and not %s. Delete the volume if nobody needs it, give this app another name, or set persistence.allowOtherModel to put both on it" $claim (join ", " $have) $id) -}}
{{- end -}}
{{- append $have $id | uniq | join "," -}}
{{- end }}

{{- /* The size of the claim in Gi: the wanted one, or the claim's when that is larger, as a claim cannot shrink. */ -}}
{{- define "llamacpp.volumeSize" -}}
{{- $want := .Values.persistence.size | toString -}}
{{- $have := dig "spec" "resources" "requests" "storage" "" (lookup "v1" "PersistentVolumeClaim" .Release.Namespace (include "llamacpp.claimName" .) | default dict) -}}
{{- if and $have (not (and (hasSuffix "Gi" $want) (hasSuffix "Gi" $have) (gt (trimSuffix "Gi" $want | int) (trimSuffix "Gi" $have | int)))) -}}
{{- $have -}}
{{- else -}}
{{- $want -}}
{{- end -}}
{{- end }}

{{- /* The number of pods: the wanted one, or with keep the one that the Deployment has. */ -}}
{{- define "llamacpp.replicas" -}}
{{- $live := "" -}}
{{- if .keep -}}
{{- $live = dig "spec" "replicas" "" (lookup "apps/v1" "Deployment" .ns .name | default dict) | toString -}}
{{- end -}}
{{- $live | default (int .want | toString) -}}
{{- end }}

{{- /* The PriorityClass of the pods: that of the values, or the platform's for model servers. One that runs without it gets
it with another version of this chart alone, as it starts the pods anew. */ -}}
{{- define "llamacpp.priorityClass" -}}
{{- $class := .Values.priorityClassName -}}
{{- $classes := list -}}
{{- range (lookup "scheduling.k8s.io/v1" "PriorityClass" "" "" | default dict).items -}}
{{- $classes = append $classes .metadata.name -}}
{{- end -}}
{{- if and $class $classes (not (has $class $classes)) -}}
{{- fail (printf "the cluster has no PriorityClass %s (priorityClassName)" $class) -}}
{{- end -}}
{{- $platforms := "petasus-model-server" -}}
{{- if and (not $class) (has $platforms $classes) -}}
{{- $live := lookup "apps/v1" "Deployment" .Release.Namespace .Release.Name | default dict -}}
{{- $class = $platforms -}}
{{- if and $live (eq (dig "metadata" "labels" "helm.sh/chart" "" $live) (include "llamacpp.chart" .)) -}}
{{- $class = eq (dig "spec" "template" "spec" "priorityClassName" "" $live) $platforms | ternary $platforms "" -}}
{{- end -}}
{{- end -}}
{{- $class -}}
{{- end }}

{{- define "llamacpp.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end }}

{{- /* A NetworkPolicy's peer, called with (list <project> <app>): the app's pods there, or all without one. */ -}}
{{- define "llamacpp.peer" -}}
namespaceSelector:
  matchLabels:
    kubernetes.io/metadata.name: {{ index . 0 }}
{{- with index . 1 }}
podSelector:
  matchLabels:
    app.kubernetes.io/name: {{ . }}
{{- end }}
{{- end }}

{{- /*
How loaded the model is, as PromQL, for the autoscaler, by the rule of the chart vllm: over 1, the requests that wait for
each pod in parts of waitingPerReplica; 0, when one pod less would do; 1 between them, and while a pod is starting. One
pod less would do when nothing waits and the others could work on twice what runs. Nothing, when a pod that is ready has no
metrics: the autoscaler then leaves the number as it is. Called with a dict of ns, name, waiting and parallel.
*/ -}}
{{- define "llamacpp.load" -}}
{{- $m := printf "{namespace=%q,service=%q}" .ns .name -}}
{{- $d := printf "{namespace=%q,deployment=%q}" .ns .name -}}
{{- $waiting := printf "sum(llamacpp:requests_deferred%s)" $m -}}
{{- $pods := printf "count(count by (pod) (llamacpp:requests_deferred%s))" $m -}}
(
  ({{ $waiting }} / {{ $pods }} / {{ .waiting }}) > 1
  unless sum(kube_deployment_spec_replicas{{ $d }}) > sum(kube_deployment_status_replicas_ready{{ $d }})
  or
  0 * (
    {{ $waiting }} == 0
    and sum(llamacpp:requests_processing{{ $m }}) <= 0.5 * {{ .parallel }} * ({{ $pods }} - 1)
  )
  or
  0 * {{ $waiting }} + 1
)
and
{{ $pods }} >= sum(kube_deployment_status_replicas_ready{{ $d }})
{{- end }}
