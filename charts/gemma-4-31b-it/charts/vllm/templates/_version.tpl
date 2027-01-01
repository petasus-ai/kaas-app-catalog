{{- /*
One version of the app: a Deployment and what belongs to it alone. Most apps have one, in the slot a. Called with
a dict of Values (with the profile's in it), Release, Chart, Files, Capabilities, and
  Slot      a or b
  Replicas  the number of pods it is written with
  Several   whether more than one pod may run, so that they need a shared volume
  OneByOne  whether an upgrade changes one pod at a time
  Marked    whether the Deployment says its slot, for the controller that sets the number of pods
  Models    the ids of the models on its claim, for the one version that makes the claim
  First     whether its model is downloaded before it gets a pod, and so a GPU
*/ -}}
{{- define "vllm.version" -}}
{{- $name := include "vllm.fullname" . }}
{{- $gpu := .Values.gpu }}
{{- if not (has .Values.model.kind (list "chat" "embedding")) }}
{{- fail (printf "model.kind is chat or embedding, not %v" .Values.model.kind) }}
{{- end }}
{{- if not (has $gpu.request (list "dra" "extended" "none")) }}
{{- fail (printf "gpu.request is dra, extended or none, not %s" $gpu.request) }}
{{- end }}
{{- if and (ne $gpu.request "none") (lt (int $gpu.count) 1) }}
{{- fail "gpu.count is 1 or more" }}
{{- end }}
{{- if lt (int .Values.drainSeconds) 0 }}
{{- fail "drainSeconds is 0 or more" }}
{{- end }}
{{- if not (has .Values.healthPath (list "/health_generate" "/health")) }}
{{- fail (printf "healthPath is /health_generate or /health, not %v" .Values.healthPath) }}
{{- end }}
{{- $dir := printf "/models/%s" (include "vllm.modelDir" .) }}
{{- if .Values.model.image }}
{{- $dir = printf "/image/%s" (trimPrefix "/" .Values.model.imagePath) }}
{{- end }}
{{- $download := and .Values.model.download (not .Values.model.image) }}
{{- $s3 := and $download .Values.model.s3.uri }}
{{- if and $s3 (not (regexMatch "^s3://[a-z0-9][a-z0-9.-]{1,61}[a-z0-9](/[^/$]+)*/?$" $s3)) }}
{{- fail (printf "model.s3.uri is s3://<bucket>/<folder>, not %s" $s3) }}
{{- end }}
{{- /*
With the model's own code, vLLM gets the directory /approved. The volume may hold files of another source
under the same name, and any app of the project may write there: only the weights come from it.
*/ -}}
{{- $trust := .Values.model.trustRemoteCode }}
{{- if $trust }}
{{- if .Values.model.image }}
{{- if not (regexMatch "@sha256:[0-9a-f]{64}$" .Values.model.image) }}
{{- fail "with model.trustRemoteCode, model.image has a digest (@sha256:...): a tag may be another image tomorrow" }}
{{- end }}
{{- else if not $download }}
{{- fail "model.trustRemoteCode is for a model of Hugging Face or of an image: the files of a volume can change" }}
{{- else if $s3 }}
{{- fail "model.trustRemoteCode is for a model of Hugging Face or of an image, not for one of S3" }}
{{- else if not (regexMatch "^[0-9a-f]{40}$" (toString .Values.model.revision)) }}
{{- fail "with model.trustRemoteCode, model.revision is a whole commit of 40 digits: a branch may be other code tomorrow" }}
{{- else }}
{{- $dir = printf "/approved/%s" .Values.model.id }}
{{- end }}
{{- if not .Values.networkPolicy.enabled }}
{{- fail "with model.trustRemoteCode, networkPolicy.enabled stays on" }}
{{- end }}
{{- if or .Values.adapters.list .Values.speculativeConfig }}
{{- fail "model.trustRemoteCode is without adapters and speculativeConfig: the approval is of the model's code alone" }}
{{- end }}
{{- end }}
{{- /* What vllm serve is given, and the check before it. */ -}}
{{- $serveArgs := list $dir (printf "--served-model-name=%s" (include "vllm.servedName" .)) "--host=0.0.0.0" "--port=8000" (printf "--shutdown-timeout=%d" (int .Values.drainSeconds)) "--middleware=petasus_draining.Refuse" }}
{{- if ne $gpu.request "none" }}
{{- $serveArgs = append $serveArgs (printf "--tensor-parallel-size=%d" (int $gpu.count)) }}
{{- end }}
{{- $serveArgs = append $serveArgs (printf "--max-model-len=%s" (include "vllm.arg" .Values.maxModelLen)) }}
{{- $serveArgs = concat $serveArgs (include "vllm.engineArgs" . | fromJsonArray) }}
{{- if $trust }}
{{- $serveArgs = append $serveArgs "--trust-remote-code" }}
{{- end }}
{{- with .Values.model.tokenizer }}
{{- if not (regexMatch "^[A-Za-z0-9_-][A-Za-z0-9._-]*(/[A-Za-z0-9_-][A-Za-z0-9._-]*)*$" (toString .)) }}
{{- fail (printf "model.tokenizer is a directory of the model's files, such as tokenizer-compat, not %v" .) }}
{{- end }}
{{- $serveArgs = append $serveArgs (printf "--tokenizer=%s/%s" $dir .) }}
{{- end }}
{{- $serveArgs = concat $serveArgs (include "vllm.argList" .Values.extraArgs | fromJsonArray) (include "vllm.pictureArgs" . | fromJsonArray) }}
{{- /* The checks before vLLM starts have no server of AI storage, and do not ask for one. */ -}}
{{- $checkArgs := list }}
{{- range $serveArgs }}
{{- if not (hasPrefix "--kv-transfer-config=" .) }}
{{- $checkArgs = append $checkArgs . }}
{{- end }}
{{- end }}
{{- $storage := .Values.kvOffload.storage.enabled }}
{{- $approved := and $trust $download }}
{{- $claim := include "vllm.claimName" . }}
{{- $adapters := .Values.adapters }}
{{- if $adapters.list }}
{{- $names := list (include "vllm.servedName" .) }}
{{- range $adapters.list }}
{{- if has .name $names }}
{{- fail (printf "adapters.list: the name %s is taken by the model or another adapter" .name) }}
{{- end }}
{{- $names = append $names .name }}
{{- end }}
{{- if and .Values.model.image (not $adapters.claim) }}
{{- fail "adapters.list with model.image needs adapters.claim, a volume with the adapters" }}
{{- end }}
{{- end }}
{{- /* Live, the pod is the same with any list, also with none. */ -}}
{{- $live := $adapters.live }}
{{- if and $live (or $trust .Values.speculativeConfig) }}
{{- fail "adapters.live is without model.trustRemoteCode and speculativeConfig" }}
{{- end }}
{{- $lora := or $adapters.list $live }}
{{- $adapterRoot := empty $adapters.claim | ternary "/models" "/adapters" }}
{{- /* Several pods read the volumes at once, on nodes of their own. */ -}}
{{- if .Several }}
{{- $claims := list }}
{{- if not .Values.model.image }}
{{- if and (not .Values.persistence.existingClaim) (not .Values.persistence.sharedStorageClass) }}
{{- fail (printf "more than one pod needs a volume that several nodes mount, and the one of this app is for one node: set persistence.sharedStorageClass to a storage class with ReadWriteMany. The model is then downloaded to a new volume, and the volume %s of an app that runs already stays until you delete it. Or give the model as an image (model.image)" $claim) }}
{{- end }}
{{- if and .Values.persistence.existingClaim $download (not .Values.persistence.perRevision) }}
{{- fail "more than one pod with persistence.existingClaim needs persistence.perRevision, so that a pod with the old values can start while others change" }}
{{- end }}
{{- $claims = append $claims $claim }}
{{- end }}
{{- if and $lora $adapters.claim }}
{{- $claims = append $claims $adapters.claim }}
{{- end }}
{{- range $claims }}
{{- $modes := dig "spec" "accessModes" list (lookup "v1" "PersistentVolumeClaim" $.Release.Namespace . | default dict) }}
{{- if and $modes (not (or (has "ReadWriteMany" $modes) (has "ReadOnlyMany" $modes))) }}
{{- fail (printf "more than one pod needs a volume that several nodes mount, and the volume %s is %s. That cannot be changed: take another one" . (join ", " $modes)) }}
{{- end }}
{{- end }}
{{- end }}
{{- /* Without rights to read the classes, or without a cluster, the list is empty. A pod that names none that is there would not be made, after the old one is gone. */ -}}
{{- with .Values.priorityClassName }}
{{- $classes := list }}
{{- range (lookup "scheduling.k8s.io/v1" "PriorityClass" "" "" | default dict).items }}
{{- $classes = append $classes .metadata.name }}
{{- end }}
{{- if and $classes (not (has . $classes)) }}
{{- fail (printf "the cluster has no PriorityClass %s (priorityClassName)" .) }}
{{- end }}
{{- end }}
{{- $offload := include "vllm.offloadGiB" . | int64 }}
{{- $keySecret := include "vllm.keySecret" . }}
{{- if .Models }}
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: {{ include "vllm.claimName" . }}
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "vllm.labels" . | nindent 4 }}
  annotations:
    helm.sh/resource-policy: keep
    models.petasus.io/models: {{ include "vllm.modelsOnClaim" (list . .Models) | quote }}
