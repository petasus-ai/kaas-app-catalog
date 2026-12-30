# Distributed Inference Base

The stack template `distributed-inference-base` prepares a cluster for language models that run on two GPUs
or more, with NVIDIA Dynamo. It installs three operators, and no model:

- **Dynamo** splits a model's work: *prefill* workers read the prompts, *decode* workers write the answers.
- **Grove** runs the workers of a model as one unit.
- **KAI Scheduler** gives them their GPUs together: until there are GPUs for one worker of each kind, none
  starts and none holds a GPU.

A cluster takes one, in the project `distributed-inference-base`, and the operators serve every project from
there. Each model is then an app of its own, `dynamo-model`, in the project that uses it.

This page is for the cluster administrator who prepares the cluster, and for the user who installs a model on
it.

## This one, or Distributed Inference

| Stack | What it brings | Take it |
|---|---|---|
| **Distributed Inference Base** | The three operators | For a cluster with several models, or with the stack [LLM Gateway](llm-gateway.md) |
| [Distributed Inference](distributed-inference.md) | The same three operators, one model, a gateway and its database | To try Dynamo with one model, all in one stack |

**A cluster takes one of the two.** Each of the three apps is one per cluster, and the second stack stops at its
first task: `kai` is **Blocked** with `app kai-scheduler may be installed once per cluster`, and the message names
the stack that has it. What runs already goes on as before.

- **You installed this one second:** it has installed nothing. Delete it, or it goes on by itself once the other stack is
  gone. Models of other projects can use the operators of the stack Distributed Inference just as well.
