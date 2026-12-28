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
A kind of worker, one component of the DynamoGraphDeployment. It takes a dict: root, kind (prefill or
decode) and role, its end of the transfer from one to the other.
*/ -}}
{{- define "dynamo-model.worker" -}}
{{- $values := .root.Values }}
{{- $dir := printf "/models/%s" $values.model.id }}
{{- if $values.model.image }}
{{- $dir = printf "/image/%s" (trimPrefix "/" $values.model.imagePath) }}
{{- end }}
{{- $extraArgs := $values.extraArgs }}
{{- if kindIs "string" $extraArgs }}
{{- $extraArgs = regexSplit "\\s+" (trim $extraArgs) -1 | compact }}
{{- end -}}
name: {{ .kind }}
type: {{ .kind }}
replicas: {{ int (index $values .kind).replicas }}
sharedMemorySize: {{ $values.shmSize }}
podTemplate:
  spec:
    {{- include "dynamo-model.podSpec" .root | nindent 4 }}
    resourceClaims:
    - name: gpu
      resourceClaimTemplateName: {{ include "dynamo-model.claimTemplateName" .root }}
    {{- if not $values.model.image }}
    initContainers:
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
    containers:
    - name: main
      image: {{ include "dynamo-model.image" .root }}
      imagePullPolicy: {{ $values.image.pullPolicy }}
      command: [python3, -m, dynamo.vllm]
      args:
      - {{ printf "--model=%s" $dir | quote }}
      - {{ printf "--served-model-name=%s" $values.model.id | quote }}
      - --disaggregation-mode={{ .kind }}
      - '--kv-transfer-config={"kv_connector":"NixlConnector","kv_role":"{{ .role }}"}'
      - --tensor-parallel-size={{ int $values.gpu.count }}
      {{- range $extraArgs }}
      - {{ . | quote }}
      {{- end }}
      resources:
        {{- toYaml (merge (dict "claims" (list (dict "name" "gpu"))) $values.resources) | nindent 8 }}
      securityContext:
        {{- include "dynamo-model.containerSecurityContext" . | nindent 8 }}
      volumeMounts:
      {{- include "dynamo-model.modelMount" .root | nindent 6 }}
{{- end }}
