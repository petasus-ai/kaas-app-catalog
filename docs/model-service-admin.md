# Model Service for Administrators

The model service gives the people of a cluster language models that run in the cluster, at one address, with a key and a monthly
limit for each program. It is made of parts of this catalog and of the console:

- The stack **LLM Gateway** is the address. Its **LiteLLM** checks the key and the limit of each call, and sends the call on to the model.
- Each **model** is an app, such as `vllm`, in a project with GPUs.
- The **registration controller** of the platform, `model-registrar`, finds the models, tests them, and adds them to LiteLLM.
- An **approval list**, the `ModelGateway`, says whose models it may add.

This page is for the administrator of a cluster who installs the model service and runs it. You need the `cluster-admin` role, and
`kubectl` on your computer: the console has no pages for the models, the keys or the usage yet.

## Before you begin

The platform must have the registration controller. An older console has none:

```sh
kubectl get crd modelgateways.models.petasus.io modelservices.models.petasus.io
kubectl get deployment model-registrar -n petasus-system
```

If one of them is not found, you can still use the gateway: add each model in LiteLLM by hand, as [Add your models](llm-gateway.md#add-your-models)
says. What this page says about `ModelGateway` and `ModelService` is not for you then.

The models need NVIDIA GPUs, given out by the NVIDIA DRA driver, and a GPU driver of 580 or later on the nodes.

## What to install once, and in which order

| Order | What | Project | Why |
|---|---|---|---|
| 1 | The app `cloudnative-pg` | `cloudnative-pg` | It runs the databases of the gateway. Without it, the template of the gateway is not in the App Store. See [Before the first of these stacks](postgresql.md#before-the-first-of-these-stacks). |
| 2 | The stack **LLM Gateway** | `llm-gateway` | The address, the keys and the limits. See [its guide](llm-gateway.md#install). |
| 3 | The `ModelGateway` | none | It opens the gateway to the models of the projects you name. See [The approval list](#the-approval-list). |
| 4, if you need it | The stack **Distributed Inference Base** | `distributed-inference-base` | Only for models that one server cannot serve well. See [When a cluster needs it](distributed-inference-base.md#when-a-cluster-needs-it). |

**Choose the workspace `platform-services` for all of them.** The platform makes this workspace for what is installed once in a cluster and
used by all. It cannot be deleted. That matters: deleting a workspace deletes its projects, and with the project `llm-gateway` would go
everybody's keys and limits. On a platform without it, choose a workspace of the administrators.

Do not use `system-workspace` instead: the platform refuses the public addresses of its projects.

**Let only administrators into the project `llm-gateway`.** Its Secrets hold LiteLLM's master key and the key that adds models. Whoever reads
one of them can make LiteLLM send its secrets to an address of their own.

Of the parameters of LLM Gateway, look at these two before you install it:

| Parameter | Why it matters here |
|---|---|
| `budgetTimezone` | The months of the limits begin at midnight in this time zone. |
| `limitEgress` | On, LiteLLM reaches the models of the app `vllm` in any project, and nothing else: no provider outside, and no model of Dynamo. See [Allow the cluster's models only](llm-gateway.md#allow-the-clusters-models-only). |

## The approval list

The `ModelGateway` says whose models the gateway offers. There is one in a cluster, with the name `default`. Without it, no model is
registered. Make it after the stack LLM Gateway is **Healthy**. Save this as `model-gateway.yaml`:

```yaml
apiVersion: models.petasus.io/v1alpha1
kind: ModelGateway
metadata:
  name: default
spec:
  # The stack's output publicApiURL. Leave the line out if the API is not public.
  publicURL: https://llm-gateway.example.com/litellm/v1
  projects:
  - name: ml-team
```

```sh
kubectl apply -f model-gateway.yaml
kubectl describe modelgateway default
```

| Field | What it is |
|---|---|
| `publicURL` | The address that people outside the cluster call. It must begin with `https://` and end in `/v1`: leave it out where the gateway has only `http`. |
| `projects` | The projects whose models are registered, up to 1,000. An empty list approves none. |
| `allProjects` | `true` approves every project. Leave `projects` out then: the two cannot be set together. |
| `litellm.project`, `litellm.name` | Which LiteLLM is the gateway: `llm-gateway` and `litellm` by default, as the stack makes it. |

The condition `Ready` in the output says whether the controller can use the gateway:

| Reason | What it means | What to do |
|---|---|---|
| `Connected` | The gateway takes models | Nothing |
| `GatewayUnreachable` | LiteLLM does not answer, or its project is not the one it was | See the pods: `kubectl get pods -n llm-gateway`. The message says if it is about the project. |
| `GatewayUnauthorized` | LiteLLM does not know the controller's key | Wait five minutes: LiteLLM's project makes the key again by itself. If it stays, see that the Secret `litellm-registration-key` is there, and upgrade an older LLM Gateway. |

**A name stands for one project.** The controller keeps the ID of the project it first finds under a name, in `status.projects`. A project that is
deleted and made again under the same name is another project, perhaps of other people, and is not approved. If you mean the new one,
give its ID:

```sh
kubectl get namespace ml-team -o jsonpath='{.metadata.uid}'; echo
```

```yaml
  projects:
  - name: ml-team
    uid: 0b9f6a52-6f0c-4b57-9a35-0c1f6d3f7a11
```

The same is true for the gateway's own project: if you made the `ModelGateway` before the project `llm-gateway`, or made that project again,
write its ID in `spec.litellm.uid`.

**To take a project off**, delete its line and apply the file. The gateway stops offering its models within a minute. The models themselves run on,
and keep their GPUs.

An approval is for a whole project, not for one model. Whoever may install apps in an
approved project can offer a model to everyone who has a key for it.

## Install a model

You need a project with room in its quota for the GPUs, and its name on the approval list.

1. In the App Store, open the app **vllm**, and install it in the project. The app's name there, such as `qwen3`, is part of the name that people
   call.
2. Change these values:

   | Value | What it is |
   |---|---|
   | `gateway.register` | `true`. It is `false` by default, and the model is not offered then. |
   | `networkPolicy.sameProject` | `false`, so that nobody goes past the gateway and its limits. With `true`, the pods of the project also reach the model directly. |
   | `model.id` | The model, by its name on Hugging Face |
   | `model.kind` | `chat`, or `embedding` |
   | `model.tokenSecret.name` | A Secret of the project with a token, for a model that asks for one |
   | `model.image` | An image with the model's files, for a cluster without the Internet. It needs Kubernetes 1.35 or later. |
   | `persistence.size` | The volume for the model's files, `40Gi` by default |
   | `gpu.count`, `gpu.deviceClass` | How many GPUs, all of one node, and which, such as `h100-80gb.gpu.nvidia.com`. Where a quota limits GPUs by model, the default `gpu.nvidia.com` is refused. |
   | `maxModelLen` | The longest request with its answer, in tokens. `auto` takes what the GPU's memory holds. |
   | `extraArgs` | How the model writes tool calls and its reasoning. The default is for Qwen3: change it for another model. |

3. Wait until the model is `Ready`. The first start downloads the model, which can take long:

   ```sh
   kubectl get modelservice -A
   ```

4. Call it by the name in the column `Call name`, `<project>/<app>`. With a key in `$KEY`, from a pod of the cluster:

   ```sh
   curl http://litellm.llm-gateway.svc:4000/v1/chat/completions \
     -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
     -d '{"model": "ml-team/qwen3", "messages": [{"role": "user", "content": "Hello"}]}'
   ```

A model that needs several servers is the app `dynamo-model`. **It is not registered by itself**, and asks for no key: let the gateway in and add the
model by hand, as [Install a model](distributed-inference-base.md#install-a-model) says there.

To add a model to the catalog itself, with settings tested on a GPU, see [Adding a model](authoring-models.md).

## How a model gets registered

The controller looks every 15 seconds. For each app that offers a model, it checks the address and the key, writes a `ModelService` of the app's name
in the project, waits until the model answers, adds it to LiteLLM, and calls it once through the gateway. After that it calls each model again every
five minutes.

- **Nobody else can write a `ModelService`.** To change a model, change its app.
- **It keeps LiteLLM right.** If someone changes or deletes a registered model on LiteLLM's page, the controller puts it back. So do not edit these
  models there.
- **Each registered model has a price**, $1 for a million tokens, of the question and of the answer. It is no real price: it makes
  [limits in tokens](#limits-in-tokens) possible.
- **It takes 50 models of a project at most.**

See the state of all models, and the reason for one:

```sh
kubectl get modelservice -A
kubectl describe modelservice qwen3 -n ml-team
```

The people of a project see the same as events of the model's Deployment.

| Phase | What it means | What to do |
|---|---|---|
| `Preparing` | The model is being downloaded or loaded, or is being added to the gateway | Wait. For the download: `kubectl logs -n <project> deploy/<app> -c download -f` |
| `TakingLong` | The same, for more than an hour | See the pod: `kubectl describe pod -n <project> -l app.kubernetes.io/instance=<app>`, and the log of the download. A very large model may only need more time. |
| `Ready` | A call through the gateway was answered | Nothing |
| `NotApproved` | The project is not on the approval list | Add it. If its name is there, the project was made again: see [The approval list](#the-approval-list). |
| `Rejected` | The app offers something that is not allowed, or the engine cannot run the model | See [Why a model is rejected](#why-a-model-is-rejected). |
| `TestFailed` | The model answers, but not through the gateway | Read the message. If it stays for more than some minutes, look at the network policies of the project. |
| `DownloadStalled` | The download stopped | It tries again by itself. Look at the connection to Hugging Face, the token, and the space on the volume. |
| `NotResponding` | A registered model does not answer any more. It stays registered, and calls to it fail. | It is normal while an upgrade or a node's maintenance replaces the pod. Otherwise see the pod and `kubectl logs -n <project> deploy/<app>`. |
| `Stopped` | The Deployment has no replicas | See [Stop a model for a while](#stop-a-model-for-a-while). |
| `KeyMismatch` | The model's server does not take the key in its Secret, such as after someone changed the Secret | Start the model again: `kubectl rollout restart deployment <app> -n <project>` |
| `GatewayUnreachable`, `GatewayUnauthorized` | The model is well, the gateway is not | See the condition of the `ModelGateway`, in [The approval list](#the-approval-list). |

### Why a model is rejected

| Reason | What to do |
|---|---|
| `ModelNotSupported` | The engine cannot run this model with these values. The message has what the engine says. Take another model or another version of the app, or correct `extraArgs`. |
| `NameTaken` | LiteLLM has a model of that name that someone added by hand, or one with a name such as `*`, which covers all. Delete that one in LiteLLM, or give the app another name. |
| `InvalidKey`, `NoKey`, `InvalidKeySecret` | The key in the app's Secret has to be 8 to 512 letters, digits and `- . _ ~ + =`, under `api-key`. |
| `NoSuchModel` | The server has no model of the name the app gives. |
| `InvalidAddress`, `AddressOfAnotherProject`, `NoSuchService`, `ServiceOfAnotherApp`, `NoSuchPort` | A model's address has to be a Service of its own app in its own project. The app `vllm` always gives that: somebody changed the ConfigMap `<app>-connection`, or wrote one. Upgrade the app, or delete what was written. |
| `InvalidModelName`, `InvalidModelType` | The name or the kind that the ConfigMap gives is not one the platform takes. For the app `vllm`, correct `model.id`, `model.servedName` or `model.kind`. |

If a change to a model that is registered breaks a rule, the gateway goes on with the values from before, as long as they still work, and the
condition `Accepted` is `False` and says why.

## Teams and keys

Give each program or person a key of its own. A team holds the keys of a group together, with the models they may use and a limit for all of
them. You make both in LiteLLM, on its page under **Virtual Keys** and **Teams**, or with its API. Neither is open to the outside: run this on your
computer, and leave it running.

```sh
kubectl port-forward -n llm-gateway svc/litellm 4000
```

The page is at `http://localhost:4000/litellm/ui/`. [Sign in](llm-gateway.md#sign-in) says how to get the password. In another terminal:

```sh
MASTER=$(kubectl get secret litellm -n llm-gateway -o jsonpath='{.data.master-key}' | base64 -d)

# A team that may use one model, with 100 million tokens a month for all its keys. The answer has its team_id.
curl http://localhost:4000/team/new \
  -H "Authorization: Bearer $MASTER" -H "Content-Type: application/json" \
  -d '{"team_alias": "search", "models": ["ml-team/qwen3"], "max_budget": 100, "budget_duration": "1mo"}'

# A key of that team, with 20 million tokens a month. The answer has the key, once.
curl http://localhost:4000/key/generate \
  -H "Authorization: Bearer $MASTER" -H "Content-Type: application/json" \
  -d '{"key_alias": "search-indexer", "team_id": "<team_id>", "models": ["ml-team/qwen3"],
       "max_budget": 20, "budget_duration": "1mo", "rpm_limit": 60}'
```

- **Always give `models`.** A key or a team with an empty list may use every model of the gateway, also those you add later.
- **A key of a team can use the team's models at most**, whatever its own list says.
- **Nobody can read a key again.** If one is lost or leaks, delete it and make another. The new one starts with its whole limit.
- `rpm_limit` and `tpm_limit` limit the calls and the tokens in a minute, so that one program cannot take a model for itself.
- **Do not hand out the key in the Secret `litellm-api-key`.** It has no limit and may use every model. It is for a first test.
- Teams and their budgets are in the free LiteLLM. That a team has an administrator of its own, and that a key is renewed in place, are not: they
  need LiteLLM's paid license.

### Limits in tokens

LiteLLM counts money, not tokens. As each registered model costs $1 for a million tokens, a budget of 20 is a limit of **20 million tokens**,
questions and answers together.

- With `"budget_duration": "1mo"`, the limit starts again on the 1st, at midnight in the time zone `budgetTimezone`.
- When it is used up, the calls get the status `422` with `budget_exceeded` until then, or until you raise it.
- Many calls at once can be refused a little before the limit, as each holds the most it can cost while it runs. See
  [Set budgets](llm-gateway.md#set-budgets).

To raise a limit, and to see what is used:

```sh
curl http://localhost:4000/key/update \
  -H "Authorization: Bearer $MASTER" -H "Content-Type: application/json" \
  -d '{"key": "<key>", "max_budget": 40}'

curl "http://localhost:4000/key/info?key=<key>" -H "Authorization: Bearer $MASTER"
```

In the answer, `spend` is what the key has used since its limit last started again: `3.2` is 3.2 million tokens. The page shows the same.

**Do not mix the cluster's models and outside ones under one budget.** Outside models cost real dollars, and both add up in one number that then
means neither. Give a program that needs both two keys.

## What a client can call

| Address | For |
|---|---|
| `http://litellm.llm-gateway.svc:4000/v1` | Programs in the cluster, in any project |
| `https://llm-gateway.<domain>/litellm/v1` | Programs outside, if the stack's `publishApi` is on. It is the stack's output `publicApiURL`. |

From outside, only these paths are open, for every key. The key in the Secret `litellm-api-key` may call only these inside the cluster too:

| Calls | Paths |
|---|---|
| Chat and text | `/v1/chat/completions`, `/v1/completions`, `/v1/responses`, `/v1/messages` |
| Search | `/v1/embeddings`, `/v1/rerank` |
| Checks of content | `/v1/moderations` |
| Audio | `/v1/audio/speech`, `/v1/audio/transcriptions` |
| Images | `/v1/images/generations`, `/v1/images/edits` |
| The models of the key | `/v1/models` |

What a model answers to depends on the model: one of the kind `embedding` does not chat. The keys that you make may call more paths inside the cluster.
[What is public](llm-gateway.md#what-is-public) has the details.

## Add a model from outside

A model of a provider, such as OpenAI or Anthropic, or a server outside the cluster is added by hand, and the approval list has no say in it:

1. In LiteLLM, open **Model Management**, and click **Add Model**. Choose the provider, and enter the model's name and the provider's key.
2. Give it a name without a `/`, such as `gpt-large`. Names of the form `<project>/<app>` are for the cluster's models. Do not add a model
   named `*`: no model of the cluster can be registered beside it.
3. Set its prices if LiteLLM does not know the model, or no budget ever stops it.
4. Add the model to the `models` of the keys or teams that may use it.

LiteLLM must reach the provider. With `limitEgress` on it does not, until you
[allow the address](llm-gateway.md#allow-the-clusters-models-only). What people write to such a model leaves the cluster.

## Back up

**Nothing is backed up until you set it up.** What there is to keep:

| What | What it holds | How to keep it |
|---|---|---|
| The database `litellm-db` | The keys, the teams, the limits, what is used, the models added by hand | A backup to an S3 store, below |
| The Secret `litellm` | The master key, and the `salt-key` that the providers' keys in the database are encrypted with | A copy in a safe place. **Without the `salt-key`, the providers' keys in a backup cannot be read.** |
| The Secrets `litellm-api-key`, `langfuse` and `langfuse-api-key` | The first keys of the gateway and of Langfuse, and what Langfuse encrypts with | A copy in a safe place |
| The `ModelGateway` | The approval list | The file you applied, in Git |
| The database `langfuse-db`, and the volumes of ClickHouse and SeaweedFS | The traces and Langfuse's accounts | Only if you need them. The three belong together, and the catalog has no backup for the two volumes. |

The `ModelService`s need no backup: the controller makes them again from the apps. Nor do the models' files, which can be downloaded again.

To back up LiteLLM's database, you need an S3 store outside the cluster, with a bucket.

1. Make a Secret with the store's key:

   ```sh
   kubectl create secret generic backup-s3 -n llm-gateway --from-literal=accessKey=... --from-literal=secretKey=...
   ```

2. In **App Store Management > Stack Templates**, open the version of `llm-gateway` that your stack has, and click **Edit as New Version**. Give it a
   version between this one and the catalog's next, such as `1.0.12-backup.1` after `1.0.11`.
3. In the task `gatewaydb`, add this to the values:

   ```yaml
   backup:
     enabled: true
     endpoint: https://s3.example.com   # empty for AWS
     region: us-east-1
     bucket: backups                    # it must be there already
     secret: backup-s3
     schedule: "0 0 2 * * *"            # 2:00 every night, UTC. The first number is the seconds.
     retention: 14d
   ```

4. Click **Check**, then **Release**. Open the stack, click **Edit Parameters**, choose the new version, and save.

The servers of the database restart one after another. The first whole copy comes at the next time of the schedule: until then there is nothing to
restore. See that it came:

```sh
kubectl get backups.postgresql.cnpg.io -n llm-gateway
```

**A later version from the catalog does not have your change.** Make it again in a new version of that one before you upgrade, or the backups stop.

## Restore

A backup is always restored into a new database beside the old one, which stays as it is. **We have not tried these steps as a whole:** try them on
a test cluster before you need them.

1. Make a new version of the template, as above. The task `gatewaydb` cannot get another release name, so put a new task in its place, with
   the name `restoreddb`: a copy of `gatewaydb` with the release name `litellm-db-2`, and `litellm-db-2-connection` in place of
   `litellm-db-connection` in its outputs. Keep its `backup`, and add:

   ```yaml
   restore:
     from: litellm-db
     targetTime: "2026-01-31 14:00:00+00"   # leave it out for the last moment there is
   ```

2. In the task `litellm`, write `restoreddb` in place of `gatewaydb`, in `dependsOn` and in the values under `database`.
3. **Check** and **Release** it, and change the stack to it with **Edit Parameters**.
4. When all is well, delete the old database: see [After you delete the stack](postgresql.md#after-you-delete-the-stack). It runs on until then.

What was made after the moment you restored is gone: keys, teams, models added by hand, and what was used. The controller's key comes back
within five minutes, and the cluster's models after that, without your help.

**On a new cluster**, make the project `llm-gateway` and the Secrets of the table first, with the labels and annotations they had, and then install the
stack from the version with `restore`. In the file of the `ModelGateway`, take out each `uid`: the projects have others there.

## Upgrade

Do one part at a time, and wait until it is **Healthy** and the models are `Ready` before the next.

| What | How | What people notice |
|---|---|---|
| LLM Gateway | Open the stack, click **Edit Parameters**, and choose the new version. First read the parts "Upgrade from" of [its guide](llm-gateway.md), and [make your own changes again](#back-up). | Calls go on: the pods of LiteLLM are replaced one after another, and each ends its answers first. |
| A model | Upgrade the app to the new version, or change its values | **The model is away** until the new pod has loaded it, from minutes to an hour. Do it when few people use it. |
| The console | As the platform's own guide says | Calls go on. While `model-registrar` is replaced, no model is added or taken away. |

A model has one pod, as it holds its GPUs. For no break, install the new version as a second app with another name, if there are GPUs for both, let
people change to the new name, and delete the first.

## Stop a model for a while

To give the GPUs to something else and keep the model's files:

```sh
kubectl scale deployment <app> -n <project> --replicas=0
```

The model takes no new call, and the pod goes when the answers it has begun are out, after ten minutes at most. Its phase is `Stopped`. It stays registered,
and calls to it fail. Start it with `--replicas=1`. An upgrade of the app, or a change of its values, starts it too.

Before you drain a node, look which models run on it. They stop the same way, and start on another node only if it has free GPUs of the kind, and if the
volume can move there:

```sh
kubectl get pods -A -o wide --field-selector spec.nodeName=<node> -l app.kubernetes.io/name=vllm
```

## Delete it, and what stays

**A model:** delete its app. The gateway stops offering it within about a minute. These stay in the project:

| What stays | Delete it with |
|---|---|
| The volume with the model's files | `kubectl delete pvc <app>-models -n <project>` |
| The Secret with the model's key | `kubectl delete secret <app> -n <project>` |

An app of the same name installed again uses both. The name also stays in the `models` of keys and teams: a new model of that name is open to them.

**The whole service:** go in this order.

1. Delete the models' apps in all projects, and wait until `kubectl get modelservice -A` shows none.
2. Delete the `ModelGateway`: `kubectl delete modelgateway default`. Do not begin with it: nothing takes the models out of the gateway after that.
3. Delete the stack LLM Gateway. The databases run on, and the volumes and the Secrets stay: see [Delete it](llm-gateway.md#delete-it).
4. If it is there, delete Distributed Inference Base, as [its guide](distributed-inference-base.md#delete-it) says.
5. Leave the app `cloudnative-pg` where it is, as long as any database of any stack is there.

The workspace `platform-services` stays: it cannot be deleted.

## What is not possible yet

- **No pages in the console** for the models, the approval list, the keys and the usage. You use `kubectl` and LiteLLM's page.
- **People cannot get a key by themselves.** The administrator makes each one.
- **No approval of a single model.** You approve a project with all its models.
- **One pod for a model.** It does not grow with the calls, and it is away while the pod is replaced. A second app of the same model is a second model,
  with a name of its own.
- **Models of the app `dynamo-model` are not registered by themselves.**
- **No ready apps of single models.** You choose the model, the GPUs and the arguments of `vllm` yourself.
- **Each app downloads its model.** There is no store of models for the whole cluster.
- **No backup without a version of the template of your own.**
- **No message when a model fails.** Look at the phases, or watch the metrics: see [Monitoring the apps](monitoring.md).

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| **LLM Gateway** is not in the App Store | `cloudnative-pg` is not installed, or was installed a moment ago | Install it, and wait ten minutes. |
| `kubectl get modelservice -A` does not show a model | `gateway.register` is not `true` | Change the value of the app. |
| It shows no model at all | There is no `ModelGateway`, or the controller does not run | `kubectl get modelgateway`, and `kubectl logs -n petasus-system deploy/model-registrar` |
| All models are `GatewayUnreachable` or `GatewayUnauthorized` | It is about the gateway, not the models | See the condition of the `ModelGateway`, in [The approval list](#the-approval-list). |
| A model is `NotApproved`, and its project is on the list | The project was deleted and made again | Give its new ID as `uid`. See [The approval list](#the-approval-list). |
| The pod of a model stays `Pending` | No free GPU of that kind, no volume, or a quota that refuses the GPU | `kubectl describe pod -n <project> -l app.kubernetes.io/instance=<app>`. Where the quota limits GPUs by model, set `gpu.deviceClass` to that model's class. |
| There is no pod at all | The project's quota refuses it, such as for its memory | `kubectl describe replicaset -n <project> -l app.kubernetes.io/instance=<app>` |
| A program gets `401` | The key is wrong or deleted | Give it a new one. |
| A program gets `403` with `Virtual key is not allowed to call this route` | It uses the key of `litellm-api-key` for another path | See [What a client can call](#what-a-client-can-call). |
| A program gets an error that names the model | The name is not `<project>/<app>`, or the key may not use the model | Ask `/v1/models` with the same key: it lists what the key may use. |
| A program gets `422` with `budget_exceeded` | The limit of the key or of its team is used up | Wait for the 1st, or raise it. See [Limits in tokens](#limits-in-tokens). |
| A limit never stops a program | Its model has no price, as one added by hand can have | Set the prices in LiteLLM. |
| A change of a registered model on LiteLLM's page is gone | The controller puts back what the app says | Change the app. |
| `only the registration controller writes a ModelService` | Somebody tried to change one | Change the model's app. |
| `is built in and cannot be deleted` | `platform-services` holds what the cluster shares | Delete the single stacks in it. |

For the gateway itself, see [its troubleshooting](llm-gateway.md#troubleshooting).
