{{- define "dynamo-model.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "dynamo-model.image" -}}
{{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
{{- end }}

{{- /* The claim of the model's volume: another one for each shared class, as a claim cannot change its
class or its access mode. */ -}}
{{- define "dynamo-model.claimName" -}}
{{- $shared := .Values.persistence.sharedStorageClass -}}
{{- .Values.persistence.existingClaim | default (printf "%s-models%s" .Release.Name (empty $shared | ternary "" (printf "-%s" $shared))) -}}
{{- end }}

{{- define "dynamo-model.servedName" -}}
{{- .Values.model.servedName | default .Values.model.id -}}
{{- end }}

{{- /*
The size of the model's volume, in Gi alone: the wanted one, or the claim's when that is
larger, as a claim cannot shrink. A size in another unit is the claim's own from then on.
*/ -}}
{{- define "dynamo-model.volumeSize" -}}
{{- $want := .Values.persistence.size | toString -}}
{{- $existing := lookup "v1" "PersistentVolumeClaim" .Release.Namespace (include "dynamo-model.claimName" .) -}}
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

{{- /* What each worker claims, as a ResourceClaimTemplate's spec. */ -}}
{{- define "dynamo-model.claimSpec" -}}
devices:
  requests:
  - name: gpu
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
  {{- with .Values.rdma.deviceClass }}
  # A network card for the KV cache, from worker to worker past the CPU.
  - name: rdma
    exactly:
      deviceClassName: {{ . | quote }}
      allocationMode: ExactCount
      count: {{ int $.Values.rdma.count }}
  {{- end }}
{{- end }}

{{- /*
A ResourceClaimTemplate cannot change, so its name has the hash of what it asks for: an upgrade
that asks for something else makes a new one, and the workers are made again on it.
*/ -}}
{{- define "dynamo-model.claimTemplateName" -}}
{{- printf "%s-gpu-%s" .Release.Name (include "dynamo-model.claimSpec" . | sha256sum | trunc 8) -}}
{{- end }}

{{- /* The restricted Pod Security profile, with the pod's runAsNonRoot and seccomp. */ -}}
{{- define "dynamo-model.containerSecurityContext" -}}
allowPrivilegeEscalation: false
capabilities:
  drop: [ALL]
{{- end }}

{{- /* What the frontend's pod and the workers' have in common. */ -}}
{{- define "dynamo-model.podSpec" -}}
enableServiceLinks: false
# The image's user dynamo, in group 0 as the image has it.
securityContext:
  runAsNonRoot: true
  runAsUser: 1000
  runAsGroup: 0
  fsGroup: 1000
  # A model has large files: change their group only when the volume's top has another.
  fsGroupChangePolicy: OnRootMismatch
  seccompProfile:
    type: RuntimeDefault
{{- with .Values.imagePullSecrets }}
imagePullSecrets:
  {{- toYaml . | nindent 2 }}
{{- end }}
volumes:
- name: models
  {{- if .Values.model.image }}
  image:
    reference: {{ .Values.model.image | quote }}
    pullPolicy: IfNotPresent
  {{- else }}
  persistentVolumeClaim:
    claimName: {{ include "dynamo-model.claimName" . }}
  {{- end }}
{{- end }}

{{- define "dynamo-model.modelMount" -}}
- name: models
  mountPath: {{ empty .Values.model.image | ternary "/models" "/image" }}
  readOnly: true
{{- end }}

{{- /*
A kind of worker, one component of the DynamoGraphDeployment. It takes a dict: root, kind (worker, prefill
or decode) and, of the latter two, role, its end of the transfer from one to the other.
*/ -}}
{{- define "dynamo-model.worker" -}}
{{- $values := .root.Values }}
{{- $dir := printf "/models/%s" $values.model.id }}
{{- if $values.model.image }}
{{- $dir = printf "/image/%s" (trimPrefix "/" $values.model.imagePath) }}
{{- end }}
{{- $extraArgs := include "dynamo-model.argList" $values.extraArgs | fromJsonArray }}
{{- $nodes := int $values.multinode.nodeCount -}}
name: {{ .kind }}
type: {{ .kind }}
replicas: {{ include "dynamo-model.replicas" . }}
{{- if $values.autoscaling.enabled }}
# With it, and be it empty, Dynamo makes the DynamoGraphDeploymentScalingAdapter <release>-<kind>, which sets the
# number of replicas from then on: the autoscaler (autoscaling.yaml) tells it.
scalingAdapter: {}
{{- end }}
sharedMemorySize: {{ $values.shmSize }}
{{- if gt $nodes 1 }}
multinode:
  nodeCount: {{ $nodes }}
{{- end }}
podTemplate:
  spec:
    {{- include "dynamo-model.podSpec" .root | nindent 4 }}
    {{- with $values.placement.nodes }}
    affinity:
      nodeAffinity:
        requiredDuringSchedulingIgnoredDuringExecution:
          nodeSelectorTerms:
          - matchExpressions:
            - key: kubernetes.io/hostname
              operator: In
              values:
                {{- toYaml . | nindent 16 }}
    {{- end }}
    resourceClaims:
    - name: gpu
      resourceClaimTemplateName: {{ include "dynamo-model.claimTemplateName" .root }}
    {{- $download := and $values.model.download (not $values.model.image) }}
    {{- $s3 := and $download $values.model.s3.uri }}
    {{- if and $s3 (not (regexMatch "^s3://[a-z0-9][a-z0-9.-]{1,61}[a-z0-9](/[^/$]+)*/?$" $s3)) }}
    {{- fail (printf "model.s3.uri is s3://<bucket>/<folder>, not %s" $s3) }}
    {{- end }}
    {{- if or $download $values.model.check }}
    initContainers:
    {{- end }}
    {{- if $s3 }}
    # The file .downloaded says which folder and revision the directory holds, whole: with it the pod starts
    # without the storage. Workers that start together share one download.
    - name: download
      image: {{ include "dynamo-model.image" .root }}
      imagePullPolicy: {{ $values.image.pullPolicy }}
      # -P: no module comes from the working directory.
      command: [python3, -P, -c]
      args:
      - |
        {{- .root.Files.Get "files/download-s3.py" | nindent 8 }}
      - {{ $dir | quote }}
      - --lock
      {{- range $values.model.exclude }}
      - {{ printf "--exclude=%s" . | quote }}
      {{- end }}
      env:
      {{- with $values.model.s3 }}
      - name: MODEL_S3_URI
        value: {{ .uri | quote }}
      - name: MODEL_REVISION
        value: {{ $values.model.revision | quote }}
      {{- with .endpoint }}
      - name: MODEL_S3_ENDPOINT
        value: {{ . | quote }}
      {{- end }}
      {{- with .region }}
      - name: MODEL_S3_REGION
        value: {{ . | quote }}
      {{- end }}
      # No key but the one below: none of the node's, and none of a file.
      - name: AWS_EC2_METADATA_DISABLED
        value: "true"
      {{- if .accessKeySecret.name }}
      - name: AWS_ACCESS_KEY_ID
        valueFrom:
          secretKeyRef:
            name: {{ .accessKeySecret.name }}
            key: {{ .accessKeySecret.accessKey }}
      - name: AWS_SECRET_ACCESS_KEY
        valueFrom:
          secretKeyRef:
            name: {{ .accessKeySecret.name }}
            key: {{ .accessKeySecret.secretKey }}
      {{- end }}
      {{- end }}
      resources:
        {{- toYaml $values.frontend.resources | nindent 8 }}
      securityContext:
        {{- include "dynamo-model.containerSecurityContext" . | nindent 8 }}
      volumeMounts:
      - name: models
        mountPath: /models
    {{- else if $download }}
    # The file .downloaded says which model and revision the directory holds, whole: with it the
    # pod starts without Hugging Face. A download cut short goes on where it stopped, and workers that
    # start together share one: hf locks each file.
    - name: download
      image: {{ include "dynamo-model.image" .root }}
      imagePullPolicy: {{ $values.image.pullPolicy }}
      command: [sh, -euc]
      args:
      - |
        dir="/models/$MODEL_ID"
        want="$MODEL_ID@$MODEL_REVISION"
        if [ "$(cat "$dir/.downloaded" 2>/dev/null)" = "$want" ]; then
          echo "$want is on the volume"
          exit 0
        fi
        rm -f "$dir/.downloaded"
        {{- if $values.model.progress }}
        python3 -P - "$dir" "$@" <<'PROGRESS' &
        {{- .root.Files.Get "files/download-progress.py" | trim | nindent 8 }}
        PROGRESS
        {{- end }}
        hf download "$MODEL_ID" --revision "$MODEL_REVISION" --local-dir "$dir" "$@"
        echo "$want" > "$dir/.downloaded"
      - download
      {{- range $values.model.exclude }}
      - {{ printf "--exclude=%s" . | quote }}
      {{- end }}
      env:
      - name: MODEL_ID
        value: {{ $values.model.id | quote }}
      - name: MODEL_REVISION
        value: {{ $values.model.revision | default "main" | quote }}
      - name: HF_HUB_DISABLE_TELEMETRY
        value: "1"
      {{- with $values.model.endpoint }}
      - name: HF_ENDPOINT
        value: {{ . | quote }}
      {{- end }}
      {{- with $values.model.proxy }}
      - name: HTTPS_PROXY
        value: {{ . | quote }}
      - name: HTTP_PROXY
        value: {{ . | quote }}
      - name: NO_PROXY
        value: localhost,127.0.0.1,.svc,.svc.cluster.local,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
      {{- end }}
      {{- with $values.model.tokenSecret }}
      {{- if .name }}
      - name: HF_TOKEN
        valueFrom:
          secretKeyRef:
            name: {{ .name }}
            key: {{ .key }}
      {{- end }}
      {{- end }}
      resources:
        {{- toYaml $values.frontend.resources | nindent 8 }}
      securityContext:
        {{- include "dynamo-model.containerSecurityContext" . | nindent 8 }}
      volumeMounts:
      - name: models
        mountPath: /models
    {{- end }}
    {{- if $values.model.check }}
    # A model that this vLLM cannot run stops here, with the reason as the container's termination
    # message, and not in vLLM's restarts. It has no GPU.
    - name: check
      image: {{ include "dynamo-model.image" .root }}
      imagePullPolicy: {{ $values.image.pullPolicy }}
      # -P: no module comes from the working directory.
      command: [python3, -P, -c]
      args:
      - |
        {{- .root.Files.Get "files/check-model.py" | nindent 8 }}
      - {{ printf "--model=%s" $dir | quote }}
      - {{ printf "--served-model-name=%s" (include "dynamo-model.servedName" .root) | quote }}
      {{- /* Those of Dynamo itself vLLM does not know. */}}
      {{- range $extraArgs }}
      {{- if not (hasPrefix "--dyn" .) }}
      - {{ . | quote }}
      {{- end }}
      {{- end }}
      resources:
        {{- toYaml $values.resources | nindent 8 }}
      securityContext:
        {{- include "dynamo-model.containerSecurityContext" . | nindent 8 }}
      volumeMounts:
      {{- include "dynamo-model.modelMount" .root | nindent 6 }}
    {{- end }}
    containers:
    - name: main
      image: {{ include "dynamo-model.image" .root }}
      imagePullPolicy: {{ $values.image.pullPolicy }}
      command: [python3, -m, dynamo.vllm]
      args:
      - {{ printf "--model=%s" $dir | quote }}
      - {{ printf "--served-model-name=%s" (include "dynamo-model.servedName" .root) | quote }}
      {{- if .role }}
      - --disaggregation-mode={{ .kind }}
      - '--kv-transfer-config={"kv_connector":"NixlConnector","kv_role":"{{ .role }}"}'
      {{- end }}
      - --tensor-parallel-size={{ int $values.gpu.count }}
      {{- if gt $nodes 1 }}
      - --pipeline-parallel-size={{ $nodes }}
      {{- end }}
      {{- if and (eq $values.router.mode "kv") (ne .kind "decode") }}
      # Without it the router does not know what the worker has in its cache.
      - '--kv-events-config={"publisher":"zmq","topic":"kv-events","endpoint":"tcp://*:20080","enable_kv_cache_events":true}'
      {{- end }}
      {{- if $values.weightLoading.streamer }}
      - --load-format=runai_streamer
      - {{ printf "--model-loader-extra-config=%s" (dict "concurrency" (int $values.weightLoading.concurrency) | toJson) | quote }}
      {{- end }}
      {{- range $extraArgs }}
      - {{ . | quote }}
      {{- end }}
      resources:
        {{- toYaml (merge (dict "claims" (list (dict "name" "gpu"))) $values.resources) | nindent 8 }}
      securityContext:
        {{- if $values.rdma.ipcLock }}
        allowPrivilegeEscalation: false
        capabilities:
          drop: [ALL]
          add: [IPC_LOCK]
        {{- else }}
        {{- include "dynamo-model.containerSecurityContext" . | nindent 8 }}
        {{- end }}
      volumeMounts:
      {{- include "dynamo-model.modelMount" .root | nindent 6 }}
{{- end }}

{{- /*
How many replicas the DynamoGraphDeployment is given of a kind of worker, called with the dict of dynamo-model.worker.
With a scaling adapter, Dynamo refuses any other number than the one that is there, in the upgrades that turn it on
and off too.
*/ -}}
{{- define "dynamo-model.replicas" -}}
{{- $root := .root -}}
{{- $kind := .kind -}}
{{- $want := int (index $root.Values $kind).replicas -}}
{{- if $root.Release.IsUpgrade -}}
{{- range dig "spec" "components" list (lookup "nvidia.com/v1beta1" "DynamoGraphDeployment" $root.Release.Namespace $root.Release.Name | default dict) -}}
{{- if and (eq .name $kind) (or $root.Values.autoscaling.enabled (hasKey . "scalingAdapter")) -}}
{{- $want = int (hasKey . "replicas" | ternary .replicas 1) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $want -}}
{{- end }}

{{- /*
How loaded the workers of a kind are, as PromQL, for their autoscaler, in the way of the app vllm: over 1, the
requests that wait for each worker in parts of waitingPerReplica; 0, when one worker less would do; 1 between them,
and while a worker is starting. Nothing when no worker has metrics: the autoscaler then leaves the number as it is.
A worker has vLLM's metrics from when it has loaded the model, and of one over several nodes the first node alone.
So as long as there are fewer with metrics than the autoscaler wants, one is starting, or its metrics are missing,
and none is added. One that waits for a GPU may still be taken away.
With a limit of time, what 95 of 100 callers waited in the last five minutes counts as the waiting requests do: over
the limit, by how many times. Prefill has the time to the first token, decode that between two tokens.
Called with a dict of ns, release, kind, waiting and seconds, the limit, 0 for none.
*/ -}}
{{- define "dynamo-model.load" -}}
{{- $m := printf "{namespace=%q,dynamo_graph=%q,dynamo_component_type=%q}" .ns .release .kind -}}
{{- $waiting := printf "sum(vllm:num_requests_waiting%s)" $m -}}
{{- $workers := printf "count(count by (pod) (vllm:num_requests_waiting%s))" $m -}}
{{- $metric := eq .kind "prefill" | ternary "time_to_first_token" "inter_token_latency" -}}
{{- $time := printf "histogram_quantile(0.95, sum by (le) (rate(dynamo_frontend_%s_seconds_bucket{namespace=%q,service=%q}[5m])))" $metric .ns .release -}}
{{- $there := printf "max({__name__=~\"kube_horizontalpodautoscaler_status_(current|desired)_replicas\",namespace=%q,horizontalpodautoscaler=%q})" .ns (printf "%s-%s" .release .kind) -}}
(
  ({{ $waiting }} / {{ $workers }} / {{ .waiting }}) > 1
  and {{ $workers }} >= {{ $there }}
  {{- if .seconds }}
  or
  ({{ $time }} / {{ .seconds }}) > 1
  and {{ $workers }} >= {{ $there }}
  {{- end }}
  or
  0 * (
    {{ $waiting }} == 0
    and sum(vllm:kv_cache_usage_perc{{ $m }}) <= 0.5 * ({{ $workers }} - 1)
    {{- if .seconds }}
    unless {{ $time }} > {{ .seconds }}
    {{- end }}
  )
  or
  0 * {{ $waiting }} + 1
)
{{- end }}

{{- /* Arguments, given as a list or as one string split at its spaces, as a JSON list. */ -}}
{{- define "dynamo-model.argList" -}}
{{- $list := . | default list -}}
{{- if kindIs "string" $list -}}
{{- $list = regexSplit "\\s+" (trim $list) -1 | compact -}}
{{- end -}}
{{- $out := list -}}
{{- range $list -}}
{{- $out = append $out (toString .) -}}
{{- end -}}
{{- toJson $out -}}
{{- end }}
