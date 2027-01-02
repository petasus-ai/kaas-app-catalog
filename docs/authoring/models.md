# Adding a model

A model of the catalog is one file, `catalog/models/<name>.yaml`. It says which model it is, at which commit, and how it runs
on which GPU. `make models` makes an app of it, `charts/<name>`, a chart around `charts/vllm`. Nobody edits that chart.

A way to run a model on a GPU is a **profile**. It gets into the app once it has passed its test on that very GPU, or before
that if the file has `offerUntested: true`. The App Store then says that it is not tested yet, and the app has a version below 1.0.0.

[The steps](#the-steps) · [the file](#the-file) · [the engine's check](#the-engines-check) · [the APIs](#the-apis) · [the test](#the-test) ·
[performance](#performance) · [without a GPU](#without-a-gpu) · [before the test](#before-the-test) · [a cluster without the GPU](#a-cluster-without-the-gpu) · [when a test counts no more](#when-a-test-counts-no-more)

## The steps

1. Read the model's license. One that forbids commercial use, or that a lawyer has not seen, is not for the catalog.
2. Write the file, each profile with `test: {status: pending}`, and the maker's logo in `catalog/icons/models`.
3. `make check-engine`, where Docker is. It asks vLLM itself, and writes `catalog/engines/vllm-<version>.yaml`.
4. `make check-apis`, where Docker is. It writes `catalog/apis/vllm-<version>.yaml`.
5. Test each profile on its GPU with `go run ./hack/try-model`. It writes the result into the file.
6. `make models apps images`, then `make test`.

Steps 1 to 4 can go in alone, and CI then checks that vLLM knows the model. The app comes later, with the test, or at once with
`offerUntested`.

## The file

`catalog/models/qwen3.8-27b.yaml` is a good one to copy. What is not plain from it:

| Key | |
|---|---|
| `name` | The app's name, and the file's |
| `chartVersion` | The app's version. Each change of the file that is released is a new one. Below 1.0.0 with `offerUntested`, and from 1.0.0 on without |
| `offerUntested` | `true` offers the profiles that wait for their test too, [named as such](#before-the-test) |
| `descriptions` | The description in the console's other languages: `ko`, `zh`, `tc`, `ja`. The card in the App Store has room for two short lines |
| `use` | What the model is best at, which is its filter in the App Store: `chat`, `reasoning`, `coding`, `korean`, `guardrail` or `embedding`. A model has one |
| `order` | The model's place on the App Store's shelf, the smallest first. They go by tens, so that another fits between |
| `featured` | `true` puts the model over the shelf. Three have it: one for chats, one for code and one for the search of documents |
| `languages` | `count`, and `atLeast: true` for "over 100". Only what the maker says, and `korean: true` only where the maker names Korean. Without it the App Store says that the maker names none |
| `reasoning` | What a request may set: `levels`, how many depths of `reasoning_effort` the model's card names, and `switch: true` where reasoning can be turned off |
| `source.revision` | A commit. A branch may change after the test |
| `source.architecture` | The first of `architectures` in the `config.json` of that commit |
| `source.weightsGB` | The size of the weights in 10^9 bytes, without those of `source.exclude`. The volume's size comes from it |
| `source.exclude` | Files of the repository that vLLM does not read, which are not downloaded. Mistral's have the weights twice: vLLM reads `consolidated*`, so `model-*.safetensors` is here |
| `source.tokenizer` | The directory of the repository with the tokenizer, where it is not beside `config.json`, such as `tokenizer-compat` of Qwen4. The chart makes `--tokenizer` of it |
| `engines.vllm.minVersion` | The lowest vLLM known to run the model |
| `engines.vllm.extraArgs` | The arguments of `vllm serve` for every profile, each as `--name=value`. Other settings of a profile may be here too, such as `startupMinutes`. What is [a value of the chart](../model-server-values.md) is not an argument here: `maxNumSeqs`, not `--max-num-seqs` |
| `engines.vllm.imageInput.offered` | `true` for a model that takes pictures. They are off until a user turns them on, and with `offerUntested` the console says that they are not tested |
| `engines.dynamo` | For a chat model that may be spread over several workers with the app `dynamo-model`: `minVersion`, the lowest Dynamo known to run it, and `extraArgs`. Dynamo has [names of its own](https://docs.nvidia.com/dynamo/) for the parsers, `--dyn-tool-call-parser` and `--dyn-reasoning-parser`. They go into the app's values under `distributed`, for the console alone |
| `profiles[].intent` | `standard`, `long-context` for more tokens than that, or `many-users`, for which the install form starts with four pods |
| `profiles[].unavailable` | Why nobody can have the profile yet, in a sentence for users. It needs no GPU and no test |
| `profiles[].values.maxModelLen` | The most tokens of a request and its answer together |
| `profiles[].values.kvOffload.sizeGiB` | The memory of the node for the KV cache. The pod asks for as much more |
| `profiles[].gpu.minMemoryGB` | The weights, the KV cache of the longest request, and a tenth more. An estimate until the test |
| `profiles[].gpu.classes` | The GPUs, by their own device class, such as `h100-80gb.gpu.nvidia.com`. `gpu.nvidia.com` is any GPU, and a quota by model refuses it. A MIG device needs `name`, `memoryGB` and `selectors` |

**A model that takes pictures** gets `--language-model-only`. vLLM fetches the address in a request itself, so anyone with a
key could have it call addresses inside the cluster. With `imageInput.offered` a user may turn pictures on, and the chart lets
them come inside the request alone.

**A model that brings its own code** (`--trust-remote-code`) is not taken. Some makers give a second tokenizer that needs no code. Qwen4 has
one in `tokenizer-compat`: with that as `source.tokenizer` and with `--tokenizer-mode=hf`, vLLM runs the model without the code. See what the maker says of
the difference, and write it into the file.

**A model that keeps a part of its weights in the node's memory**, as the n-gram table of Qwen4, needs `resources` with that much more
under `engines.vllm`. The pod is killed otherwise, while it loads.

## The engine's check

A list of architectures does not tell whether vLLM runs a model: it runs some through the Transformers library, and gives
others another name. So `make check-engine` lets the vLLM of the chart's image read the model's configuration, its
tokenizer and the arguments, at the commit, without the Internet and without the weights. CI does not run it. It checks that the
file of the chart's vLLM has an answer for each profile as it is now, and that the answer is yes.

It also writes, under `knows`, what this vLLM has: the architectures, those that take no adapters, the arguments and the parsers. The console
reads that before a model gets another engine. So the same file goes into the app's package, as `charts/vllm/files/engine.yaml`.

Dynamo's image has another vLLM. `make check-engine-dynamo` writes the same for the chart `dynamo-model`. It asks vLLM's own image of that version for
processors, which is much smaller than Dynamo's. It is due with another image of Dynamo: correct `DYNAMO_VLLM` in the `Makefile` then.

It does not say that the model fits on the GPU, or that its answers are any good.

## The APIs

`make check-apis` calls each model through LiteLLM, on a processor, and writes which of the gateway's APIs it answers to: with streams, tool calls and
structured output, and with a key over each of its limits. `make models` puts it into the model's card, and the App Store shows it. The model has a
small part of its layers and width, and random weights. So this tests vLLM, its parsers and LiteLLM with this model, and says nothing of what the model answers.
A feature is "no" only when the call is refused. What random weights cannot show is left out, and `check-apis.py` says so as it runs.

Models with linear attention, as Qwen3.5 and Qwen3.8, need a processor with bfloat16: `avx512_bf16` or `bf16` in `/proc/cpuinfo`. Elsewhere they are
left out, and so have no table. Run it for all models on such a machine: it writes the whole file.
Qwen4 has no table at all: vLLM 0.36.0 has its code for GPUs alone.

It is due with a new model, commit or argument, another vLLM and another LiteLLM. Without it a model's card has no such table, and `make models` says so.

## The test

It needs a cluster with the GPU, the stack LLM Gateway, and a project that the `ModelGateway` allows:

```sh
export KUBECONFIG=...
kubectl port-forward -n llm-gateway service/litellm 4000 &
go run ./hack/try-model -project m-test -gateway http://127.0.0.1:4000 -gateway-model <its name there> \
  -gateway-key <a file with a key> qwen3.8-27b standard-h100-80gb
```

| Check | What has to happen |
|---|---|
| `chat` | It knows the capital of Korea |
| `reasoning` | The reasoning comes apart from the answer. `not-applicable` without a `--reasoning-parser` |
| `tools` | It calls the tool it is offered, with the right argument. `not-applicable` without a `--tool-call-parser` |
| `embedding` | It gives a vector, for a model of the kind `embedding` |
| `max-length` | A request as long as the profile allows is answered, and a longer one is refused with 400 |
| `gateway` | The gateway offers the model by itself, and calls it |

It also notes the GPU, its driver, the memory in use and the time of the start.

What is not the profile's is no result, and leaves the file as it is: a cluster or a gateway that does not answer, an app that
Helm does not install, a pod that gets no GPU, an image or a download that does not come. It says what it was.

## Performance

How fast a profile is may stand beside its test. The App Store shows it with its conditions, and shows nothing where there is none. Only
what a benchmark on that GPU has measured goes in, such as one of the console's **Benchmarks** tab. The numbers here are made up:

```yaml
    - deviceClass: h100-80gb.gpu.nvidia.com
      test: {status: passed, of: 0123456789abcdef, ...}
      performance:
      - of: 0123456789abcdef            # the same as the test's
        date: "2026-12-31"
        engineVersion: 0.36.0
        replicas: 1
        workload: {inputTokens: 16000, outputTokens: 500}
        goal: {ttftMs: 2000, itlMs: 40, attainment: 0.95}
        maxRequestsPerSecond: 4.6
        maxParallel: 60                 # the most requests at once that kept the goal
        steps:                          # and the time to the first token with fewer and more
        - {parallel: 1, ttftMs: 350}
        - {parallel: 60, ttftMs: 1200}
        - {parallel: 80, ttftMs: 2400}
        withoutRequestsPerSecond: 3.1   # only for a profile with something for speed
```

`maxParallel` is the number of people on the model's page, who all ask at the same moment, and `steps` its curve. A benchmark that a cluster of
its own has run of the model takes the place of these numbers there.

It is of the settings that the test was of. Once the test counts no more, neither do the numbers: they stay in the file, and the app has none.

`kvOffload` and `speculativeConfig` make some loads faster and others slower. A profile with one of them is offered only
when a measurement on that GPU, with the same load and goal, gives a tenth more requests than without it. `offerUntested` does not change that.

## Without a GPU

A model that is small enough runs on processors alone, with llama.cpp (`charts/llama-cpp`). Where a model runs decides its engine, and nobody
chooses one. The part `cpu` of the file says how. A model for both has it beside `profiles`: it is one app with both charts, of which an install
enables one. A model for processors alone has no `source`, `engines` and `offerUntested`, and `profiles: []`.

| Key | |
|---|---|
| `cpu.source` | The file: its repository on Hugging Face, the commit, the name, `sha256`, the size in 10^9 bytes, and what its weights were made, such as `Q8_0`. The maker's own file before another's. Its license is the model's |
| `cpu.values` | Settings of `charts/llama-cpp`, for every size: `contextLength`, `parallel`, `batchSize`, `pooling` and `extraArgs`. A text to embed has to fit in `batchSize` |
| `cpu.sizes[].intent` | `standard`, which the app has by itself, and `fast`. A model that makes vectors may have `small` too |
| `cpu.sizes[].cpu`, `memory` | Whole cores and Gi of a pod |
| `cpu.sizes[].measured` | What was measured of it. A size without one is refused, and so is one that has changed since |
| `cpu.featured` | `true` puts the model over the shelf of an App Store without a GPU |
| `cpu.description`, `cpu.descriptions` | What to say there in place of the model's own description, where another thing sets it apart |
| `parameters` | For a model whose name does not say how many it has, as the maker counts them |

To measure the sizes, take a Linux machine with Docker that does nothing else, and more cores than the largest size:

```sh
go run ./hack/models -sizes bge-m3 | hack/models/measure-cpu.py ~/models
```

It prints `measured` for each size, to copy into the file. A newer llama.cpp does not make a measurement wrong: it names its version, and the App
Store shows it. Measure again when a release says that it is faster, and then all sizes of a model.

Then `make check-apis-cpu`, where Docker is: it asks the whole model through LiteLLM, and writes `catalog/apis/llama-cpp-<version>.yaml`.

## Before the test

With `offerUntested: true`, a profile that waits for its test is in the app, and so is one whose test counts no more. The form of the
App Store, the app's description and its page say that it is not tested yet, and give the memory it needs as an estimate. It may not
fit on the GPU, or be slow. A profile whose test has failed is never offered.

Once every profile has passed, take `offerUntested` out and make the version 1.0.0. A cluster that has the app then sees an update.
An App Store never changes a version it has, so a test that passes for one profile of several needs a new version too, such as 0.2.0.

## A cluster without the GPU

`-simulate` is for a cluster that only claims to have the GPU. With `-values` the app gets another image and a small model.
That tries the chart, the claim of the GPU, the arguments, the registration and the gateway. The result is `simulated`: it says
nothing of memory, speed or answers, and makes no profile a tested one. It never takes the place of a test that has passed.

## When a test counts no more

`of` in a result is a digest of the model's commit, its arguments, the profile, the GPU, and the versions of `charts/vllm` and
vLLM. When one of them changes, the test was of something else, and the profile needs another. So put changes of `charts/vllm`
together.

`make models` does not delete an app that has lost its last profile, as clusters may have it. It stops and says so: test
it again, or delete `charts/<name>` by hand.