spec:
  {{- if .Values.persistence.sharedStorageClass }}
  accessModes: [ReadWriteMany]
  storageClassName: {{ .Values.persistence.sharedStorageClass }}
  {{- else }}
  accessModes: [ReadWriteOnce]
  {{- with .Values.persistence.storageClass }}
  storageClassName: {{ . }}
  {{- end }}
  {{- end }}
  resources:
    requests:
      storage: {{ include "vllm.volumeSize" . }}
{{- end }}
{{- if eq $gpu.request "dra" }}
---
apiVersion: resource.k8s.io/v1
kind: ResourceClaimTemplate
metadata:
  name: {{ include "vllm.claimTemplateName" . }}
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "vllm.labels" . | nindent 4 }}
spec:
  metadata:
    labels:
      {{- include "vllm.selectorLabels" . | nindent 6 }}
  spec:
    {{- include "vllm.claimSpec" . | nindent 4 }}
{{- end }}
{{- if .Values.networkPolicy.enabled }}
{{- $from := list }}
{{- if .Values.networkPolicy.sameProject }}
{{- $from = append $from (dict "podSelector" dict) }}
{{- end }}
{{- if .Values.metrics.enabled }}
{{- $from = append $from (include "vllm.peer" (list .Values.metrics.prometheusProject "prometheus") | fromYaml) }}
{{- end }}
{{- if .Values.gateway.register }}
{{- $from = append $from (include "vllm.peer" (list .Values.gateway.project "litellm") | fromYaml) }}
{{- /* Only the platform runs pods there: the one that registers models is among them. */}}
{{- $from = append $from (include "vllm.peer" (list "petasus-system" "") | fromYaml) }}
{{- end }}
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: {{ $name }}
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "vllm.labels" . | nindent 4 }}
spec:
  podSelector:
    matchLabels:
      {{- include "vllm.selectorLabels" . | nindent 6 }}
  policyTypes: [Ingress]
  {{- /* A rule without peers would let everyone in: with nobody to let in, there is no rule. */}}
  {{- if $from }}
  ingress:
  - from:
      {{- toYaml $from | nindent 6 }}
    ports:
    - port: http
  {{- else }}
  ingress: []
  {{- end }}
{{- end }}
{{- if .Several }}
---
# Maintenance of nodes takes one pod at a time too.
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: {{ $name }}
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "vllm.labels" . | nindent 4 }}
spec:
  maxUnavailable: 1
  selector:
    matchLabels:
      {{- include "vllm.selectorLabels" . | nindent 6 }}
{{- end }}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ $name }}
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "vllm.labels" . | nindent 4 }}
    {{- if .Marked }}
    models.petasus.io/version-slot: {{ .Slot }}
    {{- end }}
    {{- if .First }}
  annotations:
    # What moves the requests gives it pods when this Job is done.
    models.petasus.io/download-job: {{ include "vllm.downloadJob" . }}
    {{- end }}
