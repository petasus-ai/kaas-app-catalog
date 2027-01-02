# The values of the model server

This page is the contract of the chart `charts/vllm` from version 1.5.0 on: what the console and the platform's controllers
may set, what the chart does with it, and what they can read back. The comments of `values.yaml` say what each value is for, and
`values.schema.json` has the allowed values.

An app of one model wraps this chart. There all values are under `vllm`.

`charts/llama-cpp` runs a model on processors alone. Its values have the names of this page where it has the same thing, and its
own [values.yaml](../charts/llama-cpp/values.yaml) says the rest. A model app that runs on both has both charts, `vllm` and
`llama-cpp`, each with `enabled`: exactly one of them is on.

`files/engine.yaml` in the package says what the chart's vLLM has: architectures, arguments and parsers. The console reads it before a model gets another
engine. It is a copy that [`make check-engine`](authoring/models.md#the-engines-check) writes, and no value of the chart.

[What an upgrade restarts](#what-an-upgrade-restarts) · [engine settings](#engine-settings) · [refused arguments](#refused-arguments) ·
[the KV cache](#the-kv-cache) · [several pods](#several-pods) · [priority](#the-priority-of-the-pods) · [autoscaling](#autoscaling) · [the volume](#the-volume) ·
[adapters](#adapters) · [two versions](#two-versions) · [what to read back](#what-to-read-back) · [not tested](#not-tested)

## What an upgrade restarts

The upgrade to 1.5.0 starts every model anew. Those from 1.5.0 up to 1.9.0 start none.

| Changed | Pods |
|---|---|
| `replicas`, `keepReplicas`, `autoscaling`, `prefetch`, `sameReplica`, `headlessService`, `metrics`, `gateway`, `networkPolicy` | None restarts |
| `adapters.list` with `adapters.live` | None restarts |
| `versions.other` | Those of the other version only |
| `versions.slot`, together with the values of both versions | None restarts |
| `persistence.size` | None restarts |
| `persistence.sharedStorageClass`, `persistence.perRevision` | All, and the model is downloaded once more |
| Engine settings, `kvOffload`, `imageInput`, `weightLoading`, `extraArgs`, `extraEnv`, `adapters`, `priorityClassName`, `gpu`, `resources`, `image`, `model` | All |

With one pod, the old one goes first and the model is away until the new one has loaded it. With more, or with `autoscaling` or
`keepReplicas`, one pod changes at a time (`maxSurge: 0`, `maxUnavailable: 1`). One that does not become ready stops the change,
and the others go on with the old values.

## Engine settings

| Value | Argument | Off |
|---|---|---|
| `maxModelLen` | `--max-model-len` | `auto` |
| `maxNumSeqs` | `--max-num-seqs` | `0` |
| `maxNumBatchedTokens` | `--max-num-batched-tokens` | `0` |
| `priorityScheduling` | `--scheduling-policy=priority`, see [below](#the-class-of-an-api-key) | `false` |
| `gpuMemoryUtilization` | `--gpu-memory-utilization` | `0` |
| `speculativeConfig` | `--speculative-config` | `{}` |
| `weightLoading.streamer`, `.concurrency` | `--load-format=runai_streamer`, `--model-loader-extra-config` | `false` |
| `imageInput.enabled`, `.maxImages`, `.maxMegabytes`, `.maxSidePixels` | see [below](#pictures) | `false` |

Off means that the argument is not there, and vLLM has its own default.

In the app of one model these belong under `overrides`. The later of these wins: the chart's default, `modelDefaults`,
the profile, `overrides`. Maps such as `kvOffload` are put together key by key, but `speculativeConfig` is replaced whole, so that
`overrides: {speculativeConfig: {}}` turns off that of a profile. `extraArgs` add up.

`speculativeConfig` takes `ngram` alone, with `num_speculative_tokens`, `prompt_lookup_max` and `prompt_lookup_min`. `draft_model`,
`eagle3` and `mtp` wait for a test with each model. `suffix` is not offered, as it uses the texts of other requests.

### The class of an API key

With `priorityScheduling` vLLM takes waiting requests by their priority, the smallest number first, and may stop an answer that it
writes to make room for an earlier one: that answer goes on later. The LLM Gateway sends the class of an API key as the priority:

| Class | Priority |
|---|---|
| Realtime | `-10` |
| Normal, and a key without a class | `0`, which is not sent |
| Batch | `10` |

The gateway takes away a priority that the caller sends. It sends its own only when every pod of the model runs with
`--scheduling-policy=priority`, as vLLM refuses one otherwise. So turn it on for the models first, and then
`spec.keyClasses` of the ModelGateway, which shows the classes in the console.

### Pictures

`imageInput.enabled` lets a request bring up to `maxImages` pictures inside it, as `data:` addresses. vLLM refuses every
`http` address and every file, and videos and sounds. With a profile it needs `imageInput.offered`, which only a model
file sets, for a model that takes pictures. `maxMegabytes` and `maxSidePixels` bound one picture, and the chart only writes them
in the ConfigMap `<release>-connection`: the platform's gateway reads the head of each picture and refuses a larger one with 400.
It makes none smaller. Without the gateway they have no effect.

## Refused arguments

`extraArgs` may not have what the chart sets, or what opens the server. The install stops, and the message says what to do instead.
The list is `files/refused-args.yaml` of the chart, for the console to read:

| Key | |
|---|---|
| `args` | The arguments, as vLLM names them. A short name has one `-` |
| `why` | The reason, in a sentence |
| `set` | The value to use instead, if there is one |
| `in` | Where it is refused: `all`, `overrides` (the user's changes to a profile, as the model file sets it), or `pictures` (in `overrides`, and everywhere with `imageInput.enabled`) |

An argument is on the list in every way that vLLM reads it: `--max_num_seqs`, `--max-num-seqs=8`, the beginning of a name
(`--max-num-s`), `--no-…` and `--disable-…`, a part of a JSON value (`--speculative-config.method`), and a short name with its value
(`-qfp8`). A name that comes from a variable (`$(NAME)`) is refused too.

`extraEnv` may not have `VLLM_API_KEY`, `VLLM_SERVER_DEV_MODE` and `VLLM_ALLOW_RUNTIME_LORA_UPDATING`.

## The KV cache

`kvOffload.sizeGiB: 256` keeps what falls out of the GPU's KV cache in 256 GiB of the node's memory, for each pod. The chart adds
the number to `shmSize`, and to the container's memory request and limit: 8 becomes 264 GiB, 8 becomes 264, and 32 becomes 288. These
sizes then have to be in Gi or Ti. The console checks before that the node and the quota have the memory.

`kvOffload.storage.enabled` keeps it on the cluster's AI storage as well, through the LMCache server of the pod's node at
`storage.address`. `sizeGiB` does not count then, as that server has the memory. Without an address the chart refuses it.
`storage.extraArgs` is for a model file, for what the model needs with it. `storage.keySecret` is the Secret of the project with
the server's key. The model service makes it for the workspaces that have room on the storage, and writes these values itself, by
the switch in the console.

`storage.scope` is who shares the cache of this model: `workspace`, `project` or `service`. `storage.retentionDays` deletes it after fewer
days without use than the AI storage's own period; 0 leaves it at that. The connector adds both to the salt of the workspace, so the keeper of
the app `lmcache` has to know them: the AI storage says so in `status.scopes`. With `sameReplica: false` the gateway spreads the requests evenly
over the pods, and does not send a chat to the pod that has its cache.

The model answers without its AI storage too. vLLM starts without it when the server has not answered for three minutes, or did
not take the model's KV cache at the last start: the log then has a line with `petasus_lmcache`, and the next start tries again.
While the model runs and the server is gone, the model computes everything itself. A request waits 10 seconds at most for a storage that
does not answer, and those of the next minute half a second.
A request that does not come by the gateway has no salt of a workspace. What is stored for it only this one vLLM can read, and
it is deleted within seconds.

## Several pods

With more than one there is a PodDisruptionBudget too, so that the maintenance of nodes takes one pod at a time.

`replicas: 2` needs a model that both pods reach: `persistence.sharedStorageClass`, an `existingClaim` that is ReadWriteMany or
ReadOnlyMany, or `model.image`. The chart refuses it otherwise. An `existingClaim` that the app downloads to needs
`persistence.perRevision` as well.

`keepReplicas: true` is for a controller that sets `spec.replicas` itself. An upgrade then writes the number that the Deployment
has. `replicas`, and `versions.other.replicas` for the other version, count only for a Deployment that is not there yet.
Leaving the field out would not do: Helm would take away the number it wrote before, and Kubernetes would put 1 there.
With the server-side apply of Helm 4 an upgrade stops with a conflict when it writes another number than the one that another
program has set, so there `keepReplicas` is a must. The platform has Helm 3.

With more than one pod, or with `autoscaling` that allows more, there is the Service `<release>-pods` too, whose name gives the address
of each ready pod. The gateway goes by it, to keep the calls of one conversation at one pod. When there is one pod again the
Service stays, as the gateway still asks for it for a moment; `podsURL` goes. `headlessService.enabled` has both with one pod as well.

A pod that has to go takes requests for 40 more seconds (`preStop`), and for `drainSeconds` it ends the answers it has begun: a
gateway may know the address of a pod for 35 seconds longer than the pod is ready.

## The priority of the pods

With `priorityClassName` empty the pods get the PriorityClass `petasus-model-server`, if the cluster has it. The platform brings it. Another
class starts the pods anew, so a model that is there without it gets it with the next version of this chart, or by the value. Whoever
installs with `helm` and without the right to list PriorityClasses gets an error; in the console everybody may.

## Autoscaling

`autoscaling.enabled` makes a HorizontalPodAutoscaler `<release>`, and a PrometheusRule `<release>-load` that it goes by. The rule
makes the metric `hpa_vllm_load` for the Service `<release>` (label `service`), which the platform's Prometheus Adapter offers to
autoscalers:

| Value | |
|---|---|
| over 1 | More requests wait than `waitingPerReplica` for each pod: one pod more |
| 1 | It stays, also while a pod is starting |
| 0 | Nothing waits, and the KV cache in use would fill the pods without one of them by half at most (with `maxNumSeqs`, the requests that run too): one pod less |
| none | A pod that is ready has no metrics. The number stays as it is |

It is not vLLM's own `vllm_num_requests_waiting`, which the adapter gives as 0 when it is missing, and which does not show a pod that
is busy with nothing waiting. The autoscaler and the rule are not there while `versions.other` is enabled, and the numbers of pods stay
as they are. It keeps the number of pods at upgrades as
`keepReplicas` does. `maxReplicas` above 1 needs a shared model, as above.

| On the HorizontalPodAutoscaler | |
|---|---|
| Label `models.petasus.io/autoscaling: "true"` | The controller may change only one with it |
| Annotation `models.petasus.io/min-replicas` | `minReplicas` of the values, for the times without a schedule |
| Annotation `models.petasus.io/time-zone` | `timeZone` |
| Annotation `models.petasus.io/schedules` | `schedules`, as JSON |

The chart does not act on the schedules. A controller sets `spec.minReplicas` by them. While there are schedules an
upgrade writes the higher of that and the values' one, but no more than `maxReplicas`. `to` may be before `from`, for a time over midnight, and `24:00`.

### Images and models ahead of the pods

| Value | Default | |
|---|---|---|
| `prefetch.enabled` | `false` | A DaemonSet `<release>-prefetch` keeps the engine's image, and the model's where it is one, on every node with GPUs. Its pods do nothing and take no GPU |
| `versions.other.downloadFirst` | `false` | The model of the second version is downloaded by a Job without a GPU, and the version is written with no pod until then. The Job is named by the annotation `models.petasus.io/download-job` of its Deployment. Who sets this sets the number of pods when the Job is done. Only where the volume is for several nodes |

### A model that gives its GPUs back

No value of the chart does it. It is set in the console and kept in the `ModelServiceObjective` of the app's name, and the platform's
controller sets `spec.replicas` to 0 and back. No autoscaler does anything while it is 0. An upgrade with `keepReplicas` or `autoscaling`
leaves the 0, and any other writes `replicas` again, which starts the model. Calls that go past the gateway do not count, and find no
server meanwhile. Requests that run are answered first, for `drainSeconds` at most.

Whether the metric arrives, and whether the quota has room for `maxReplicas`, the chart cannot tell: check both before.

## The volume

| | Claim | Access | Directory of the model |
|---|---|---|---|
| Without | `<release>-models` | ReadWriteOnce | `<id>` |
| `sharedStorageClass: fast` | `<release>-models-fast` | ReadWriteMany | `<id>@<revision>` |
| `existingClaim` | that one | | `<id>` |
| `existingClaim`, `perRevision: true` | that one | | `<id>@<revision>` |

With `model.progress`, from version 1.6.0 on, the log of the init container `download` says every few seconds how far the download
is, `downloaded 19327352832 of 33145678901 bytes`. The console turns it on at an install and shows it. It is off by itself, as a
change of it starts the pods anew.

With `model.s3.uri`, from version 1.7.0 on, the model comes from a folder of an S3-compatible storage instead of Hugging Face:

```yaml
model:
  id: qwen3.8-27b-support            # its directory on the volume, and its name without servedName
  revision: sha256:<64 digits>       # the sum of the folder's list of files; main: whatever is there
  s3:
    uri: s3://models/qwen3.8-27b-support/
    endpoint: https://s3.example.com # empty: AWS S3
    accessKeySecret: {name: models-bucket-key}   # with the keys accessKey and secretKey; empty: no key
```

The console's import finds the sum: the SHA-256 of a line `"<name>" <size> <ETag>` for each file, in the order of the names. The init container
`download` compares it before and after the download, and its termination message says why it stopped. So a folder that changed is not
taken for the one that was checked. In `<id>@<revision>` the `:` is a `-`. The download always says how far it is, goes on after a
restart with the files that are missing, and takes away those of the revision before. `model.trustRemoteCode` is not for such a model.

On a shared volume the first pod downloads the model, and the others wait for it. Each revision has its own directory, so that a pod
with the old values can still start while a change runs. The chart deletes none.

The chart's claims have the annotation `models.petasus.io/models`, the ids of the models on them, with commas. A claim stays when the
app is deleted. An install under the same name that finds one with another model stops, unless
`persistence.allowOtherModel` is set. A claim from before 1.5.0 has no such mark until its next upgrade, and stops nothing.

## Adapters

```yaml
adapters:
  list:
  - {name: docs-qa-legal, path: adapters/docs-qa-legal}
```

`path` is a directory on the model's volume, or on `adapters.claim`. The init container `adapters` checks each before vLLM starts:

- `adapter_config.json` is there, for LoRA, and names the model (or what `baseModel` says),
- the rank is not over `maxRank`, and it is no DoRA nor anything else that vLLM refuses,
- the weights are `adapter_model.safetensors`, no other file format, and fit the model's size,
- nothing leads out of the volume.

One that fails is left out, and the model starts without it. The container ends with the code 0, and its termination message is JSON:

```json
{"served": ["docs-qa-legal"], "refused": [{"name": "other", "code": "baseModel",
  "values": {"has": "Llama-3.2-3B", "want": "Qwen/Qwen3-8B"}, "reason": "It was trained on Llama-3.2-3B, not on Qwen/Qwen3-8B."}]}
```

| `code` | `values` | |
|---|---|---|
| `missing` | `file` | The directory or `adapter_config.json` is not there |
| `format` | `file` | There is no `adapter_model.safetensors` |
| `outside` | `file` | A link leads out of the volume |
| `kind` | `kind` | It is another kind of adapter |
| `baseModel` | `has`, `want` | It is for another model |
| `rank` | `has`, `want` | Its rank is over `maxRank` |
| `dora` | | It is a DoRA adapter |
| `unsupported` | `module`, or none | It changes a part (`module`) that the model does not have or vLLM does not know, or vLLM refuses it for another reason, which `reason` has |
| `size` | `has`, `want` | Its weights are for a model of another size |
| `model` | | vLLM does not run this model with adapters |
| `unreadable` | | A file is broken |

`reason` is a sentence in English. With many adapters `reason` and then `values` are left out, so that the message stays under
4096 bytes. The script and its arguments are whole in the container, and it only reads the volume, so a Job can run the same check
before a change.

With `live: true` a change of `list` starts no pod. The list is then in the ConfigMap `<release>-adapters`, and a container `adapters-live` beside vLLM
checks what is new in it, as above, and has vLLM load or unload it. That takes up to about two minutes, mostly until Kubernetes has brought the
ConfigMap to the pod. What came of each, a pod says at `/v1/petasus/adapters`, with the model's key and in the form above. It has one more code,
`changed`: the directory has other files than when vLLM first loaded it, which wait for a start. vLLM's own addresses to load and unload are open to the pod
itself alone, so `extraEnv` cannot open them. `claim`, `maxRank`, `maxLoras` and `live` itself restart the pods. `live` does not go with
`model.trustRemoteCode` or `speculativeConfig`. `make check-adapters` tries it with a real vLLM, without a GPU.

The names are in vLLM's `/v1/models` too. Adapters do not go with `model.trustRemoteCode`. With `speculativeConfig` vLLM does not support
them: the console warns.

## Two versions

`versions.slot` says which Deployment the values are for, and `versions.other` adds a second one:

| Slot | Deployment, volume without a shared class | `app.kubernetes.io/name` of the pods | Address of its own |
|---|---|---|---|
| `a` | `<release>`, `<release>-models` | `vllm` | `<release>-a` |
| `b` | `<release>-b`, `<release>-b-models` | `vllm-b` | `<release>-b` |

`app.kubernetes.io/instance` is the release for both. The Service `<release>` leads to the version of the values above, and only to
that one. `<release>-a` and `<release>-b` are there while `other` is enabled, and each always leads to its slot. So a gateway that
divides the requests uses those two, and nothing changes for it when the slots swap. While `other` is enabled, and in the slot `b`,
each Deployment has the label `models.petasus.io/version-slot`, `a` or `b`. Its pods do not have it.

Prometheus scrapes each pod once. The label `service` is `<release>` for the version of the values above, and `<release>-<slot>` for the other,
so it changes with the swap. The name of the pod, `<deployment>-<…>-<…>`, does not.

A change of version goes like this:

1. `versions.other: {enabled: true, values: {…}}`, `keepReplicas: true`. The new version starts in the free slot.
2. A controller moves the requests, and the number of pods of each Deployment.
3. At 100 %, swap: what differs in the new version goes to the values above, what differs in the old one to `other.values`, and `slot`
   becomes the other letter. The pods of both stay as they are.
4. `other.enabled: false` takes the old version away. The new one stays in its slot.

To go back before step 3, `other.enabled: false`. After it, swap again.

`other.values` takes `image`, `model`, `persistence`, `gpu`, `resources`, the engine settings, `extraArgs`, `extraEnv`,
`startupMinutes`, `drainSeconds`, `healthPath`, `shmSize`, `profile`, `profiles`, `modelDefaults`, `overrides`, `adapters`, `nodeSelector`, `tolerations`
and `priorityClassName`. Key, gateway, network policy and metrics are the same for both. Maps are put together field by field with
those above, so to go back to a default, write it out. `overrides`, `modelDefaults`, `profiles`, `speculativeConfig`, `resources` and
`nodeSelector` replace the one above whole.

Two versions with different `model.id` have different names in the API unless `model.servedName` is set. Set it before the first
change: it restarts the pods.

Not with a gateway whose own network policy is on (`networkPolicy.egress` of the app litellm) and lets it reach pods named `vllm` alone.

## What to read back

The ConfigMap `<release>-connection` has `baseURL`, `model`, `apiKeySecret` and `kind` as before. More keys are there only where
they say something:

| Key | |
|---|---|
| `versions` | With `other.enabled` or the slot `b`. A JSON list: `slot`, `current`, `deployment`, `service`, `baseURL` and `model` of each |
| `adapters` | With adapters. A JSON list of the names wanted. Which are served, vLLM's `/v1/models` says |
| `adaptersLive` | `"true"` with `adapters.live`: each pod says at `/v1/petasus/adapters` what came of each |
| `images` | With `kind: chat`. JSON: `offered`, whether it takes pictures, and `maxMegabytes` and `maxSidePixels` of one |
| `podsURL` | With several pods, `autoscaling` or `headlessService.enabled`, `http://<release>-pods.<project>.svc:8000/v1` |

## Not tested

No GPU has run these yet, and all are off: `kvOffload`, `imageInput`, `weightLoading.streamer`, `adapters.live`, `priorityScheduling`, and what the engine settings and
adapters do to the GPU's memory and to the speed.