- **You installed Distributed Inference second:** its database runs already, as that task waits for no other. Delete
  the stack, and then [the database](postgresql.md#after-you-delete-the-stack).

To change from Distributed Inference to this one, see [Change to the base](#change-to-the-base).

## When a cluster needs it

Only for models that one server cannot serve well: long prompts, long answers and many users at once. A
model that runs in one pod, with vLLM on one GPU or on several of one node, needs none of this. Install the app
`vllm` for it.

KAI Scheduler looks at every new pod of the cluster, also at those that do not use it. So do not install the
base before you need it.

## What the cluster needs

| What | How much |
|---|---|
| GPU | NVIDIA GPUs, given out by the NVIDIA DRA driver. The base installs without any, but no model starts before there are some: two or more for each. |
| GPU mode | Static: whole GPUs, or MIG devices that the administrator cut beforehand. KAI Scheduler gives out no GPU of a cluster with **dynamic MIG**, and likely none with GPU sharing. Do not turn either on while the base is there. |
| None of its apps yet | A cluster whose add-ons include KAI Scheduler has one already, and cannot take this stack. Nor can one with the app `kai-scheduler`, `grove` or `dynamo`. |
| Kubernetes | 1.34 or later, for the models |
| CPU and memory | About 0.3 CPUs and 1.4 GiB requested |
| Storage | None |
| Pod Security | It runs in a project of the level `restricted` |

Dynamo's images from `nvcr.io` are under the
[NVIDIA Software License Agreement](https://www.nvidia.com/en-us/agreements/enterprise-software/nvidia-software-license-agreement/).
Read it before you offer the service to others. The rest is open source.

## Install

You need the `cluster-admin` role in the cluster. The template is in the App Store when the catalog's GPU switch is on.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Distributed Inference Base**.
2. Click **Install Stack**, enter a name, and choose the workspace `platform-services`, which is there for the services
   of the whole cluster. On a platform without it, choose a workspace of the administrators. If the project
   `distributed-inference-base` does not exist, the stack creates it in that workspace.
3. There are no parameters. Click **Next**, check the summary, and click **Install**.

The stack is ready when its three tasks, `kai`, `grove` and `dynamo`, are **Healthy**. They come one after the other,
in about two minutes.

## Install a model

You need a project with room in its quota for the model, its GPUs included. If the quota limits GPUs by model, you
also need that model's device class.

1. In the App Store, open the app **dynamo-model**, and install it in your project. The app's name in the project, such as
   `qwen3`, is the name of all it makes.
2. Change the values that your model needs:

   | Value | What it is |
   |---|---|
   | `model.id` | The model, by its name on Hugging Face |
   | `model.tokenSecret.name` | A Secret of the project with a token, for a model that asks for one |
   | `model.image` | An image with the model's files, for [a cluster without the Internet](distributed-inference.md#a-cluster-without-the-internet) |
   | `persistence.size` | The volume for the model's files, `40Gi` by default |
   | `persistence.sharedStorageClass` | For workers on several nodes, a storage class with ReadWriteMany |
   | `gpu.count`, `gpu.deviceClass` | GPUs per worker, and which |
   | `prefill.replicas`, `decode.replicas` | The workers of each kind |
   | `extraArgs` | How the model writes tool calls and its reasoning. The default is for Qwen3. |

3. Leave `queue.name` at `dynamo`, the queue the base makes. It has no limit; the project's quota has.

The app installs at once, and the model comes later: it waits for its GPUs, pulls an image of 11 GB, downloads the model and
loads it. With `qwen3` as the app's name:

```sh
kubectl get dynamographdeployment,podgroup -n <project>
kubectl get pods -n <project> -l nvidia.com/dynamo-graph-deployment-name=qwen3
```

The model answers when the `DynamoGraphDeployment` is ready. Its address is in the ConfigMap `qwen3-connection`:
`http://qwen3-frontend.<project>.svc:8000/v1`.

**The model asks for no key**, so only pods of its own project reach it. To put it behind the stack
[LLM Gateway](llm-gateway.md), let that project in with one more NetworkPolicy, and do not turn off the app's own:

```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: qwen3-from-llm-gateway
spec:
  podSelector:
    matchLabels:
      nvidia.com/dynamo-graph-deployment-name: qwen3
      nvidia.com/dynamo-component-type: frontend
  policyTypes: [Ingress]
  ingress:
  - from:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: llm-gateway
      podSelector:
        matchLabels:
          app.kubernetes.io/name: litellm
    ports:
    - port: 8000
```

Then add the model in LiteLLM by its address: see [Add your models](llm-gateway.md#add-your-models). With `limitEgress` on, the
gateway reaches no model of Dynamo until you allow it
([Allow the cluster's models only](llm-gateway.md#allow-the-clusters-models-only)).

Prefill sends its work to decode over the ordinary pod network. For what that means for long prompts, and for RDMA, see
[When to use it](distributed-inference.md#when-to-use-it) and
[Run your own deployment](distributed-inference.md#run-your-own-deployment).

## Change to the base

From the stack Distributed Inference:

1. Delete the `DynamoGraphDeployment`s of other projects, or accept that nothing restores their pods until step 3 is done.
2. Delete the stack Distributed Inference, and wait until it is gone. Its model stops. The model's volume, the database and
   the Secrets stay in its project.
3. Install this stack.
4. Install the app `dynamo-model` in the project `distributed-inference` with the name `model` and the values the stack had. It
   takes the volume that is there, and downloads nothing.

## Delete it

First delete the models of all projects:

```sh
kubectl get dynamographdeployment -A
```

A model that is left keeps its running pods and their GPUs, but nothing restores or changes them, and new pods of it never
start. Its app cannot be deleted either, until the operators are back.

Deleting the stack leaves in the cluster the CustomResourceDefinitions of the three, and the queues
`default-parent-queue`, `default-queue`, `dynamo-default` and `dynamo`. They do nothing by themselves, and a later
installation uses them again. A Secret and two ServiceAccounts of Dynamo stay in the project.

## Limits

- The three operators have one replica each.
- While the pod `admission` of KAI Scheduler is away, Kubernetes makes no new pod in any other project but
  `kube-system`: KAI Scheduler looks at every new pod. The pod comes back by itself.
- No RDMA is set up. The cluster administrator does that with the network and the driver.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | The catalog's GPU switch is off | Ask the operator of the Service Hub |
| The task `kai`, `grove` or `dynamo` is **Blocked**: `may be installed once per cluster` | The cluster has that app already, from the stack the message names or by itself | See [This one, or Distributed Inference](#this-one-or-distributed-inference). |
| All pods of a model stay `Pending`: `No node in the default node-pool has GPU resources` | KAI Scheduler sees no GPU at all | Check that the nodes have the NVIDIA DRA driver, and that the GPU mode is static. |
| They stay `Pending`: `no nodes with enough resources were found` | Too few free GPUs of the class for one worker of each kind | Free GPUs, or lower `gpu.count`. |