spec:
  replicas: {{ .Replicas }}
  strategy:
    {{- if .OneByOne }}
    # A new pod beside the old ones would wait for GPUs that they hold, so one goes first. The next goes
    # when the new one is ready.
    type: RollingUpdate
    rollingUpdate:
      maxSurge: 0
      maxUnavailable: 1
    {{- else }}
    # The old pod goes first: a new one beside it would wait for GPUs the old one holds.
    type: Recreate
    {{- end }}
  # A first start pulls the image, downloads the model and loads it. After the default 10 minutes
  # Kubernetes would call that a failure.
  progressDeadlineSeconds: 14400
  selector:
    matchLabels:
      {{- include "vllm.selectorLabels" . | nindent 6 }}
  template:
    metadata:
      labels:
        {{- include "vllm.selectorLabels" . | nindent 8 }}
      annotations:
        checksum/files: {{ .Files.Get "files/petasus_draining.py" | sha256sum }}
        {{- if $live }}
        checksum/adapter-files: {{ printf "%s%s" (.Files.Get "files/petasus_adapters.py") (.Files.Get "files/check-adapters.py") | sha256sum }}
        {{- end }}
        {{- if $storage }}
        checksum/storage-files: {{ printf "%s%s" (.Files.Get "files/petasus_lmcache.py") (.Files.Get "files/petasus_lmcache_start.py") | sha256sum }}
        {{- end }}
    spec:
      # For the answers, for the 5 seconds before vLLM hears of it, and for the engine to end.
      terminationGracePeriodSeconds: {{ add (int .Values.drainSeconds) 70 }}
      # The containers' programs are then not the process 1, which does not hear that it has to go
      # while it downloads or starts, and would stay for all of that time.
      shareProcessNamespace: true
      automountServiceAccountToken: false
      # Kubernetes' variables for a Service named vllm include VLLM_PORT, which vLLM reads as its
      # own setting.
      enableServiceLinks: false
      # The image's user vllm, in group 0 as the image has it.
      securityContext:
        runAsNonRoot: true
        runAsUser: 2000
        runAsGroup: 0
        fsGroup: 2000
        # A model has large files: change their group only when the volume's top has another.
        fsGroupChangePolicy: OnRootMismatch
        seccompProfile:
          type: RuntimeDefault
      {{- with .PriorityClass }}
      priorityClassName: {{ . }}
      {{- end }}
      {{- with .Values.imagePullSecrets }}
      imagePullSecrets:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      {{- with .Values.nodeSelector }}
      nodeSelector:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      {{- with .Values.tolerations }}
      tolerations:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      {{- if eq $gpu.request "dra" }}
      resourceClaims:
      - name: gpu
        resourceClaimTemplateName: {{ include "vllm.claimTemplateName" . }}
      {{- end }}
      {{- if or $download .Values.model.check $lora }}
      initContainers:
      {{- end }}
      {{- if $download }}
      {{- include "vllm.download" (list . $approved) | nindent 6 }}
      {{- end }}
      {{- if .Values.model.check }}
      # A model that this vLLM cannot run stops here, with the reason as the container's termination
      # message, and not in vLLM's restarts. It has no GPU, and none of its memory is taken yet.
      - name: check
        image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
        imagePullPolicy: {{ .Values.image.pullPolicy }}
        # -P: no module comes from the working directory.
        command: [python3, -P, -c]
        args:
        - |
          {{- .Files.Get "files/check-model.py" | nindent 10 }}
        {{- range $checkArgs }}
        - {{ . | quote }}
        {{- end }}
        env:
        {{- include "vllm.engineEnv" . | nindent 8 }}
        resources:
          {{- toYaml .Values.resources | nindent 10 }}
        securityContext:
          {{- include "vllm.containerSecurityContext" . | nindent 10 }}
        volumeMounts:
        - name: models
          mountPath: {{ empty .Values.model.image | ternary "/models" "/image" }}
          readOnly: true
        {{- if $approved }}
        - name: approved
          mountPath: /approved
          readOnly: true
        {{- end }}
        - name: home
          mountPath: /home/vllm
      {{- end }}
      {{- if $lora }}
      # Leaves out the adapters that would keep vLLM from starting. Its termination message says which.
      - name: adapters
        image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
        imagePullPolicy: {{ .Values.image.pullPolicy }}
        command: [python3, -P, -c]
        args:
        - |
          {{- .Files.Get "files/check-adapters.py" | nindent 10 }}
        {{- range $checkArgs }}
        - {{ . | quote }}
        {{- end }}
        env:
        {{- if $live }}
        - name: ADAPTER_LIST
          value: /petasus-adapters/adapters.json
        {{- else }}
        - name: ADAPTERS
          value: {{ toJson $adapters.list | quote }}
        {{- end }}
        - name: ADAPTER_ROOT
          value: {{ $adapterRoot }}
        - name: ADAPTER_ARGS
          value: /home/vllm/adapters.args
        - name: ADAPTER_MAX_RANK
          value: {{ int $adapters.maxRank | quote }}
        - name: ADAPTER_MAX_LORAS
          value: {{ int $adapters.maxLoras | quote }}
        - name: MODEL_ID
          value: {{ .Values.model.id | quote }}
        {{- include "vllm.engineEnv" . | nindent 8 }}
        resources:
          {{- toYaml .Values.resources | nindent 10 }}
        securityContext:
          {{- include "vllm.containerSecurityContext" . | nindent 10 }}
        volumeMounts:
        - name: models
          mountPath: {{ empty .Values.model.image | ternary "/models" "/image" }}
          readOnly: true
        {{- if $adapters.claim }}
        - name: adapters
          mountPath: /adapters
          readOnly: true
        {{- end }}
        {{- if $live }}
        - name: adapter-list
          mountPath: /petasus-adapters
          readOnly: true
        {{- end }}
        - name: home
          mountPath: /home/vllm
      {{- end }}
      containers:
      {{- if $live }}
      # Has vLLM take the adapters that come into the list, and let go those that leave it (files/petasus_adapters.py).
      - name: adapters-live
        image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
        imagePullPolicy: {{ .Values.image.pullPolicy }}
        command: [python3, -P, /petasus/petasus_adapters.py]
        args:
        - {{ index $serveArgs 0 | quote }}
        env:
        - name: VLLM_API_KEY
          valueFrom:
            secretKeyRef:
              name: {{ $keySecret }}
              key: api-key
        - name: PYTHONPATH
          value: /petasus
        - name: ADAPTER_LIST
          value: /petasus-adapters/adapters.json
        - name: ADAPTER_ARGS
          value: /home/vllm/adapters.args
        - name: ADAPTER_ROOT
          value: {{ $adapterRoot }}
        - name: ADAPTER_MAX_RANK
          value: {{ int $adapters.maxRank | quote }}
        - name: MODEL_ID
          value: {{ .Values.model.id | quote }}
        resources:
          requests: {cpu: 50m, memory: 128Mi}
          limits: {memory: 1Gi}
        securityContext:
          {{- include "vllm.containerSecurityContext" . | nindent 10 }}
        volumeMounts:
        - name: models
          mountPath: {{ empty .Values.model.image | ternary "/models" "/image" }}
          readOnly: true
        {{- if $adapters.claim }}
        - name: adapters
          mountPath: /adapters
          readOnly: true
        {{- end }}
        - name: adapter-list
          mountPath: /petasus-adapters
          readOnly: true
        - name: files
          mountPath: /petasus
          readOnly: true
        - name: home
          mountPath: /home/vllm
      {{- end }}
      - name: vllm
        image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
        imagePullPolicy: {{ .Values.image.pullPolicy }}
        {{- if $lora }}
        # With the adapters that have passed the check before.
        command: [sh, -euc]
        args:
        - exec {{ $storage | ternary "python3 -P /petasus/petasus_lmcache_start.py" "vllm serve" }} "$@" $(cat /home/vllm/adapters.args)
        - vllm
        {{- else if $storage }}
        # It starts vllm serve, without the AI storage when its server is not there.
        command: [python3, -P, /petasus/petasus_lmcache_start.py]
        args:
        {{- else }}
        command: [vllm, serve]
        args:
        {{- end }}
        {{- range $serveArgs }}
        - {{ . | quote }}
        {{- end }}
        env:
        - name: VLLM_API_KEY
          valueFrom:
            secretKeyRef:
              name: {{ $keySecret }}
              key: api-key
        - name: PYTHONPATH
          value: /petasus
        {{- if $live }}
        # vLLM's addresses to load and unload an adapter. The middleware lets only the pod itself to them.
        - name: VLLM_ALLOW_RUNTIME_LORA_UPDATING
          value: "True"
        {{- end }}
        {{- with include "vllm.storageEnv" . }}
        {{- . | nindent 8 }}
        {{- end }}
        {{- include "vllm.engineEnv" . | nindent 8 }}
        ports:
        - name: http
          containerPort: 8000
        # Requests still come here for a moment after the pod has to go. A gateway that asks for the pods by
        # name keeps the addresses the longest: 30 seconds in the cluster's DNS, and 5 of its own.
        lifecycle:
          preStop:
            sleep:
              seconds: 40
        # vLLM says after 20 seconds that its engine does not answer. A busy one answers between two
        # steps, and does no work for it. An engine that hangs ends no answers: it has 30 seconds to
        # go, and not those of drainSeconds.
        startupProbe:
          httpGet:
            path: {{ .Values.healthPath }}
            port: http
          periodSeconds: 10
          timeoutSeconds: 25
          failureThreshold: {{ mul (int .Values.startupMinutes) 6 }}
          terminationGracePeriodSeconds: 30
        readinessProbe:
          httpGet:
            path: {{ .Values.healthPath }}
            port: http
          periodSeconds: 10
          timeoutSeconds: 25
        livenessProbe:
          httpGet:
            path: {{ .Values.healthPath }}
            port: http
          periodSeconds: 20
          timeoutSeconds: 25
          failureThreshold: 6
          terminationGracePeriodSeconds: 30
        {{- $resources := deepCopy .Values.resources }}
        {{- if $offload }}
        {{- /* The KV cache is in /dev/shm, which counts as the container's memory. */ -}}
        {{- range $kind := list "requests" "limits" }}
        {{- with dig $kind "memory" "" $resources }}
        {{- $_ := set (index $resources $kind) "memory" (printf "%dGi" (add (include "vllm.gib" (list (printf "resources.%s.memory" $kind) .) | int64) $offload)) }}
        {{- end }}
        {{- end }}
        {{- end }}
        {{- if eq $gpu.request "dra" }}
        {{- $_ := set $resources "claims" (list (dict "name" "gpu" "request" "vllm")) }}
        {{- else if eq $gpu.request "extended" }}
        {{- $_ := set $resources "limits" (merge (dict $gpu.resourceName (int $gpu.count)) ($resources.limits | default dict)) }}
        {{- end }}
        resources:
          {{- toYaml $resources | nindent 10 }}
        securityContext:
          {{- include "vllm.containerSecurityContext" . | nindent 10 }}
        volumeMounts:
        - name: models
          mountPath: {{ empty .Values.model.image | ternary "/models" "/image" }}
          readOnly: true
        {{- if $approved }}
        - name: approved
          mountPath: /approved
          readOnly: true
        {{- end }}
        {{- if and $lora $adapters.claim }}
        - name: adapters
          mountPath: /adapters
          readOnly: true
        {{- end }}
        - name: home
          mountPath: /home/vllm
        - name: shm
          mountPath: /dev/shm
        - name: files
          mountPath: /petasus
          readOnly: true
      volumes:
      - name: models
        {{- if .Values.model.image }}
        image:
          reference: {{ .Values.model.image | quote }}
          pullPolicy: IfNotPresent
        {{- else }}
        persistentVolumeClaim:
          claimName: {{ include "vllm.claimName" . }}
        {{- end }}
      {{- if $live }}
      - name: adapter-list
        configMap:
          name: {{ include "vllm.fullname" . }}-adapters
      {{- end }}
      {{- if and $lora $adapters.claim }}
      - name: adapters
        persistentVolumeClaim:
          claimName: {{ $adapters.claim }}
          readOnly: true
      {{- end }}
      {{- if $approved }}
      # The approved code and settings of the model, for the life of the pod.
      - name: approved
        emptyDir:
          sizeLimit: 4Gi
      {{- end }}
      # Its caches, such as the compiled model's.
      - name: home
        emptyDir: {}
      - name: files
        configMap:
          name: {{ .Release.Name }}-files
      - name: shm
        emptyDir:
          medium: Memory
          {{- if $offload }}
          sizeLimit: {{ add (include "vllm.gib" (list "shmSize" .Values.shmSize) | int64) $offload }}Gi
          {{- else }}
          sizeLimit: {{ .Values.shmSize }}
          {{- end }}
{{- end }}

