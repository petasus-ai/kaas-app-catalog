{{- /* The kinds of workers of the topology, as a JSON list. */ -}}
{{- define "dynamo-model.kinds" -}}
{{- eq .Values.topology "aggregated" | ternary (list "worker") (list "prefill" "decode") | toJson -}}
{{- end }}

{{- /*
What does not work together, or works and ends in silence later. The platform says the same before an install.
*/ -}}
{{- define "dynamo-model.refuse" -}}
{{- $v := .Values -}}
{{- $split := eq $v.topology "disaggregated" -}}
{{- $nodes := int $v.multinode.nodeCount -}}
{{- if not (has $v.topology (list "aggregated" "disaggregated")) -}}
{{- fail (printf "topology is aggregated or disaggregated, not %v" $v.topology) -}}
{{- end -}}
{{- if not (has $v.router.mode (list "round-robin" "kv")) -}}
{{- fail (printf "router.mode is round-robin or kv, not %v" $v.router.mode) -}}
{{- end -}}
{{- if lt (int $v.gpu.count) 1 -}}
{{- fail "gpu.count is 1 or more" -}}
{{- end -}}
{{- if lt (int $v.frontend.replicas) 1 -}}
{{- fail "frontend.replicas is 1 or more" -}}
{{- end -}}
{{- if lt (int $v.drainSeconds) 1 -}}
{{- fail "drainSeconds is 1 or more" -}}
{{- end -}}
{{- if lt $nodes 1 -}}
{{- fail "multinode.nodeCount is 1 or more" -}}
{{- end -}}
{{- if and $split (gt $nodes 1) -}}
{{- fail "multinode.nodeCount is for topology aggregated: a split model over several nodes is not tested" -}}
{{- end -}}
{{- if and (gt $nodes 1) (not $v.persistence.sharedStorageClass) (not $v.persistence.existingClaim) (not $v.model.image) -}}
{{- fail "with multinode.nodeCount, every node reads the model: set persistence.sharedStorageClass, an existingClaim that many nodes mount, or model.image" -}}
{{- end -}}
{{- if and $v.persistence.existingClaim $v.model.image -}}
{{- fail "persistence.existingClaim and model.image are two places for one model: set one of them" -}}
{{- end -}}
{{- if and $v.persistence.existingClaim $v.persistence.sharedStorageClass -}}
{{- fail "persistence.sharedStorageClass is for a volume that the chart makes, and with persistence.existingClaim it makes none: set one of them" -}}
{{- end -}}
{{- if $v.autoscaling.enabled -}}
{{- if not $v.metrics.enabled -}}
{{- fail "autoscaling.enabled needs metrics.enabled: it goes by the requests that wait" -}}
{{- end -}}
{{- if lt (int $v.autoscaling.waitingPerReplica) 1 -}}
{{- fail "autoscaling.waitingPerReplica is 1 or more" -}}
{{- end -}}
{{- range include "dynamo-model.kinds" . | fromJsonArray -}}
{{- $least := int (index $v .).replicas -}}
{{- if lt $least 1 -}}
{{- fail (printf "with autoscaling.enabled, %s.replicas is the least there are, 1 or more" .) -}}
{{- end -}}
{{- if le (int (index $v.autoscaling .).maxReplicas) $least -}}
{{- fail (printf "autoscaling.%s.maxReplicas is over %s.replicas, the least there are" . .) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- if or (lt (float64 ($v.autoscaling.prefill.firstTokenSeconds | default 0)) 0.0) (lt (float64 ($v.autoscaling.decode.betweenTokensMilliseconds | default 0)) 0.0) -}}
{{- fail "autoscaling.prefill.firstTokenSeconds and autoscaling.decode.betweenTokensMilliseconds are 0, for none, or more" -}}
{{- end -}}
{{- if and $v.weightLoading.streamer (lt (int $v.weightLoading.concurrency) 1) -}}
{{- fail "weightLoading.concurrency is 1 or more" -}}
{{- end -}}
{{- if and $v.placement.nodes (lt (len $v.placement.nodes) $nodes) -}}
{{- fail (printf "placement.nodes has %d nodes, and multinode.nodeCount wants %d" (len $v.placement.nodes) $nodes) -}}
{{- end -}}
{{- if and (regexMatch "(^|[-.])mig([-.]|$)" (toString $v.gpu.deviceClass)) (or (gt (int $v.gpu.count) 1) (gt $nodes 1)) -}}
{{- fail "vLLM cannot split a model over MIG devices: gpu.count and multinode.nodeCount stay at 1 with gpu.deviceClass a MIG device" -}}
{{- end -}}
{{- if and $v.rdma.ipcLock (not $v.rdma.deviceClass) -}}
{{- fail "rdma.ipcLock is for a worker with rdma.deviceClass" -}}
{{- end -}}
{{- if and $v.rdma.deviceClass (lt (int $v.rdma.count) 1) -}}
{{- fail "rdma.count is 1 or more" -}}
{{- end -}}
{{- if and $v.gateway.register (not $v.networkPolicy.enabled) -}}
{{- fail "with gateway.register, networkPolicy.enabled stays on: the workers take work without a key from whoever reaches them" -}}
{{- end -}}
{{- /* As vLLM reads them: _ for -, with the value after =, and shortened. */ -}}
{{- $own := list "--model" "--served-model-name" "--disaggregation-mode" "--kv-transfer-config" "--kv-events-config" "--tensor-parallel-size" "--pipeline-parallel-size" "--config" -}}
{{- $short := list "-tp" "-pp" -}}
{{- range include "dynamo-model.argList" $v.extraArgs | fromJsonArray -}}
{{- if hasPrefix "-" . -}}
{{- $given := . -}}
{{- $arg := splitList "=" . | first | lower | replace "_" "-" -}}
{{- range $name := $own -}}
{{- if or (eq $arg $name) (and (gt (len $arg) 2) (hasPrefix $arg $name)) -}}
{{- fail (printf "extraArgs has %s: the chart sets %s itself, from topology, gpu.count, multinode, router and model" $given $name) -}}
{{- end -}}
{{- end -}}
{{- if and (gt (len $arg) 3) (hasPrefix $arg "--trust-remote-code") -}}
{{- fail (printf "extraArgs has %s: this app does not run code that a model brings. The app vllm does, with model.trustRemoteCode" $given) -}}
{{- end -}}
{{- if and $v.weightLoading.streamer (gt (len $arg) 6) (or (hasPrefix $arg "--load-format") (hasPrefix $arg "--model-loader-extra-config")) -}}
{{- fail (printf "extraArgs has %s: weightLoading.streamer sets how the weights are read" $given) -}}
{{- end -}}
{{- if has $arg $short -}}
{{- fail (printf "extraArgs has %s: the chart sets it itself, from gpu.count and multinode.nodeCount" $given) -}}
{{- end -}}
{{- if and $split (hasPrefix "--kv-offloading" $arg) -}}
{{- fail (printf "extraArgs has %s: with topology disaggregated, the KV cache would no longer get from prefill to decode, and nothing would say so" $given) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end }}
