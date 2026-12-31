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
{{- printf "%s-models%s" .Release.Name (empty $shared | ternary "" (printf "-%s" $shared)) -}}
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
replicas: {{ int (index $values .kind).replicas }}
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
    {{- if or (not $values.model.image) $values.model.check }}
    initContainers:
    {{- end }}
    {{- if not $values.model.image }}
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
      - {{ printf "--served-model-name=%s" $values.model.id | quote }}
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
      - {{ printf "--served-model-name=%s" $values.model.id | quote }}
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