{{- /*
The container that downloads the model to its volume, if the volume does not have it. Called with a list of the
context of a version and whether the model's own code goes to /approved too.
*/ -}}
{{- define "vllm.download" -}}
{{- $approved := index . 1 }}
{{- $ctx := index . 0 }}
{{- with $ctx }}
{{- $dir := printf "/models/%s" (include "vllm.modelDir" .) }}
{{- if .Values.model.s3.uri }}
# The file .downloaded says which folder and revision the directory holds, whole: with it the pod starts
# without the storage. A download cut short goes on with the files that are not there yet.
- name: download
  image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
  imagePullPolicy: {{ .Values.image.pullPolicy }}
  # -P: no module comes from the working directory.
  command: [python3, -P, -c]
  args:
  - |
    {{- .Files.Get "files/download-s3.py" | nindent 4 }}
  - {{ $dir | quote }}
  {{- if include "vllm.perRevision" . }}
  - --lock
  {{- end }}
  {{- range .Values.model.exclude }}
  - {{ printf "--exclude=%s" . | quote }}
  {{- end }}
  env:
  - name: HOME
    value: /home/vllm
  {{- with .Values.model.s3 }}
  - name: MODEL_S3_URI
    value: {{ .uri | quote }}
  - name: MODEL_REVISION
    value: {{ $ctx.Values.model.revision | quote }}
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
    {{- toYaml .Values.resources | nindent 4 }}
  securityContext:
    {{- include "vllm.containerSecurityContext" . | nindent 4 }}
  volumeMounts:
  - name: models
    mountPath: /models
  - name: home
    mountPath: /home/vllm
{{- else }}
# The file .downloaded says which model and revision the directory holds, whole: with it the
# pod starts without Hugging Face. A download cut short goes on where it stopped.
- name: download
  image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
  imagePullPolicy: {{ .Values.image.pullPolicy }}
  command: [sh, -euc]
  args:
  - |
    {{- if include "vllm.perRevision" . }}
    dir="/models/$MODEL_ID@$MODEL_REVISION"
    want="$MODEL_ID@$MODEL_REVISION"
    # One pod downloads, and the others wait. The lock goes with the pod that has it.
    mkdir -p "$dir"
    exec 9>"$dir.lock"
    if ! flock -n 9; then
      echo "waiting for the pod that downloads $want"
      flock 9 || echo "the volume has no locks: going on without"
    fi
    {{- else }}
    dir="/models/$MODEL_ID"
    want="$MODEL_ID@$MODEL_REVISION"
    {{- end }}
    {{- if $approved }}
    if [ "$(cat "$dir/.downloaded" 2>/dev/null)" != "$want" ]; then
      rm -f "$dir/.downloaded"
      {{- if .Values.model.progress }}
      {{- include "vllm.downloadProgress" . | nindent 4 }}
      {{- end }}
      hf download "$MODEL_ID" --revision "$MODEL_REVISION" --local-dir "$dir" "$@"
      echo "$want" > "$dir/.downloaded"
    fi
    # The model's code and settings, anew from its source, beside the weights of the volume.
    rm -rf "/approved/$MODEL_ID"
    hf download "$MODEL_ID" --revision "$MODEL_REVISION" --local-dir "/approved/$MODEL_ID" "$@" "--exclude=*.safetensors"
    cd "$dir"
    find . -name .cache -prune -o -name '*.safetensors' -print | while read -r file; do
      mkdir -p "$(dirname "/approved/$MODEL_ID/$file")"
      ln -sf "$dir/$file" "/approved/$MODEL_ID/$file"
    done
    {{- else }}
    if [ "$(cat "$dir/.downloaded" 2>/dev/null)" = "$want" ]; then
      echo "$want is on the volume"
      exit 0
    fi
    rm -f "$dir/.downloaded"
    {{- if .Values.model.progress }}
    {{- include "vllm.downloadProgress" . | nindent 4 }}
    {{- end }}
    hf download "$MODEL_ID" --revision "$MODEL_REVISION" --local-dir "$dir" "$@"
    echo "$want" > "$dir/.downloaded"
    {{- end }}
  - download
  {{- range .Values.model.exclude }}
  - {{ printf "--exclude=%s" . | quote }}
  {{- end }}
  env:
  - name: MODEL_ID
    value: {{ .Values.model.id | quote }}
  - name: MODEL_REVISION
    value: {{ .Values.model.revision | default "main" | quote }}
  - name: HOME
    value: /home/vllm
  - name: HF_HUB_DISABLE_TELEMETRY
    value: "1"
  {{- with .Values.model.endpoint }}
  - name: HF_ENDPOINT
    value: {{ . | quote }}
  {{- end }}
  {{- with .Values.model.proxy }}
  - name: HTTPS_PROXY
    value: {{ . | quote }}
  - name: HTTP_PROXY
    value: {{ . | quote }}
  - name: NO_PROXY
    value: localhost,127.0.0.1,.svc,.svc.cluster.local,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16
  {{- end }}
  {{- with .Values.model.tokenSecret }}
  {{- if .name }}
  - name: HF_TOKEN
    valueFrom:
      secretKeyRef:
        name: {{ .name }}
        key: {{ .key }}
  {{- end }}
  {{- end }}
  resources:
    {{- toYaml .Values.resources | nindent 4 }}
  securityContext:
    {{- include "vllm.containerSecurityContext" . | nindent 4 }}
  volumeMounts:
  - name: models
    mountPath: /models
  {{- if $approved }}
  - name: approved
    mountPath: /approved
  {{- end }}
  - name: home
    mountPath: /home/vllm
{{- end }}
{{- end }}
{{- end }}

