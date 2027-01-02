# Private LLM Chat (CPU)

The stack template `llm-chat-cpu` runs a small language model on the cluster's processors, without a
GPU, and gives people a chat page and programs an API for it. What they write stays in the cluster:

- **llama.cpp** runs the model. Only pods of the project `llm-chat-cpu` reach it, and the cluster's
  Prometheus, which reads its metrics.
- **LiteLLM** is the gateway in front of it: an OpenAI-compatible API, with its own keys and limits.
- **Open WebUI** is the chat page, on a route of the cluster's shared gateway.
- Two **PostgreSQL** databases and a **Valkey** serve LiteLLM and Open WebUI.

A cluster takes one, in the project `llm-chat-cpu`. Beside it there may be
[Private LLM Chat](llm-chat.md), which needs a GPU: the two share nothing.

This page is for the user who installs the stack and for the cluster administrator who prepares
the cluster.

## What it is good for

The model, gemma-4-E2B-it, is small. It suits short chats, summaries and rewriting, for a few people.
For long documents, hard questions or many people at once, take a larger model on a GPU.

This is how fast it was on an AMD EPYC 7763, asked directly. Through LiteLLM the first word
came up to 0.7 seconds later, at the same speed after it. Another processor is faster or slower.

| CPU cores | At once | Input | First word of the answer | Speed of each answer |
|---|---|---|---|---|
| 4 | 1 | 132 tokens | 0.6 s | 26 tokens/s |
| 4 | 1 | 825 tokens | 3.7 s | 25 tokens/s |
| 4 | 4 | 132 tokens | 2.3 s | 10 tokens/s |
| 4 | 4 | 825 tokens | 14.7 s | 9 tokens/s |
| 8 | 1 | 132 tokens | 0.3 s | 40 tokens/s |
| 8 | 1 | 825 tokens | 1.9 s | 39 tokens/s |
| 8 | 4 | 132 tokens | 1.2 s | 18 tokens/s |
| 8 | 4 | 825 tokens | 7.8 s | 16 tokens/s |

