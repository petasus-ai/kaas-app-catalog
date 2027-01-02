# Private LLM Chat

The stack template `llm-chat` runs a language model on the cluster's own GPUs, and gives people a
chat page and programs an API for it. What they write stays in the cluster:

- **vLLM** runs the model. Only pods of the project `llm-chat` reach it, and the cluster's Prometheus,
  which reads its metrics.
- **LiteLLM** is the gateway in front of it: an OpenAI-compatible API, with its own keys and limits.
- **Open WebUI** is the chat page, on a route of the cluster's shared gateway.
- Two **PostgreSQL** databases and a **Valkey** serve LiteLLM and Open WebUI.

A cluster takes one, in the project `llm-chat`. For a cluster without a GPU there is
[Private LLM Chat (CPU)](llm-chat-cpu.md), with a small model. A cluster can have both.

This page is for the user who installs the stack and for the cluster administrator who prepares
the cluster.

## What the cluster needs

| What | How much |
|---|---|
| GPU | One NVIDIA GPU with 24 GB of memory or more for the default model, Qwen3-8B, given out by the NVIDIA DRA driver. Its weights take 16 GB; the rest holds the conversations, about 150 KB a token. More memory serves more people at once, and longer chats. |
| GPU driver | 580 or later: vLLM's image is built with CUDA 13.2. |
| Kubernetes | 1.34 or later. 1.35 or later for a [model from an image](#a-cluster-without-the-internet). |
| CPU and memory | 2.3 CPUs and 10.3 GiB requested; the memory limits add up to 41 GiB. |
| Storage | 66 GiB by default, from the default storage class: 40 for the model, 10 for files, and 8 for each database. |
| Disk of the GPU's node | 10 GB for vLLM's image, compressed, and more once unpacked. |
| Internet | `huggingface.co`, once, for the model. See [without the Internet](#a-cluster-without-the-internet). |

A quota of the project `llm-chat` must leave room for this, the GPU included. If it limits GPUs by
model, enter that model's device class at the install.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `llm-chat`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Private LLM Chat**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `llm-chat` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `llm-chat.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `model` | Model | `Qwen/Qwen3-8B` by default. See [Use another model](#use-another-model). |
   | `gpuCount` | GPUs | `1` by default. vLLM splits a larger model over more, all on one node. |
   | `deviceClass` | Device class | `gpu.nvidia.com`, a whole GPU of any model. Name a class such as `b200-180gb.gpu.nvidia.com` to choose the GPU's model, or where the quota limits GPUs by model. |
   | `modelStorage` | Model volume capacity | `40Gi` by default. |
   | `hfTokenSecret` | Hugging Face token Secret | Empty, unless the model needs a token. |
   | `modelImage` | Model image | Empty, unless the model comes from an image. |
   | `vllmArgs` | vLLM arguments | For Qwen3. Another family of models needs its own. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its seven tasks are **Healthy**: `gatewaydb`, `chatdb`, `valkey` and `vllm`
start together, then come `litellm`, `chat` and `route`.

The task `vllm` takes longest: it pulls a large image, downloads the model and loads it. It shows
**Progressing** for that time, and the other tasks go on when the model is loaded. If it shows
**Failed** after 15 minutes, its pod does not start: it waits for a GPU, cannot pull its image or
fails again and again. An older platform shows **Failed** after 15 minutes for a model that still
loads, too; there it turns **Healthy** by itself. To see how far it is:

```sh
kubectl logs -n llm-chat deploy/vllm -c download -f   # the download
kubectl logs -n llm-chat deploy/vllm -c check         # whether vLLM supports the model
kubectl logs -n llm-chat deploy/vllm -c vllm -f       # the start of vLLM
```

## Sign in

Open the output `url`, and sign in with the email and password of the administrator:

```sh
kubectl get secret open-webui-admin -n llm-chat -o jsonpath='{.data.email}' | base64 -d; echo
kubectl get secret open-webui-admin -n llm-chat -o jsonpath='{.data.password}' | base64 -d; echo
```

The Secret holds the first password only: one changed on the page is not written back to it.

Nobody can sign up. Add people under **Admin Panel > Users**, or let them sign up with **New Sign
Ups** under **Admin Panel > Settings > Authentication**. Every user sees every model.

Do not change the name or the logo of Open WebUI: its license forbids that where more than 50
people use it in 30 days.

## Use the API

The stack shows what a program needs:

| Output | What it is |
|---|---|
| `apiURL` | `http://litellm.llm-chat.svc:4000/v1`, the address inside the cluster |
| `apiKeySecret` | `llm-chat/litellm-api-key`, the Secret with a key, under `api-key`. The key can use the models by the calls below and nothing else. |
| `model` | The model's name |

From a pod, with the key in `$KEY`:

```sh
curl http://litellm.llm-chat.svc:4000/v1/chat/completions \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model": "Qwen/Qwen3-8B", "messages": [{"role": "user", "content": "Hello"}]}'
```

The API has no route: it is for programs in the cluster.

**The key in `litellm-api-key` may call only the paths under `/v1` that use the models**: chat, completions, responses, messages, embeddings,
rerank, moderations, audio, images and the list of models. Another path answers `403` with `Virtual key is not allowed to call this route`:
for files, batches or realtime audio, make a key on LiteLLM's page under **Virtual Keys**. LiteLLM's pass-throughs, such as `/vllm/` and
`/anthropic/`, answer `404` for every key. This is so from version 1.0.12 of the template on. For more, see
[What is public](llm-gateway.md#what-is-public).

Give each program a key of its own, with its own limits, on LiteLLM's admin page. Run this, open
`http://localhost:4000/ui/`, and sign in as `admin` with the master key as the password:

```sh
kubectl get secret litellm -n llm-chat -o jsonpath='{.data.master-key}' | base64 -d; echo
kubectl port-forward -n llm-chat svc/litellm 4000
```

The master key can do everything in LiteLLM. Do not give it to programs. Never delete the Secret
`litellm`: its salt key reads what LiteLLM has encrypted in its database.

## When vLLM restarts

vLLM is one pod, and holds its GPUs. While it is replaced, the chat has no model until the new one has loaded it:

- **An upgrade, or a node's maintenance:** vLLM ends the answers it has begun, for up to ten minutes, and refuses new
  requests with the status 503. It goes as soon as the last answer is out.
- **vLLM hangs:** Kubernetes asks it every few seconds whether it can run the model. When it cannot for about three
  minutes, Kubernetes starts it again. The answers it had begun are lost.

## Use another model

Change `model` in the stack's parameters. The chat is down while the new model is downloaded and
loaded. Check these with it:

- **Architecture.** The vLLM in the image must support the model's architecture, the name under
  `architectures` in the model's `config.json`: see
  [its list](https://docs.vllm.ai/en/v0.36.0/models/supported_models/). After the download and before
  vLLM starts, the container `check` asks vLLM, and stops the pod if it does not. It
  does so too when the model's files lack the tokenizer, and when the tokenizer or the form of a
  chat is code that the model brings. See [Troubleshooting](#troubleshooting).
- **GPU memory.** The weights take about 2 GB for each billion parameters (16-bit), and the
  conversations need room beside them. For a larger model, raise `gpuCount`, or choose a quantized
  one.
- **Context.** Take a model with a context of 16,000 tokens or more: Open WebUI sends its tools with
  every chat, over 6,000 tokens.
- **`vllmArgs`.** They tell vLLM how the model writes a tool call and its reasoning. Find the
  parsers of the model in vLLM's documents on
  [tool calls](https://docs.vllm.ai/en/v0.36.0/features/tool_calling/) and
  [reasoning](https://docs.vllm.ai/en/v0.36.0/features/reasoning_outputs/). A model without
  reasoning takes no `--reasoning-parser`: with a wrong one, its answers look like reasoning.
- **`modelStorage`.** The models used before stay on the volume. The volume can grow, if its storage
  class allows it, and never shrinks.
- **Token.** For a model that asks you to accept its terms, make a token on Hugging Face, put it in
  a Secret of the project `llm-chat`, and choose the Secret in `hfTokenSecret`:

  ```sh
  kubectl create secret generic hf-token -n llm-chat --from-literal=token=<token>
  ```

  At a first install, create the project `llm-chat` before this, in the stack's workspace.

## A cluster without the Internet

LiteLLM and Open WebUI need no Internet, and vLLM needs it for the model alone. Put the model in an
image, in a registry the cluster reaches. On a machine with the Internet:

```sh
hf download Qwen/Qwen3-8B --local-dir models && rm -rf models/.cache
printf 'FROM scratch\nCOPY models /models\n' > Dockerfile
docker build -t harbor.example.com/models/qwen3-8b:1 .
docker push harbor.example.com/models/qwen3-8b:1
```

At the install, enter that image in `modelImage`, and keep the model's name in `model`. Nothing is
downloaded then, and there is no model volume. The nodes need Kubernetes 1.35 and containerd 2.1 or
later. If the registry asks for a sign-in, add its Secret to the `imagePullSecrets` of the service
account `default` of the project `llm-chat`.

## Delete it

Deleting the stack leaves the model, the databases, the files and the passwords in the project
`llm-chat`, and installing it again picks them up. To free the space, delete the PVCs and the
Secrets there. Delete a database's PVC and its Secret together: the password in the Secret is the
one the database was made with.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | The catalog's GPU switch is off, or the cluster has no shared gateway yet | Ask the operator of the Service Hub about the switch. For the gateway, see [the Git server's guide](git-server.md#troubleshooting). |
| The pod of `vllm` stays `Pending`: `cannot allocate all claims` | No node has enough free GPUs of the class | Free a GPU, or lower `gpuCount`. |
| It stays `Pending`: `device class ... does not exist` | The class is misspelled, or the cluster has no NVIDIA DRA driver | See the classes with `kubectl get deviceclasses`. |
| There is no pod of `vllm`, and its ReplicaSet says `exceeded quota` | The project's quota has no room | Raise the quota, or enter the device class it allows. |
| The container `download` keeps failing with 401 or 403 | The model needs a token, or its terms are not accepted | Accept them on Hugging Face, and set `hfTokenSecret`. |
| It fails with `No space left on device` | The model is larger than the volume | Raise `modelStorage`. |
| The container `check` keeps failing | This vLLM does not support the model or its tokenizer, or not without the code the model brings. The message says which, and names the architecture and vLLM's version: `kubectl logs -n llm-chat deploy/vllm -c check` | Choose another model. One that brings its own code runs only as an app of its own, after a platform administrator approved the code: see [Models with their own code](../operations/model-service-admin.md#models-with-their-own-code). |
| vLLM restarts with `CUDA out of memory`, or says there is no memory for the KV cache | The model does not fit the GPU | Raise `gpuCount`, or choose a smaller model. |
| vLLM starts again and again, and its events say `Liveness probe failed` or `Startup probe failed` with the status 503 | vLLM does not get the model to run. Its log says why at `Forward probe failed`. | Correct what the log names. If the model answers all the same, set `healthPath` of the app `vllm` to `/health`. |
| A chat fails with `ContextWindowExceededError` | The chat, with Open WebUI's tools, is longer than the model takes | Start a new chat. For a model with a short context, turn off **Builtin Tools** in the model's capabilities under **Admin Panel > Settings > Models**. |
| A chat fails with `"auto" tool choice requires` | `vllmArgs` has no tool call parser | Add `--enable-auto-tool-choice --tool-call-parser <parser>`. |
| The page opens, but no answer comes, after `scheme` changed | Open WebUI takes the page's address from `scheme` and `host`, and the browser uses another | Open the address in `url` exactly, and correct **WebUI URL** under **Admin Panel > Settings > General**: Open WebUI keeps the one of its first start. |
| The hostname does not resolve, or `route` fails | As for the Git server | See [its guide](git-server.md#troubleshooting). |
