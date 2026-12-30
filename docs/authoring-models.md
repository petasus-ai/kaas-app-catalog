# Adding a model

A model of the catalog is one file, `catalog/models/<name>.yaml`. It says which model it is, at which commit, and how it runs
on which GPU. `make models` makes an app of it, `charts/<name>`, a chart around `charts/vllm`. Nobody edits that chart.

A way to run a model on a GPU is a **profile**. It gets into the app only once it has passed its test on that very GPU. A
model without such a profile is in no App Store.

[The steps](#the-steps) · [the file](#the-file) · [the engine's check](#the-engines-check) · [the test](#the-test) ·
[a cluster without the GPU](#a-cluster-without-the-gpu) · [when a test counts no more](#when-a-test-counts-no-more)

## The steps

1. Read the model's license. One that forbids commercial use, or that a lawyer has not seen, is not for the catalog.
2. Write the file, each profile with `test: {status: pending}`, and the maker's logo in `catalog/icons/models`.
3. `make check-engine`, where Docker is. It asks vLLM itself, and writes `catalog/engines/vllm-<version>.yaml`.
4. Test each profile on its GPU with `go run ./hack/try-model`. It writes the result into the file.
5. `make models apps images`, then `make test`.

Steps 1 to 3 can go in alone. CI then checks that vLLM knows the model, and the app comes later, with the test.

## The file

`catalog/models/qwen3.8-27b.yaml` is a good one to copy. What is not plain from it:

| Key | |
|---|---|
| `name` | The app's name, and the file's |
| `chartVersion` | The app's version. Each change of the file that is released is a new one |
| `source.revision` | A commit. A branch may change after the test |
| `source.architecture` | The first of `architectures` in the `config.json` of that commit |
| `source.weightsGB` | The size of the weights in 10^9 bytes. The volume's size comes from it |
| `engines.vllm.minVersion` | The lowest vLLM known to run the model |
| `engines.vllm.extraArgs` | The arguments of `vllm serve` for every profile, each as `--name=value`. Other settings of a profile may be here too, such as `startupMinutes` |
| `profiles[].intent` | `standard`, `long-context` or `many-users` |
| `profiles[].unavailable` | Why nobody can have the profile yet, in a sentence for users. It needs no GPU and no test |
| `profiles[].values.maxModelLen` | The most tokens of a request and its answer together |
| `profiles[].gpu.minMemoryGB` | The weights, the KV cache of the longest request, and a tenth more. An estimate until the test |
| `profiles[].gpu.classes` | The GPUs, by their own device class, such as `h100-80gb.gpu.nvidia.com`. `gpu.nvidia.com` is any GPU, and a quota by model refuses it. A MIG device needs `name`, `memoryGB` and `selectors` |

**A model that takes pictures** gets `--language-model-only`. vLLM fetches the address in a request itself, so anyone with a
key could have it call addresses inside the cluster.

**A model that brings its own code** (`--trust-remote-code`) is not taken.

## The engine's check

A list of architectures does not tell whether vLLM runs a model: it runs some through the Transformers library, and gives
others another name. So `make check-engine` lets the vLLM of the chart's image read the model's configuration, its
tokenizer and the arguments, at the commit, without the Internet and without the weights. CI does not run it. It checks that the
file of the chart's vLLM has an answer for each profile as it is now, and that the answer is yes.

It does not say that the model fits on the GPU, or that its answers are any good.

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

## A cluster without the GPU

`-simulate` is for a cluster that only claims to have the GPU. With `-values` the app gets another image and a small model.
That tries the chart, the claim of the GPU, the arguments, the registration and the gateway. The result is `simulated`: it says
nothing of memory, speed or answers, and puts no profile into an app. It never takes the place of a test that has passed.

## When a test counts no more

`of` in a result is a digest of the model's commit, its arguments, the profile, the GPU, and the versions of `charts/vllm` and
vLLM. When one of them changes, the test was of something else, and the profile needs another. So put changes of `charts/vllm`
together.

`make models` does not delete an app that has lost its last tested profile, as clusters may have it. It stops and says so: test
it again, or delete `charts/<name>` by hand.
