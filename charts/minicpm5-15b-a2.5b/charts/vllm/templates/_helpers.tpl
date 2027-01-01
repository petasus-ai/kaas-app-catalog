{{- define "vllm.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end }}

{{- define "vllm.labels" -}}
helm.sh/chart: {{ include "vllm.chart" . }}
{{ include "vllm.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- /*
What the pods are found by. The slot b (versions) has a name of its own, as the selector of a Deployment
that is there cannot change, and that of the slot a would find the pods of b too.
*/ -}}
{{- define "vllm.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}{{ if eq (.Slot | default "a") "b" }}-b{{ end }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}

{{- /* The labels of an object that must not be found by those: called with (list <context> <name>). */ -}}
{{- define "vllm.otherLabels" -}}
{{- $labels := include "vllm.labels" (index . 0) | fromYaml -}}
{{- $_ := set $labels "app.kubernetes.io/name" (index . 1) -}}
{{- toYaml $labels -}}
{{- end }}

{{- /* The name of a slot's Deployment, and of what belongs to it alone. */ -}}
{{- define "vllm.fullname" -}}
{{- .Release.Name -}}{{- if eq .Slot "b" -}}-b{{- end -}}
{{- end }}

{{- /* Puts the map src into dst, deep, an empty value too: called with (list dst src replaced), where the keys of replaced are taken whole. */ -}}
{{- define "vllm.mergeInto" -}}
{{- $dst := index . 0 -}}
{{- $replaced := index . 2 -}}
{{- range $key, $value := index . 1 -}}
{{- if and (kindIs "map" $value) (kindIs "map" (index $dst $key)) (not (has $key $replaced)) -}}
{{- include "vllm.mergeInto" (list (index $dst $key) $value $replaced) -}}
{{- else -}}
{{- $_ := set $dst $key $value -}}
{{- end -}}
{{- end -}}
{{- end }}

{{- /*
Refuses the arguments of files/refused-args.yaml, in every way that vLLM's parser takes for one: a _ for a -,
the beginning of a name, --no- and --disable-, a part of a JSON value after a dot, and a short name with its
value. A value is not in the message, as it may be a key. Called with a dict of Files, where, args, overrides
and pictures.
*/ -}}
{{- define "vllm.refuseArgs" -}}
{{- $refused := .Files.Get "files/refused-args.yaml" | fromYamlArray -}}
{{- $where := .where -}}
{{- $overrides := .overrides -}}
{{- $pictures := .pictures -}}
{{- range .args -}}
{{- $written := regexFind "^-[^=\\s]*" . -}}
{{- if or (hasPrefix "$(" .) (contains "$(" $written) -}}
{{- fail (printf "%s has an argument whose name comes from a variable: write it as --name=$(VARIABLE)" $where) -}}
{{- end -}}
{{- if $written -}}
{{- $name := index (splitList "." $written) 0 -}}
{{- $long := hasPrefix "--" $written -}}
{{- if $long -}}
{{- $name = $name | lower | replace "_" "-" -}}
{{- $name = regexReplaceAll "^--(no-enable-|no-disable-|disable-)" $name "--enable-" -}}
{{- $name = regexReplaceAll "^--no-" $name "--" -}}
{{- end -}}
{{- range $rule := $refused -}}
{{- if or (eq $rule.in "all") $overrides (and (eq $rule.in "pictures") $pictures) -}}
{{- range $rule.args -}}
{{- if or (hasPrefix $name .) (and (not $long) (eq (len .) 2) (hasPrefix . $name)) -}}
{{- $instead := "" -}}
{{- with $rule.set -}}
{{- $instead = printf " Set %s instead." . -}}
{{- end -}}
{{- fail (printf "%s has %s. %s%s" $where $written $rule.why $instead) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end }}

{{- /*
The values the templates go by, as JSON: .Values, and with a profile the settings of
files/run-defaults.yaml from the chart's defaults, modelDefaults, the profile and overrides, a
later one over an earlier one. extraArgs add up, but for the chart's own, which are of another
model; extraEnv add up by name. What would count for nothing stops the install.
*/ -}}
{{- define "vllm.values" -}}
{{- $values := deepCopy .Values -}}
{{- $name := .Values.profile | default "" -}}
{{- $profiles := .Values.profiles | default dict -}}
{{- if or $name $profiles .Values.modelDefaults .Values.overrides -}}
{{- if not $profiles -}}
{{- fail "profile, modelDefaults and overrides are for an app that brings profiles, and this one has none: set the values themselves, such as maxModelLen" -}}
{{- end -}}
{{- if not (hasKey $profiles $name) -}}
{{- fail (printf "profile is one of %s, not %q" (keys $profiles | sortAlpha | join ", ") $name) -}}
{{- end -}}
{{- $defaults := .Files.Get "files/run-defaults.yaml" | fromYaml -}}
{{- $keys := keys $defaults | sortAlpha -}}
{{- $changed := list -}}
{{- range $keys -}}
{{- if ne (index $.Values . | toJson) (index $defaults . | toJson) -}}
{{- $changed = append $changed . -}}
{{- end -}}
{{- end -}}
{{- if $changed -}}
{{- fail (printf "with a profile (%s), %s cannot be set at the top: put it under overrides" $name (join ", " $changed)) -}}
{{- end -}}
{{- $run := omit $defaults "extraArgs" "extraEnv" -}}
{{- $args := list -}}
{{- $env := list -}}
{{- $layers := list
  (list "modelDefaults" (.Values.modelDefaults | default dict))
  (list (printf "profiles.%s" $name) (index $profiles $name | default dict))
  (list "overrides" (.Values.overrides | default dict)) -}}
{{- range $layers -}}
{{- $where := index . 0 -}}
{{- $layer := index . 1 -}}
{{- range $key, $value := $layer -}}
{{- if not (hasKey $defaults $key) -}}
{{- fail (printf "%s.%s: a profile has only %s" $where $key (join ", " $keys)) -}}
{{- end -}}
{{- if eq $key "extraArgs" -}}
{{- $args = concat $args (include "vllm.argList" $value | fromJsonArray) -}}
{{- else if eq $key "extraEnv" -}}
{{- range $new := $value -}}
{{- $kept := list -}}
{{- range $env -}}
{{- if ne .name $new.name -}}
{{- $kept = append $kept . -}}
{{- end -}}
{{- end -}}
{{- $env = append $kept $new -}}
{{- end -}}
{{- else if and (kindIs "map" (index $defaults $key)) (ne $key "speculativeConfig") -}}
{{- /* Two levels, as resources.limits.memory; an empty value counts too, as selectors: []. */ -}}
{{- $have := index $run $key -}}
{{- range $k, $v := $value -}}
{{- if and (eq $key "gpu") (not (hasKey $defaults.gpu $k)) -}}
{{- fail (printf "%s.gpu.%s: gpu has only %s" $where $k (keys $defaults.gpu | sortAlpha | join ", ")) -}}
{{- end -}}
{{- if and (kindIs "map" $v) (kindIs "map" (index $have $k)) -}}
{{- range $kk, $vv := $v -}}
{{- $_ := set (index $have $k) $kk $vv -}}
{{- end -}}
{{- else -}}
{{- $_ := set $have $k (deepCopy $v) -}}
{{- end -}}
{{- end -}}
{{- else -}}
{{- $_ := set $run $key $value -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- range $key, $value := $run -}}
{{- $_ := set $values $key $value -}}
{{- end -}}
{{- $_ := set $values "extraArgs" $args -}}
{{- $_ := set $values "extraEnv" $env -}}
{{- if and $values.imageInput.enabled (not $values.imageInput.offered) -}}
{{- fail "imageInput.enabled: this model has not passed its test with pictures" -}}
{{- end -}}
{{- range $layers -}}
{{- $where := index . 0 -}}
{{- include "vllm.refuseArgs" (dict "Files" $.Files "where" (printf "%s.extraArgs" $where) "args" (include "vllm.argList" (index . 1).extraArgs | fromJsonArray)
  "overrides" (eq $where "overrides") "pictures" $values.imageInput.enabled) -}}
{{- end -}}
{{- else -}}
{{- include "vllm.refuseArgs" (dict "Files" .Files "where" "extraArgs" "args" (include "vllm.argList" $values.extraArgs | fromJsonArray)
  "overrides" false "pictures" $values.imageInput.enabled) -}}
{{- end -}}
{{- if $values.kvOffload.storage.enabled -}}
{{- include "vllm.refuseArgs" (dict "Files" .Files "where" "kvOffload.storage.extraArgs" "args" $values.kvOffload.storage.extraArgs "overrides" false "pictures" $values.imageInput.enabled) -}}
{{- end -}}
{{- range $values.extraEnv -}}
{{- if has .name (list "VLLM_API_KEY" "VLLM_SERVER_DEV_MODE" "VLLM_ALLOW_RUNTIME_LORA_UPDATING") -}}
{{- fail (printf "extraEnv has %s, which shows the key in the pod's settings or opens the server" .name) -}}
{{- end -}}
{{- end -}}
{{- toJson $values -}}
{{- end }}

{{- /* A value as an argument has it: a whole number without an exponent, 1048576 and not 1.048576e+06. */ -}}
{{- define "vllm.arg" -}}
{{- if and (kindIs "float64" .) (eq (toString .) (toString (floor .))) -}}
{{- int64 . -}}
{{- else -}}
{{- . -}}
{{- end -}}
{{- end }}

{{- /* Arguments, given as a list or as one string split at its spaces, as a JSON list. */ -}}
{{- define "vllm.argList" -}}
{{- $list := . | default list -}}
{{- if kindIs "string" $list -}}
{{- $list = regexSplit "\\s+" (trim $list) -1 | compact -}}
{{- end -}}
{{- $out := list -}}
{{- range $list -}}
{{- $out = append $out (include "vllm.arg" .) -}}
{{- end -}}
{{- toJson $out -}}
{{- end }}

{{- /* The Secret with the API key: the release's own, or the one apps share. */ -}}
{{- define "vllm.keySecret" -}}
{{- (.Values.apiKeySecret | default dict).name | default .Release.Name -}}
{{- end }}

{{- /*
Whether the release makes that Secret: its own always, a shared one when there is none, or it is
the release that made it. Of another's it needs only the key in it.
*/ -}}
{{- define "vllm.makesKeySecret" -}}
{{- $name := include "vllm.keySecret" . -}}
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
{{- define "vllm.apiKey" -}}
{{- $existing := lookup "v1" "Secret" .Release.Namespace (include "vllm.keySecret" .) -}}
{{- if and $existing $existing.data (index $existing.data "api-key") -}}
{{- index $existing.data "api-key" | b64dec -}}
{{- else -}}
{{- printf "sk-%s" (randAlphaNum 40) -}}
{{- end -}}
{{- end }}

{{- define "vllm.servedName" -}}
{{- .Values.model.servedName | default .Values.model.id -}}
{{- end }}

{{- /* The claim of the model's volume; none when the model comes from an image. Both slots share a shared one. */ -}}
{{- define "vllm.claimName" -}}
{{- if .Values.persistence.existingClaim -}}
{{- .Values.persistence.existingClaim -}}
{{- else if .Values.persistence.sharedStorageClass -}}
{{- printf "%s-models-%s" .Release.Name .Values.persistence.sharedStorageClass -}}
{{- else -}}
{{- printf "%s-models" (include "vllm.fullname" .) -}}
{{- end -}}
{{- end }}

{{- /* The directory of the model on the volume, under /models. */ -}}
{{- define "vllm.modelDir" -}}
{{- .Values.model.id -}}
{{- if include "vllm.perRevision" . -}}
@{{- .Values.model.revision | default "main" | replace ":" "-" -}}
{{- end -}}
{{- end }}

{{- define "vllm.perRevision" -}}
{{- $p := .Values.persistence -}}
{{- if and .Values.model.download (not .Values.model.image) (or $p.perRevision (and $p.sharedStorageClass (not $p.existingClaim))) -}}
true
{{- end -}}
{{- end }}

{{- /*
The ids of the models on the claim, for its annotation: those it names already, and this app's (a list). An
install that finds another model there, of an earlier app of the same name, stops: the volume has the size
for one. Called with (list <context> <ids>).
*/ -}}
{{- define "vllm.modelsOnClaim" -}}
{{- $ctx := index . 0 -}}
{{- $claim := include "vllm.claimName" $ctx -}}
{{- $existing := lookup "v1" "PersistentVolumeClaim" $ctx.Release.Namespace $claim | default dict -}}
{{- $have := dig "metadata" "annotations" "models.petasus.io/models" "" $existing | splitList "," | compact -}}
{{- $ids := index . 1 -}}
{{- if and $have $ctx.Release.IsInstall (not $ctx.Values.persistence.allowOtherModel) -}}
{{- range $ids -}}
{{- if not (has . $have) -}}
{{- fail (printf "the volume %s of an earlier app has the model %s, and not %s. Delete the volume if nobody needs it, give this app another name, or set persistence.allowOtherModel to put both on it" $claim (join ", " $have) .) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- concat $have $ids | uniq | join "," -}}
{{- end }}

{{- /* A size in Gi alone, as a number: called with (list <where> <size>). */ -}}
{{- define "vllm.gib" -}}
{{- $size := index . 1 | toString -}}
{{- if regexMatch "^[0-9]+Gi$" $size -}}
{{- trimSuffix "Gi" $size -}}
{{- else if regexMatch "^[0-9]+Ti$" $size -}}
{{- mul (trimSuffix "Ti" $size | int64) 1024 -}}
{{- else -}}
{{- fail (printf "with kvOffload.sizeGiB, %s is in Gi or Ti, not %s: the chart adds to it" (index . 0) $size) -}}
{{- end -}}
{{- end }}

{{- /* The GiB of the node's memory that the KV cache takes in the pod. With AI storage its server has them. */ -}}
{{- define "vllm.offloadGiB" -}}
{{- if .Values.kvOffload.storage.enabled -}}0{{- else -}}{{- int64 .Values.kvOffload.sizeGiB -}}{{- end -}}
{{- end }}

{{- /* The arguments of vLLM for the engine settings, as a JSON list; none for what is off. */ -}}
{{- define "vllm.engineArgs" -}}
{{- $args := list -}}
{{- with int64 .Values.maxNumSeqs -}}
{{- $args = append $args (printf "--max-num-seqs=%d" .) -}}
{{- end -}}
{{- with int64 .Values.maxNumBatchedTokens -}}
{{- $args = append $args (printf "--max-num-batched-tokens=%d" .) -}}
{{- end -}}
{{- if .Values.priorityScheduling -}}
{{- $args = append $args "--scheduling-policy=priority" -}}
{{- end -}}
{{- with .Values.gpuMemoryUtilization -}}
{{- $args = append $args (printf "--gpu-memory-utilization=%s" (include "vllm.arg" .)) -}}
{{- end -}}
{{- with .Values.speculativeConfig -}}
{{- $args = append $args (printf "--speculative-config=%s" (toJson .)) -}}
{{- end -}}
{{- $kv := .Values.kvOffload -}}
{{- if $kv.storage.enabled -}}
{{- if not $kv.storage.address -}}
{{- fail "kvOffload.storage.enabled needs the address of the cluster's LMCache server (kvOffload.storage.address): this cluster has no AI storage ready" -}}
{{- end -}}
{{- /* Of a part of the cache that does not come, vLLM would fail the request; recompute has the model compute it. */ -}}
{{- $config := dict "kv_connector" "LMCacheMPConnector" "kv_connector_module_path" "petasus_lmcache" "kv_role" "kv_both" "kv_load_failure_policy" "recompute"
  "kv_connector_extra_config" (dict "lmcache.mp.host" $kv.storage.address "lmcache.mp.port" (int $kv.storage.port) "lmcache.mp.isolated_ipc" true "lmcache.mp.mq_timeout" 30) -}}
{{- $args = concat $args (list "--enable-prefix-caching" (printf "--kv-transfer-config=%s" (toJson $config))) $kv.storage.extraArgs -}}
{{- else if int64 $kv.sizeGiB -}}
{{- $args = append $args (printf "--kv-offloading-size=%d" (int64 $kv.sizeGiB)) -}}
{{- $args = append $args "--kv-offloading-backend=native" -}}
{{- end -}}
{{- if .Values.weightLoading.streamer -}}
{{- $args = concat $args (list "--load-format=runai_streamer" (printf "--model-loader-extra-config=%s" (dict "concurrency" (int .Values.weightLoading.concurrency) | toJson))) -}}
{{- end -}}
{{- toJson $args -}}
{{- end }}

{{- /*
Pictures come inside a request alone: no address is of the one domain that is allowed, which cannot exist.
These come last, as vLLM takes the last of an argument that comes twice, and a model file has
--language-model-only.
*/ -}}
{{- define "vllm.pictureArgs" -}}
{{- $args := list -}}
{{- if .Values.imageInput.enabled -}}
{{- $args = list "--no-language-model-only" (printf "--limit-mm-per-prompt=%s" (dict "image" (int .Values.imageInput.maxImages) "video" 0 "audio" 0 | toJson)) "--allowed-media-domains=nowhere.invalid" -}}
{{- end -}}
{{- toJson $args -}}
{{- end }}

{{- /*
The number of pods of a Deployment: the wanted one, or with keep the one it has. Without the field Helm would
take away the number it wrote before, and Kubernetes put 1 there. Called with a dict of ns, name, want, keep.
*/ -}}
{{- define "vllm.replicas" -}}
{{- $live := "" -}}
{{- if .keep -}}
{{- $live = dig "spec" "replicas" "" (lookup "apps/v1" "Deployment" .ns .name | default dict) | toString -}}
{{- end -}}
{{- $live | default (int .want | toString) -}}
{{- end }}

{{- /*
The PriorityClass of a Deployment's pods: that of the values, or the platform's for model servers where the cluster
has it. Another one starts the pods anew, so a Deployment that is there gets it with another version of this chart
alone, and never while two versions run: no pod restarts by that. Called with a dict of Values, Chart, ns, name, marked.
*/ -}}
{{- define "vllm.priorityClass" -}}
{{- $class := .Values.priorityClassName -}}
{{- if not $class -}}
{{- $platforms := "petasus-model-server" -}}
{{- $classes := list -}}
{{- range (lookup "scheduling.k8s.io/v1" "PriorityClass" "" "" | default dict).items -}}
{{- $classes = append $classes .metadata.name -}}
{{- end -}}
{{- $live := lookup "apps/v1" "Deployment" .ns .name | default dict -}}
{{- $same := eq (dig "metadata" "labels" "helm.sh/chart" "" $live) (include "vllm.chart" .) -}}
{{- if has $platforms $classes -}}
{{- $class = $platforms -}}
{{- if and $live (or .marked $same) -}}
{{- $class = eq (dig "spec" "template" "spec" "priorityClassName" "" $live) $platforms | ternary $platforms "" -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $class -}}
{{- end }}

{{- /*
The size of the model's volume, in Gi alone: the wanted one, or the claim's when that is
larger, as a claim cannot shrink. A size in another unit is the claim's own from then on.
*/ -}}
{{- define "vllm.volumeSize" -}}
{{- $want := .Values.persistence.size | toString -}}
{{- $existing := lookup "v1" "PersistentVolumeClaim" .Release.Namespace (include "vllm.claimName" .) -}}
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

{{- /*
What the pod claims, as a ResourceClaimTemplate's spec. The request has the container's name, as
the ones the console writes do.
*/ -}}
{{- define "vllm.claimSpec" -}}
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
{{- define "vllm.claimTemplateName" -}}
{{- printf "%s-gpu-%s" (include "vllm.fullname" .) (include "vllm.claimSpec" . | sha256sum | trunc 8) -}}
{{- end }}

{{- /* What LMCache's connector needs: the key of the node's server. It tells its makers about each start otherwise. */ -}}
{{- define "vllm.storageEnv" -}}
{{- with .Values.kvOffload.storage -}}
{{- if .enabled -}}
- name: LMCACHE_API_KEY
  valueFrom:
    secretKeyRef:
      name: {{ .keySecret.name }}
      key: {{ .keySecret.key }}
      # Without it the model starts without the AI storage: its workspace has no part of it any more.
      optional: true
{{- if or (ne .scope "workspace") (int .retentionDays) }}
# Who shares the cache, and for how long it is kept (files/petasus_lmcache.py).
- name: PETASUS_CACHE_SCOPE
  value: {{ eq .scope "workspace" | ternary "" (eq .scope "project" | ternary $.Release.Namespace (printf "%s/%s" $.Release.Namespace $.Release.Name)) | quote }}
- name: PETASUS_CACHE_DAYS
  value: {{ int .retentionDays | quote }}
{{- end }}
- name: LMCACHE_TRACK_USAGE
  value: "false"
- name: LMCACHE_DISABLE_BANNER
  value: "1"
{{- end -}}
{{- end -}}
{{- end }}

{{- /* The settings of vLLM, for vllm serve and for the check before it. */ -}}
{{- define "vllm.engineEnv" -}}
# The model is in the pod: nothing is looked up on Hugging Face, and no usage statistics go
# to vLLM's makers.
- name: HF_HUB_OFFLINE
  value: "1"
- name: TRANSFORMERS_OFFLINE
  value: "1"
- name: VLLM_NO_USAGE_STATS
  value: "1"
- name: HOME
  value: /home/vllm
# The CPU image has no name for the user 2000, which Python looks for.
- name: USER
  value: vllm
{{- with .Values.extraEnv }}
{{- toYaml . | nindent 0 }}
{{- end }}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "vllm.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* A NetworkPolicy's peer, called with (list <project> <app>): the app's pods there, or all without one. */ -}}
{{- define "vllm.peer" -}}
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
How loaded the model is, as PromQL, for the autoscaler: over 1, the requests that wait for each pod in parts of
waitingPerReplica; 0, when one pod less would do; 1 between them, and while a pod is starting. The autoscaler
multiplies the load with the pods that are ready: over 1 it would add one after the other until the first is
ready, or take starting ones away. Nothing, when a pod that is ready has no
metrics: the autoscaler then leaves the number as it is. Called with a dict of ns, service, deployment, waiting and
seqs (maxNumSeqs).
*/ -}}
{{- define "vllm.load" -}}
{{- $m := printf "{namespace=%q,service=%q}" .ns .service -}}
{{- $d := printf "{namespace=%q,deployment=%q}" .ns .deployment -}}
{{- $waiting := printf "sum(vllm:num_requests_waiting%s)" $m -}}
{{- $pods := printf "count(count by (pod) (vllm:num_requests_waiting%s))" $m -}}
(
  ({{ $waiting }} / {{ $pods }} / {{ .waiting }}) > 1
  unless sum(kube_deployment_spec_replicas{{ $d }}) > sum(kube_deployment_status_replicas_ready{{ $d }})
  or
  0 * (
    {{ $waiting }} == 0
    and sum(vllm:kv_cache_usage_perc{{ $m }}) <= 0.5 * ({{ $pods }} - 1)
    {{- if .seqs }}
    and sum(vllm:num_requests_running{{ $m }}) <= 0.5 * {{ .seqs }} * ({{ $pods }} - 1)
    {{- end }}
  )
  or
  0 * {{ $waiting }} + 1
)
and
{{ $pods }} >= sum(kube_deployment_status_replicas_ready{{ $d }})
{{- end }}