The time to the first word grows with the input, which the model has to read first: four chats at once of
3,400 tokens each took about a minute with 4 cores, and half of it with 8. Four answers are written at
once; a fifth question waits.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 4.3 CPUs and 8.3 GiB requested with 4 cores, 8.3 CPUs and 10.3 GiB with 8. The memory limits add up to 14.9 and 16.9 GiB. |
| One node | The model is one pod. One node must have its 4 cores and 6 GiB free, or its 8 cores and 8 GiB. |
| Processor | 64-bit x86 or Arm. |
| Kubernetes | 1.30 or later. |
| Storage | 36 GiB by default, from the default storage class: 10 for the model, 10 for files, and 8 for each database. |
| Internet | `huggingface.co`, once, for the model. See [without the Internet](#a-cluster-without-the-internet). |

A quota of the project `llm-chat-cpu` must leave room for this.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `llm-chat-cpu`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Private LLM Chat (CPU)**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `llm-chat-cpu` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `llm-chat-cpu.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `model`, `modelFile` | Model, Model file | gemma-4-E2B-it, at a fixed commit and checked by its sum. See [Use another model](#use-another-model). |
   | `cpuCores` | CPU cores | `4` with 6Gi of memory by default, or `8` with 8Gi. You can change it later: the chat is down for a moment. |
   | `modelStorage` | Model volume capacity | `10Gi` by default. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its seven tasks are **Healthy**: `gatewaydb`, `chatdb`, `valkey` and `llamacpp`
start together, then come `litellm`, `chat` and `route`. The task `llamacpp` downloads the model, 3.4 GB.
To see how far it is:

```sh
kubectl logs -n llm-chat-cpu deploy/llama-cpp -c download -f    # the download
kubectl logs -n llm-chat-cpu deploy/llama-cpp -c llama-cpp -f   # the start of llama.cpp
```

## Sign in

Open the output `url`, and sign in with the email and password of the administrator:

```sh
kubectl get secret open-webui-admin -n llm-chat-cpu -o jsonpath='{.data.email}' | base64 -d; echo
kubectl get secret open-webui-admin -n llm-chat-cpu -o jsonpath='{.data.password}' | base64 -d; echo
```

People, sign-ups and the name of Open WebUI are as in
[the other chat's guide](llm-chat.md#sign-in).

## What the chat page leaves out

Each token that the model reads or writes takes time on processors. So this stack starts Open WebUI
without what costs more than it gives here:

| What | Here | Where to change it |
|---|---|---|
| Title of a chat | Its first question. The model is not asked for one. | **Admin Panel > Settings > Interface** |
| Tags and follow-up questions | None | The same |
| Tools, such as the search in notes and past chats | Not sent with a question. They are over 6,000 tokens. | **Builtin Tools** in the model's capabilities, under **Admin Panel > Settings > Models** |
| A file in a chat | The model gets a file of up to 6,000 characters whole. Of a longer one it gets the four parts that fit the question best, and may miss the one with the answer, more so in Korean, Chinese or Japanese: the search is made for English. Either way a question about a file in Korean is over 3,000 tokens, 17 seconds with 4 cores. | **Admin Panel > Settings > Documents** |
| Pictures | Not taken. The model reads text alone. | |

Open WebUI takes these settings at its first start. After that its page is where they change, and a new
version of the stack leaves them as they are.

The model thinks before it answers only when a request asks for it, with
`"chat_template_kwargs": {"enable_thinking": true}`. The answer then begins much later.

## Use the API

The stack shows what a program needs:

| Output | What it is |
|---|---|
| `apiURL` | `http://litellm.llm-chat-cpu.svc:4000/v1`, the address inside the cluster |
| `apiKeySecret` | `llm-chat-cpu/litellm-api-key`, the Secret with a key, under `api-key` |
| `model` | The model's name |

From a pod, with the key in `$KEY`:

```sh
curl http://litellm.llm-chat-cpu.svc:4000/v1/chat/completions \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model": "google/gemma-4-E2B-it-qat-q4_0-gguf", "messages": [{"role": "user", "content": "Hello"}]}'
```

What the key may do, how to give each program one of its own, and LiteLLM's admin page are as in
[the other chat's guide](llm-chat.md#use-the-api), with `llm-chat-cpu` for the project.

A request and its answer have room for 16,384 tokens, which the up to four requests at once share. One
that is longer gets the status 400. Requests that together need more are worked on one after the other.
Tool calls work.

## Use another model

Change `model` and `modelFile` together in the stack's parameters. The chat is down while the new model
is downloaded and loaded. Check these with it:

- **Format.** One file in the GGUF format that the llama.cpp of the stack can run. A model in several
  files does not work.
- **Size.** The file has to fit in the memory of the chosen cores, 6 or 8 GiB, with room for the chats.
  The larger the model, the slower it answers.
- **Version.** Of another model the stack takes the newest commit, and does not check its sum.
- **`modelStorage`.** The models used before stay on the volume. The volume can grow, if its storage
  class allows it, and never shrinks.

For a model that asks for a token, for other sizes, or for a fixed commit, copy the template and change
the values of its task `llamacpp`: they are those of the app
[`llama-cpp`](../../charts/llama-cpp/values.yaml).

## A cluster without the Internet

Only the download of the model needs the Internet. If the cluster reaches a mirror of Hugging Face, copy
the template, and in the values of the task `llamacpp` set `model.endpoint` to its address, such as
`https://hf.example.com`.

## Delete it

Deleting the stack leaves the model, the databases, the files and the passwords in the project
`llm-chat-cpu`, and installing it again uses them. To free the space, delete the PVCs and the
Secrets there. Delete a database's PVC and its Secret together: the password in the Secret is the
one the database was made with.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | The cluster has no shared gateway yet | See [the Git server's guide](git-server.md#troubleshooting). |
| The pod of `llama-cpp` stays `Pending`: `Insufficient cpu` or `Insufficient memory` | No single node has that much free, even if the cluster has it in all | Free it on one node, or choose 4 cores. |
| The container `download` keeps failing | `huggingface.co` cannot be reached, the names of `model` and `modelFile` do not fit together, or the volume is full. Its log says which. | Correct the parameters, or raise `modelStorage`. |
| llama.cpp starts again and again | It cannot run the file, or the memory is not enough for it. Its log says which. | Choose another file, or 8 cores. |
| Answers begin late | The input is long, or others ask at the same time | Start a new chat, shorten the input, or choose 8 cores. |
| A chat fails with `The request is too long for the model` | The chat is longer than the model has room for | Start a new chat. |
| The page opens, but no answer comes, after `scheme` changed | As for the other chat | See [its guide](llm-chat.md#troubleshooting). |