{{- /* The name of a version's Job that downloads the model. Another image, model or revision is another Job. */ -}}
{{- define "vllm.downloadJob" -}}
{{- printf "%s-download-%s" (include "vllm.fullname" . | trunc 44 | trimSuffix "-") (include "vllm.download" (list . false) | sha256sum | trunc 8) -}}
{{- end }}

{{- /*
Downloads the model of a version without a GPU, before the version gets a pod. Only to a volume that several nodes
mount: a volume for one node would be made where this pod runs, which may be a node without a GPU.
*/ -}}
{{- define "vllm.downloadFirst" -}}
---
apiVersion: batch/v1
kind: Job
metadata:
  name: {{ include "vllm.downloadJob" . }}
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "vllm.otherLabels" (list . (printf "%s-download" .Chart.Name)) | nindent 4 }}
spec:
  # A download cut short goes on where it stopped.
  backoffLimit: 6
  template:
    metadata:
      labels:
        app.kubernetes.io/name: {{ .Chart.Name }}-download
        app.kubernetes.io/instance: {{ .Release.Name }}
    spec:
      restartPolicy: OnFailure
      {{- include "vllm.sidePod" . | nindent 6 }}
      containers:
      {{- include "vllm.download" (list . false) | nindent 6 }}
      volumes:
      - name: models
        persistentVolumeClaim:
          claimName: {{ include "vllm.claimName" . }}
      - name: home
        emptyDir: {}
{{ end }}

