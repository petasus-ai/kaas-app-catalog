# Distributed Inference

The stack template `distributed-inference` serves one language model on two GPUs or more with NVIDIA
Dynamo, and gives programs an API with keys for it:

- **Dynamo** splits the work: *prefill* workers read the prompts, *decode* workers write the
  answers, and you set the number of each. Every worker is vLLM with the whole model. A *frontend*
  takes the requests and passes them on.
- **Grove** runs the frontend and the workers as one unit.
- **KAI Scheduler** gives them their GPUs together: until there are GPUs for one worker of each kind,
  none starts and none holds a GPU.
- **LiteLLM** is the gateway in front: an OpenAI-compatible API, with its own keys and limits, on a
  route of the cluster's shared gateway. The model itself asks for a key too, which LiteLLM has: see
  [The model's own key](#the-models-own-key).
- A **PostgreSQL** database serves LiteLLM.

A cluster takes one, in the project `distributed-inference`. Dynamo, Grove and KAI Scheduler serve the
whole cluster from there. For a cluster with several models, take
[Distributed Inference Base](distributed-inference-base.md) instead: the same three without a model, and each
model is an app of its own. **A cluster takes one of the two.**

This page is for the user who installs the stack and for the cluster administrator who prepares
the cluster.

## When to use it

Splitting pays for long prompts, long answers and many users at once, on a cluster with a fast network
for its GPUs. For a small model or a few users, [Private LLM Chat](llm-chat.md) is simpler and often
faster.

With each request, the prefill worker sends its work to the decode worker, from GPU to GPU. **This
stack sends it over the ordinary pod network (TCP), also between two GPUs of one node.** That serves
short prompts; with long ones the first word comes late, and a request may fail because the transfer
took too long. Use the stack as it is to try Dynamo and to learn its parts. For production, give the
workers RDMA devices in a deployment of your own: see
[Run your own deployment](#run-your-own-deployment).

## What the cluster needs

| What | How much |
|---|---|
| GPU | Two NVIDIA GPUs or more, given out by the NVIDIA DRA driver: one for each worker by default, each with 24 GB of memory or more for the default model, Qwen3-8B. Without a shared storage class, all on one node. |
| GPU mode | Static: whole GPUs, or MIG devices that the administrator cut beforehand. KAI Scheduler gives out no GPU of a cluster with **dynamic MIG**, and likely none with GPU sharing. Do not turn either on while the stack is there. |
| No KAI Scheduler yet | A cluster whose add-ons include KAI Scheduler has one already, and cannot take this stack: two would work against each other. |
| None of its apps yet | The apps `kai-scheduler`, `grove` and `dynamo` are one for a cluster. If one is installed already, by itself or by the stack Distributed Inference Base, the stack stops at it, with only its database installed. |
| GPU driver | 580 or later: Dynamo's vLLM image is built with CUDA 13.2. |
| Kubernetes | 1.34 or later. 1.35 or later for a [model from an image](#a-cluster-without-the-internet). |
| CPU and memory | About 5 CPUs and 21 GiB requested with one worker of each kind. Each more takes 2 CPUs and 8 GiB, and may use 48 GiB. |
| Storage | 64 GiB by default: 40 for the model, and 8 for each of the three database servers. For workers on several nodes, a storage class with ReadWriteMany. |
| Disk of the GPUs' nodes | 11 GB for Dynamo's vLLM image, compressed, and more once unpacked. |
| Internet | `huggingface.co`, once, for the model. See [without the Internet](#a-cluster-without-the-internet). |

A quota of the project `distributed-inference` must leave room for this, the GPUs included. If it
limits GPUs by model, enter that model's device class at the install.

Dynamo's images from `nvcr.io` are under the
[NVIDIA Software License Agreement](https://www.nvidia.com/en-us/agreements/enterprise-software/nvidia-software-license-agreement/),
and the vLLM image holds NVIDIA's container license too. Read them before you offer the service to
others. The rest is open source.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `distributed-inference`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Distributed Inference**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `distributed-inference`
   does not exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `distributed-inference.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `model` | Model | `Qwen/Qwen3-8B` by default. |
   | `gpuCount` | GPUs per worker | `1` by default. Each worker splits a larger model over more, all on one node. |
   | `prefillReplicas`, `decodeReplicas` | Prefill workers, Decode workers | `1` each by default. |
   | `deviceClass` | Device class | `gpu.nvidia.com`, a whole GPU of any model. Name a class such as `b200-180gb.gpu.nvidia.com` to choose the GPU's model, or where the quota limits GPUs by model. |
   | `modelStorage` | Model volume capacity | `40Gi` by default. |
   | `sharedStorageClass` | Shared storage class | Empty: all workers run on one node. For workers on several nodes, a storage class with ReadWriteMany. |
   | `hfTokenSecret` | Hugging Face token Secret | Empty, unless the model needs a token. |
   | `modelImage` | Model image | Empty, unless the model comes from an image. |
   | `workerArgs` | Worker arguments | For Qwen3. Another family of models needs its own. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its seven tasks are **Healthy**: `kai`, `grove` and `dynamo` one after the
other, with `gatewaydb` beside them, then `model`, `litellm` and `route`.

The task `model` takes longest: it pulls a large image, downloads the model and loads it in every
worker. After 15 minutes it may show **Failed**, and the stack **Degraded**, with the message that the
resources were not ready in time. Leave it: the work goes on, and the task turns **Healthy** once the model is
loaded, with the tasks after it. To see how far it is:

```sh
kubectl get pods -n distributed-inference -l nvidia.com/dynamo-graph-deployment-name=model
kubectl logs -n distributed-inference -l nvidia.com/dynamo-component-type=decode -c download -f   # the download
kubectl logs -n distributed-inference -l nvidia.com/dynamo-component-type=decode -c main -f       # the start of vLLM
```

## Use the API

The stack shows what a program needs:

| Output | What it is |
|---|---|
| `url` | The API's address, for programs outside the cluster |
| `apiURL` | `http://litellm.distributed-inference.svc:4000/v1`, the address inside the cluster |
| `apiKeySecret` | `distributed-inference/litellm-api-key`, the Secret with a key, under `api-key`. The key can use the model by the calls below and nothing else. |
| `adminSecret` | `distributed-inference/litellm`, the Secret with the password of LiteLLM's admin page, under `master-key` |
| `model` | The model's name |

With the address in `$URL`:

```sh
KEY=$(kubectl get secret litellm-api-key -n distributed-inference -o jsonpath='{.data.api-key}' | base64 -d)
curl $URL/chat/completions \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model": "Qwen/Qwen3-8B", "messages": [{"role": "user", "content": "Hello"}]}'
```

Without a key the answer is 401.

**The key in `litellm-api-key` may call only the paths under `/v1` that use the models**: chat, completions, responses, messages, embeddings,
rerank, moderations, audio, images and the list of models. Another path answers `403` with `Virtual key is not allowed to call this route`:
for files, batches or realtime audio, make a key on LiteLLM's page under **Virtual Keys**. LiteLLM's pass-throughs, such as `/vllm/` and
`/anthropic/`, answer `404` for every key. This is so from version 1.0.11 of the template on. For more, see
[What is public](llm-gateway.md#what-is-public).

Give each program a key of its own, with its own limits, on LiteLLM's admin page, which has no route.
Run this, open `http://localhost:4000/ui/`, and sign in as `admin` with the master key as the password:

```sh
kubectl get secret litellm -n distributed-inference -o jsonpath='{.data.master-key}' | base64 -d; echo
kubectl port-forward -n distributed-inference svc/litellm 4000
```

The master key can do everything in LiteLLM. Do not give it to programs. Never delete the Secret
`litellm`: its salt key reads what LiteLLM has encrypted in its database.

## The model's own key

From version 1.0.12 of the template on, the model asks for a key of its own, in the Secret
`distributed-inference/model`, under `api-key`. LiteLLM uses it, and programs do not need it. A small proxy in the
frontend's pod, HAProxy, checks it. For what is open to whom, and how to change the key, see
[The model's key](distributed-inference-base.md#the-models-key).

At the change from an older version, the stack first updates the model and then LiteLLM. The workers run on. The API is
down while the frontend's one pod is replaced, and answers 401 from then until LiteLLM has the key. Choose a quiet hour.

## See the parts work together

One resource describes the whole model, and Dynamo makes the rest from it:

```sh
kubectl get dynamographdeployment,podcliqueset,podgang,podgroup -n distributed-inference
```

| Resource | Whose | What it says |
|---|---|---|
| `DynamoGraphDeployment` | Dynamo | The frontend, the workers and how many. Ready when all are. |
| `PodCliqueSet`, `PodGang` | Grove | The same as one unit |
| `PodGroup` | KAI Scheduler | The pods that get their place together, and their queue |

Send a request, then look at the workers. The prefill worker and one of the decode workers each have a
line `request completed` for it:

```sh
kubectl logs -n distributed-inference -l nvidia.com/dynamo-component-type=prefill -c main --tail=5
kubectl logs -n distributed-inference -l nvidia.com/dynamo-component-type=decode -c main --tail=5
```

The pods wait for GPUs in the queue `distributed-inference`, a child of `dynamo-default`. It has no
limit. The app `dynamo-model`, which the stack installs as the release `model`, makes both the queue and the
`DynamoGraphDeployment`. To share the GPUs with other teams, give each a queue with its own quota: see
[KAI Scheduler's documents](https://github.com/kai-scheduler/KAI-Scheduler/tree/v0.22.0/docs/queues).

## Change it

Change the parameters of the stack:

- **More workers.** Raise `prefillReplicas` for long prompts, `decodeReplicas` for long answers and
  many requests at once.
- **Another model.** Change `model`, and with it `workerArgs`: they tell Dynamo how the model writes a
  tool call and its reasoning. `--dyn-tool-call-parser` and `--dyn-reasoning-parser` take the names in
  [Dynamo's documents](https://docs.nvidia.com/dynamo/). For a larger model, raise `gpuCount` and
  `modelStorage`. The models used before stay on the volume.
- **Workers on several nodes.** Set `sharedStorageClass`. The model is downloaded again, to a new volume. The
  old one, `model-models`, stays until you delete its PVC.
- **Token.** For a model that asks you to accept its terms, make a token on Hugging Face, put it in
  a Secret of the project, and choose the Secret in `hfTokenSecret`:

  ```sh
  kubectl create secret generic hf-token -n distributed-inference --from-literal=token=<token>
  ```

  At a first install, create the project `distributed-inference` before this, in the stack's
  workspace.

Another number of workers leaves the others alone. For any other change, Grove replaces the workers, one
of each kind at a time and the old one first. That needs no free GPU, but with one worker of a kind the
API is down until the new one has loaded the model.

## Run your own deployment

Dynamo, Grove and KAI Scheduler serve every project. Write a `DynamoGraphDeployment` in a project of
yours, with what the catalog leaves out, such as a planner that changes the number of workers. For another
model like the stack's, install the app `dynamo-model`: see
[Install a model](distributed-inference-base.md#install-a-model). It has values for RDMA devices and for one worker over
several nodes too, which we have not tested: see
[How the model is spread](distributed-inference-base.md#how-the-model-is-spread). To write your own, begin with the stack's:

```sh
kubectl get dynamographdeployment model -n distributed-inference -o yaml
```

Name its queue in the annotation `nvidia.com/kai-scheduler-queue`; without one it is the queue `dynamo`.
Ask for GPUs with a `ResourceClaimTemplate`, as the stack does. Dynamo's frontend and workers ask for no key:
let a proxy like the stack's ask for it, and close their other ports with NetworkPolicies like the stack's `model` and
`model-api`. Dynamo's documents on
[disaggregated serving](https://docs.nvidia.com/dynamo/) say what RDMA needs. RDMA takes the capability
`IPC_LOCK`, which the Pod Security levels `baseline` and `restricted` forbid.

## A cluster without the Internet

Only the model comes from the Internet. Put it in an image, in a registry the cluster reaches. On a
machine with the Internet:

```sh
hf download Qwen/Qwen3-8B --local-dir models && rm -rf models/.cache
printf 'FROM scratch\nCOPY models /models\n' > Dockerfile
docker build -t harbor.example.com/models/qwen3-8b:1 .
docker push harbor.example.com/models/qwen3-8b:1
```

At the install, enter that image in `modelImage`, and keep the model's name in `model`. Nothing is
downloaded then, there is no model volume, and the workers may run on any node. The nodes need
Kubernetes 1.35 and containerd 2.1 or later.

## Delete it

Before you delete the stack, delete the `DynamoGraphDeployment`s of other projects: once the stack is
gone, their pods run on, but nothing restores them, and pods that wait for KAI Scheduler never start.

```sh
kubectl get dynamographdeployment -A
```

Deleting the stack leaves in the project `distributed-inference` the model's volume, the database, with
LiteLLM's keys and limits, and the Secrets. Installing it again picks them up: nothing is downloaded, and the
keys work as before. To free the space, delete the PVCs and the Secrets there, and
[the database](postgresql.md#after-you-delete-the-stack), which runs on until then.

In the cluster, the CustomResourceDefinitions stay, and the queues `default-parent-queue`,
`default-queue`, `dynamo-default` and `dynamo`.

## Limits

- LiteLLM, the frontend and the three operators have one replica each.
- While the pod `admission` of KAI Scheduler is away, Kubernetes makes no new pod in any other project
  but `kube-system`: KAI Scheduler looks at every new pod. The pod comes back by itself.
- LiteLLM counts limits in its memory: they begin again when it restarts.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | The catalog's GPU switch is off, or the cluster has no shared gateway yet | Ask the operator of the Service Hub about the switch. For the gateway, see [the Git server's guide](git-server.md#troubleshooting). |
| The task `kai`, `grove` or `dynamo` is **Blocked** or **Failed**, and names another release | The cluster has that app already, by itself or from the stack Distributed Inference Base | Delete this stack and [its database](postgresql.md#after-you-delete-the-stack), and install the app `dynamo-model` on the operators there are: see [Install a model](distributed-inference-base.md#install-a-model). |
| All pods of the model stay `Pending`: `no nodes with enough resources were found` | No node has enough free GPUs of the class. Without a shared storage class, one node needs them for all workers. | Free GPUs, lower `gpuCount`, or install with a shared storage class. |
| The task `model` is **Failed**: `were not ready 15m0s after Helm installed them` | The image, the download or the loading takes longer than the platform waits for an app | Nothing, while the pods make progress: see [Install](#install). |
| They stay `Pending` though GPUs are free | The cluster uses dynamic MIG or GPU sharing | Ask the cluster administrator to set the GPU mode back to static. |
| Some workers run, others stay `Pending` | KAI Scheduler starts the model with one worker of each kind, and the others when there are GPUs | Free GPUs, or lower the number of workers. |
| The container `download` keeps failing with 401 or 403 | The model needs a token, or its terms are not accepted | Accept them on Hugging Face, and set `hfTokenSecret`. |
| The stack cannot be deleted: the task `model` waits for a Job `model-cleanup` | The apps `dynamo` or `grove` do not run, so nothing removes the model's pods | Start them again. |
| It fails with `No space left on device` | The model is larger than the volume | Raise `modelStorage`, if the storage class allows it. |
| A worker restarts with `CUDA out of memory` | The model does not fit the GPU | Raise `gpuCount`, or choose a smaller model. |
| A worker restarts with `unrecognized arguments` | `workerArgs` has an argument that vLLM and Dynamo do not know | Correct it. |
| The first word comes late, or a long prompt fails | The transfer from prefill to decode goes over TCP | See [When to use it](#when-to-use-it). |
| The hostname does not resolve, or `route` fails | As for the Git server | See [its guide](git-server.md#troubleshooting). |