{{- /* What the pods beside the model's own have in common with it. */ -}}
{{- define "vllm.sidePod" -}}
shareProcessNamespace: true
automountServiceAccountToken: false
enableServiceLinks: false
securityContext:
  runAsNonRoot: true
  runAsUser: 2000
  runAsGroup: 0
  fsGroup: 2000
  fsGroupChangePolicy: OnRootMismatch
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

{{- /*
Keeps the images of the versions on every node with GPUs, so that a new pod does not wait for them: the engine's, and
the model's where it is one. Its pods do nothing, and a node keeps the images that a pod of it has. Called with a list
of the app's context and the versions.
*/ -}}
{{- define "vllm.prefetch" -}}
{{- $running := index . 1 }}
{{- with index . 0 }}
---
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: {{ .Release.Name }}-prefetch
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "vllm.otherLabels" (list . (printf "%s-prefetch" .Chart.Name)) | nindent 4 }}
spec:
  selector:
    matchLabels:
      app.kubernetes.io/name: {{ .Chart.Name }}-prefetch
      app.kubernetes.io/instance: {{ .Release.Name }}
  updateStrategy:
    rollingUpdate:
      # Large images: as many nodes at once as the registry bears.
      maxUnavailable: {{ int .Values.prefetch.nodesAtOnce }}
  template:
    metadata:
      labels:
        app.kubernetes.io/name: {{ .Chart.Name }}-prefetch
        app.kubernetes.io/instance: {{ .Release.Name }}
    spec:
      terminationGracePeriodSeconds: 1
      {{- include "vllm.sidePod" . | nindent 6 }}
      {{- if not .Values.nodeSelector }}
      # The label is of NVIDIA's GPU feature discovery, which the platform's GPU Operator brings.
      nodeSelector:
        nvidia.com/gpu.present: "true"
      {{- end }}
      containers:
      {{- range $running }}
      - name: {{ .Slot }}
        image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
        imagePullPolicy: {{ .Values.image.pullPolicy }}
        command: [sleep, infinity]
        resources:
          requests:
            cpu: 1m
            memory: 8Mi
          limits:
            memory: 32Mi
        securityContext:
          {{- include "vllm.containerSecurityContext" . | nindent 10 }}
        {{- if .Values.model.image }}
        volumeMounts:
        - name: model-{{ .Slot }}
          mountPath: /image
          readOnly: true
        {{- end }}
      {{- end }}
      {{- $volumes := list }}
      {{- range $running }}
      {{- if .Values.model.image }}
      {{- $volumes = append $volumes (dict "name" (printf "model-%s" .Slot) "image" (dict "reference" .Values.model.image "pullPolicy" "IfNotPresent")) }}
      {{- end }}
      {{- end }}
      {{- with $volumes }}
      volumes:
        {{- toYaml . | nindent 8 }}
      {{- end }}
{{- end }}
{{ end }}

{{- /*
The script beside the download that says how far it is, from the shell's standard input: the arguments are the
download's own.
*/ -}}
{{- define "vllm.downloadProgress" -}}
python3 -P - "$dir" "$@" <<'PROGRESS' &
{{ .Files.Get "files/download-progress.py" | trim }}
PROGRESS
{{- end }}
