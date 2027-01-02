# Model Service for Administrators

The model service gives the people of a cluster language models that run in the cluster, at one address, with a key and a monthly
limit for each program. It is made of parts of this catalog and of the console:

- The stack **LLM Gateway** is the address. Its **LiteLLM** checks the key and the limit of each call, and sends the call on to the model.
- Each **model** is an app, such as `vllm`, in a project with GPUs.
- The **registration controller** of the platform, `model-registrar`, finds the models, tests them, and adds them to LiteLLM.
- An **approval list**, the `ModelGateway`, says whose models it may add.

This page is for the administrator of a cluster who installs the model service and runs it. You need the `cluster-admin` role. Most of it is
done in the console. For some steps you need `kubectl` on your computer.

| Where in the console | What it is for |
|---|---|
| Cluster > **Model Services** > **Status** | The state of the service, and what needs an action |
| Cluster > **Model Services** > **Model Management** | The models of all projects, the approval list, the approvals of single models and of their own code, and the external API connections |
| Cluster > **Model Services** > **AI Storage** | [The shared storage for the KV caches of the models](#ai-storage-for-the-kv-cache) |
| Cluster > **Model Services** > **Guardrails** | What is looked for in questions and answers, what is done with it, and what was found |
| Cluster > **Model Services** > **Settings** | Starting the service, its public address, and its components |
| Cluster > **Nodes** > **GPU Nodes** | Where the GPUs are used, what is free, and [broken GPUs](#when-a-gpu-breaks) |
| Cluster > **Cluster Settings** > **Resource Unit Prices** | What a CPU, memory, a GPU and storage cost |
| Cluster > **Cluster Settings** > **Backup** | The backups of the databases, the keys and the settings, and their restore |
| Workspace > **Model Services** | For the people who use models: **Status**, **Playground**, **API Keys**, **Services**, **Request Log**, **Usage** and **Usage Limits** |
| App Store > **Models** | The models to install, and **Import Model** for others |

## Before you begin

The platform must have the registration controller. An older platform has neither it nor the pages above:

```sh
kubectl get crd modelgateways.models.petasus.io modelservices.models.petasus.io
kubectl get deployment model-registrar -n petasus-system
```

If one of them is not found, you can still use the gateway: add each model in LiteLLM by hand, as [Add your models](../stacks/llm-gateway.md#add-your-models)
says. What this page says about `ModelGateway` and `ModelService` is not for you then.

The models need NVIDIA GPUs, given out by the NVIDIA DRA driver, and a GPU driver of 580 or later on the nodes.

## What to install once, and in which order

Open **Model Services** > **Settings** of the cluster. The page checks what the cluster has, such as nodes, room, a storage class, quotas and a
public address, and links to the page where what is missing is mended. Then click **Start Model Service**. It asks who can call the service, how
its databases are kept, and [which projects may offer models](#the-approval-list), and does these steps by itself, with your rights:

| Step | What | Project | Why |
|---|---|---|---|
| 1 | The app `cloudnative-pg` | `cloudnative-pg` | It runs the databases of the gateway. |
| 2 | The template of the stack | none | The App Catalog makes it once `cloudnative-pg` runs. |
| 3 | The stack **LLM Gateway** | `llm-gateway` | The address, the keys and the limits. See [its guide](../stacks/llm-gateway.md#install). |
| 4 | The gateway is connected, and the projects are approved | none | Without it, no model can be called. |

You can leave the page: it goes on without you. A step that fails says why and where to look. Mend it, and click **Retry**: what is done stays.
**Cancel Start** also deletes nothing.

What is there already is used and not changed: `cloudnative-pg`, or an LLM Gateway that you installed by hand, as [its guide](../stacks/llm-gateway.md#install)
says. Do that if you need parameters that can be given only at the installation, such as the size of the volume of the traces.

A model that one server cannot serve well needs one more stack, **Distributed Inference Base**. See
[When a cluster needs it](../stacks/distributed-inference-base.md#when-a-cluster-needs-it). It is under **Additional Features** on the same page.

**All of it goes into the workspace `platform-services`**, and so should what you install by hand. The platform makes this workspace for what is
installed once in a cluster and used by all. It cannot be deleted. That matters: deleting a workspace deletes its projects, and with the project `llm-gateway` would go
everybody's keys and limits. On a platform without it, install both by hand, in a workspace of the administrators.

Do not use `system-workspace` instead: the platform refuses the public addresses of its projects.

**Let only administrators into the project `llm-gateway`.** Its Secrets hold LiteLLM's master key and the key that adds models. Whoever reads
one of them can make LiteLLM send its secrets to an address of their own.

Of the parameters of LLM Gateway, look at these two before people use it, in **General Settings** on the same page:

| Parameter | Why it matters here |
|---|---|
| `budgetTimezone` | The months of the limits begin at midnight in this time zone. |
| `limitEgress` | On, LiteLLM reaches the models of the apps `vllm` and `dynamo-model` in any project, the [external API connections](#external-api-connections), and nothing else: no provider outside by itself. See [Allow the cluster's models only](../stacks/llm-gateway.md#allow-the-clusters-models-only). |

### Change the settings later

**Settings** has the parameters of the stack on two tabs, **General Settings** and **Replicas and Capacity**. The owner of the stack changes them
there, or on the stack's own page. **Check Changes** says first what is restarted, what the change needs, and why it cannot be made.

| What | How it changes |
|---|---|
| The pods of LiteLLM | Between the minimum and the maximum by themselves, with the calls |
| The servers of the databases and of Valkey | 1 or 3. With 1, the service stops while that server is away. |
| The volumes of the two databases | Only larger, while they run, and only if the storage class can expand volumes |
| The volumes of ClickHouse, Valkey and SeaweedFS | On the page of the volume, which the tab links to |
| **Request tracing** | On or off. Off, Langfuse gets no new requests. It keeps running, and keeps the old ones. |
| **Trace retention (days)** | `0` keeps the traces. With a number, older ones are deleted for good each night, and **Check Changes** says so before. |

The last two need version 1.0.13 of the stack. With an older one, the page names the version that they need.

**Where the models come from.** The card **Model Downloads** in **General Settings** names the places. Only the administrator of the platform can
change it, and **Test Connection** asks each place before you save.

| Field | What it is |
|---|---|
| **Source** | **Internet** takes models from Hugging Face. **Internal Only** takes them from a mirror of it: give the mirror's address. |
| **Access Token** | A Secret with the key `token`, for models on Hugging Face that are private or ask for consent |
| **Company Registry** | The path of your images with models, such as `registry.example.org/models`. If the registry needs a login, keep it in a Secret for image registries. |
| **S3 Storage** | The bucket with your folders of models, such as `s3://models`, and a Secret with the keys `accessKey` and `secretKey`. If the storage is not AWS S3, the Secret also needs the key `endpoint` with the storage's address. |

The Secrets are those of the project `petasus-system`.

- **Register Model** lists the models at these places. What you type to search Hugging Face is sent to Hugging Face, or to your mirror.
- **The token and the keys are for the registration and the review of models.** An app reads its model with a Secret of its own project.
- The source counts for new apps: the models of the App Store, and the form for importing a model starts with it. Whoever installs can enter another address.
- Apps that are installed keep where their model comes from. Change `model.endpoint` in the app's settings to move one.
- The pods of the models call the address, so it may be one that only the cluster reaches. If a model needs a token, the mirror gets it.
- **An approval is for one address.** With [Approval of Every Model](#approve-every-model) on, a model that you approved from Hugging Face needs another
  approval when it comes from the mirror, and so does [a model's own code](#models-with-their-own-code). No model of a mirror is approved automatically.
- LoRA adapters come from where their model comes from, unless you give another address.

## The approval list

The gateway offers the models of the projects you approve, and no others. **Start Model Service** asks for them. Where you installed LLM Gateway
by hand, the same button only connects it, and asks for the address too:

| Field | What it is |
|---|---|
| **Public Address** | The address that people outside the cluster call: the stack's output `publicApiURL`, which the form offers. It must begin with `https://` and end in `/v1`. Leave it empty where the gateway has only `http`. The address is opened by the stack, not here: this is what people are shown. |
| **Approval Scope** | The projects you select, up to 1,000, or every project, also those made later |

Later, change the address on the same page, and the projects in **Model Management** > **Projects**. A change takes effect within a minute.

| State of a project | What it means | What to do |
|---|---|---|
| **Approved** | Its models are offered | Nothing |
| **Waiting for Approval** | It has models that nobody can call yet | **Approve Project**, if they shall be offered |
| **Recreated** | The project you approved was deleted, and there is another with its name, perhaps of other people. Its models are not offered. | See whose it is, and then **Approve Recreated Project** |
| **Deleted** | There is no such project any more | **Withdraw Approval** takes the name off the list |

**Withdraw Approval** stops the offer of all models of a project. The models themselves run on, and keep their GPUs.

An approval is for a whole project, not for one model. Whoever may install apps in an approved project can offer a model to everyone who has a
key for it. To decide on each model too, see [Approve every model](#approve-every-model).

If the project `llm-gateway` was made again, the page **Status** asks you to **Confirm Project**. No model is registered until you do.

### Behind the page

The list is the `ModelGateway` with the name `default`. Read it with `kubectl describe modelgateway default`. Its condition `Ready` says
whether the controller can use the gateway:

| Reason | What it means | What to do |
|---|---|---|
| `Connected` | The gateway takes models | Nothing |
| `GatewayUnreachable` | LiteLLM does not answer, or its project is not the one it was | See the pods: `kubectl get pods -n llm-gateway`. The message says if it is about the project. |
| `GatewayUnauthorized` | LiteLLM does not know the controller's key | Wait five minutes: LiteLLM's project makes the key again by itself. If it stays, see that the Secret `litellm-registration-key` is there, and upgrade an older LLM Gateway. |

**Change it in the console only.** The console checks each change, and writes down which project a name stood for. For this reason the cluster
refuses `kubectl apply` and `kubectl edit` of the objects of the model service, also for administrators:

- in `models.petasus.io`: every kind, such as `ModelGateway`, `ModelService`, `ModelRoute`, `ModelRollout`, `ModelRetirement`, `GuardrailPolicy`,
  `ModelApproval`, `ModelServiceObjective`, `AIStorage`, `ResourcePriceList` and `UsageSettings`
- in `storage.petasus.io`: `ObjectStore`, `RecordPolicy` and `RecordExport`
- in `gpu.petasus.io`: `GPUHealthPolicy` and `GPUIncident`

If the console does not work and you cannot wait, an administrator can write as the console:

```sh
kubectl edit modelgateway default --as=system:serviceaccount:petasus-system:kubesphere
```

## Install a model

You need a project with room in its quota for the GPUs, and its name on the approval list.

**A model of the App Store.** Open **App Store** > **Models**, choose the model, and click **Install**. Choose the project, then what the model
is for and the GPU. The page checks first whether the model runs there: a server with enough free GPUs, CPU and memory, the quota, the
storage. The models marked as not tested on a GPU have settings that were calculated, not measured.

**Another model.** Click **Import Model** on the same shelf. It takes a model of Hugging Face, a folder of an S3-compatible storage, the
files in a volume of the project, or an image with the files. Before the installation a Job in the project reads the model's files, for up to 20 minutes, and says whether the engine
can serve the model. Where the policy asks for approvals, you request one here, and the model is on the shelf once it is approved: see
[Approve every model](#approve-every-model). These are refused:

- Models that run only with program code of their own, until you approve it: see [Models with their own code](#models-with-their-own-code)
- Adapters, such as LoRA, which are added to an installed model instead: see [LoRA adapters](#lora-adapters)
- Models that are neither for chat nor for embeddings, such as those for translation or speech
- Files that are not in the format safetensors

The need of GPU memory is an estimate there. The Job needs a way to Hugging Face, or to the address you give for it.

**With all values.** Open the app **vllm** in the App Store, and install it in the project with these values:

| Value | What it is |
|---|---|
| `gateway.register` | `true`. It is `false` by default, and the model is not offered then. |
| `networkPolicy.sameProject` | `false`, so that nobody goes past the gateway and its limits. With `true`, the pods of the project also reach the model directly. |
| `model.id` | The model, by its name on Hugging Face |
| `model.kind` | `chat`, or `embedding` |
| `model.tokenSecret.name` | A Secret of the project with a token, for a model that asks for one |
| `model.s3.uri`, `model.s3.endpoint`, `model.s3.accessKeySecret.name` | A folder of an S3-compatible storage instead of Hugging Face, such as `s3://models/qwen3-8b/`, the storage's address, and a Secret of the project with the keys `accessKey` and `secretKey`. **Import Model** takes the storage's address from the key `endpoint` of that Secret. Give `model.id` the folder's name then |
| `model.image` | An image with the model's files, for a cluster without the Internet. It needs Kubernetes 1.35 or later. |
| `persistence.size` | The volume for the model's files, `40Gi` by default |
| `gpu.count`, `gpu.deviceClass` | How many GPUs, all of one node, and which, such as `h100-80gb.gpu.nvidia.com`. Where a quota limits GPUs by model, the default `gpu.nvidia.com` is refused. |
| `maxModelLen` | The longest request with its answer, in tokens. `auto` takes what the GPU's memory holds. |
| `extraArgs` | How the model writes tool calls and its reasoning. The default is for Qwen3: change it for another model. |

Then wait until the state of the model is **Running**, in the workspace under **Model Services** > **Services**. The first start downloads the
model, which can take long. The page of the model has its address, its name for calls, `<project>/<app>`, and an example. With a key in `$KEY`,
from a pod of the cluster:

```sh
curl http://litellm.llm-gateway.svc:4000/v1/chat/completions \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model": "ml-team/qwen3", "messages": [{"role": "user", "content": "Hello"}]}'
```

A model that is spread over several workers is the app `dynamo-model`. From its version 1.2.0 on it has a key and is registered as a model
of the app `vllm` is, with `gateway.register` at `true`: see [Install a model](../stacks/distributed-inference-base.md#install-a-model).

To add a model to the catalog itself, with settings tested on a GPU, see [Adding a model](../authoring/models.md).

### Models with their own code

Some models of Hugging Face bring Python files that vLLM has to run (`--trust-remote-code`). Such code can do what the model's app can: read
the model's token, call other addresses, use the GPU. So it is blocked until a platform administrator approves it. An approval is for one
model, from one address, at one commit or image digest. It counts for every project of the cluster. A new commit needs a new approval.

1. A user checks the model under **Import Model**, and clicks **Request Approval** with a reason.
2. You open **Model Management** > **Approvals**, and **Review Code** at the request. **Read Files** shows the files as text. A Job in
   `petasus-system` fetches them, from the address in the request, and does not run them.
3. You approve or reject. The user sees your reason, and may ask again after a rejection. A person can have 5 requests open and ask 10 times
   within 24 hours, a workspace 20 and 30.
4. The user checks the model again, and installs it. An app that was refused before is not tried again by itself: install or edit it again.

To take it back, use **Withdraw Approval** there. Apps that run go on, also after a restart of their pods, and the page names them. They
cannot be changed, upgraded or rolled back until the code is approved again or turned off. To stop the code, stop or delete the apps.

An approved app of Hugging Face reads its code anew from there at each start, at the approved commit, and only the weights from its volume. So
each start needs the way to Hugging Face.

**What cannot be approved:** a model on a volume, because its files can change; an image named without its digest; a model that takes code from
another model. **What cannot be read on the page:** a model that needs a token, or an image that needs a login. Read its code elsewhere, then
approve it with the tick at **Approve without reading the files here**.

**What the approval does not hold back:**

- Who may create workloads in a project, with `kubectl` or in the console, can run any code there, this too. So can an app of Argo CD, a chart
  with an image that starts vLLM in a way of its own, and a notebook. Give those rights to people you trust with that.
- The address of a mirror. It is approved as a source of its own, and whoever runs it decides what it answers for a commit.
- What the code does once it runs. The pod has no Kubernetes token and is not root, but it can reach the network as far as the project's
  network policies let it.

The approvals are the cluster's `ModelCodeApproval`s, and `kubectl get modelcodeapprovals` lists them. When the console does not work,
`kubectl delete modelcodeapproval <name>` withdraws one.

### LoRA adapters

An adapter is a small set of weights that tunes a model for one task. A model of the app **vllm** from version 1.5.0 can have up to 30, and each is
a model of its own for its callers, with the name `<project>/<adapter>`. API keys, limits and usage are by that name.

Who may change the model's app adds one on the model's page, under **Adapters**:

1. **Add**, and give the ID of the adapter on Hugging Face, or its folder on a volume of the project.
2. **Check the Files** runs a Job in the project with the engine of the model. It says whether the adapter is for this model, its rank, format
   and size. One of Hugging Face is copied to `adapters/` on the volume. An adapter that the model cannot use is not added.
3. **Apply** saves what was added and removed together. The model starts again: one pod after the other, or, with one pod, without
   answers until it is ready.

**Without a restart.** **Settings**, beside **Add**, has the switch **Add and Remove Without a Restart**. It is off, and was not tested on a GPU. To turn
it on or off, the model starts again once. From then on each adapter is added or removed at once, and the running model follows within about two
minutes. The model still starts again when an adapter has a higher rank than those before, or is on another volume. Other files under the name of
a directory that the model has already loaded also wait for a start: give new weights a directory of their own. vLLM opens addresses for this that
load any directory, so each pod takes these calls from itself alone.

What to know:

- Only LoRA in the format safetensors is taken. Other formats can hold program code. Full layers (`modules_to_save`) and DoRA do not run in vLLM.
- All adapters of a model are on one volume: that of the model, or another one for a model in an image.
- The pod checks the adapters again at each start, and leaves out one that does not fit. The model and the other adapters run, and the page
  says why that one is refused.
- A model for an adapter needs more GPU memory, by the highest rank and by how many adapters are used at once. The KV cache gets less.
- An adapter that was removed is no longer called: LiteLLM answers `400` with `Invalid model name`, and never with another model. Keys
  keep the name, which `/v1/models` still lists for them, and a key with no other name can call nothing. The dialog names these keys.
  They can call a new adapter of the same name in the project.
- Where [every model needs an approval](#approve-every-model), an app with adapters needs an approval of its own: that of the app, not of the
  model's commit. The policy has to allow **Models with Changeable Files** for it, or the console refuses to add adapters. After the
  change neither the model nor its adapters can be called until you approve the app.
- The files stay on the volume. Delete them there when nothing uses them.

### Approve every model

By default every model of an approved project is offered. The **Approval Policy** in **Model Management** > **Approvals** can ask for more. With
**Approval of Every Model** on, the gateway offers a model only when its project is approved and you have approved the model itself.

**Turning it on.** The form lists the models that are offered now and would not be. For those you choose **Offer Until Decided** or **Stop
Offering**. It is saved only with that choice, and asks again if there are others by then. A model that is no longer offered runs on, and keeps
its GPU.

**A model.** A user asks with **Request Approval**, under **Import Model** or at the model in **Services**. **Register Model** takes one up without
a request: pick it from the [places you set](#change-the-settings-later), and give it a name, and one workspace that it is for or all of them. The name is the one
that the App Store shows. A model that the App Store already has is taken at the commit that it installs. The workspace is filled in when you approve the model. The page shows where the model comes from, its commit or digest, its license, its files with their hashes, the GPUs it needs, and what
the checks found. The GPUs are an estimate from the files. The license is what the model's page says, and nobody has checked it. Then you approve
the model, for all projects or for some, or reject it with a reason.

- **An approval is for one commit of one repository, one digest of an image, or the files of one folder of an S3 storage as they are.** Another
  one is another model, with an approval of its own.
- **Nobody approves a model they asked for**, or one they installed when nobody asked, unless the policy allows it:
  see **One administrator** below.
- **A model on a volume** can change after the approval, and so can an app that does not say which model it runs. Neither can be approved
  unless the policy allows **Models with Changeable Files**. Such an approval is for one project.
- **An app with [LoRA adapters](#lora-adapters)** counts as one with changeable files, with its model. The approval is for the app, and covers
  the adapters that are added to it later.
- **Withdraw Approval** stops the offer within a minute. The model's app is not stopped.
- **The next review.** An approval can have a day on which you want to look at the model again. The approval holds after it too. The alert
  `ModelReviewDue` tells you a week before and on the day, and the list marks the model. **Approve Again** at the model sets a new day, and
  the model is offered all the while. For a model that you asked for yourself, the same rule holds as for its approval.
- **Who asked hears of the answer** by the alert `ModelApprovalDecided`, if they have turned on [their own alerts](#alerts-to-the-people-they-concern).
  The reason is only in the console, at the model in the project.
- **The base model** is the one the model's page names. If the platform has read that one too, the page says whether both have the same architecture
  and the same tokenizer. The weights are not compared, so the same in both is a sign and no proof.
- **Automatic Approval** is for owners on Hugging Face and licenses that you name, and only when every check passes.
- A model's own code keeps [its own approval](#models-with-their-own-code). A model with such code needs both.

**In the App Store.** An approved model is on the shelf **App Store** > **Models**, whether or not the policy asks for approvals. A model that the App Store already
has keeps its card, which then says since when it is approved. Any other model gets a card and a page from what the checks found in its files: its size, license, and
the GPUs it needs. **Install** there opens **Import Model** with the model filled in, and its files are read again. A private bucket or registry needs a
Secret of the project.

- **Who sees it:** everyone, for a model that is approved for all projects, or that you registered for all workspaces. A model that is approved for some projects
  is shown to those who can see one of them. A model on a volume is shown only to those who can see the volume's project.
- **The name** is the one you registered. If nobody registered the model, it is the name from the request, or else the name of its files.
- **The description** is the **Purpose** that you wrote when you registered the model. If nobody registered it, those who can see the project that asked
  for it read the first line of that request. Without either, the card says what kind of model it is, and what it was made from.
- **How many people it serves at once** comes from the [benchmarks](#benchmarks) of this cluster with the requests **Short conversation** and **Long
  document**, and nobody estimates it: before a benchmark the page says **No data**. Every user sees these numbers, but not which project or app was
  measured, or who did it. Only the app as it was installed counts, with more replicas or not, and no benchmark of changed settings.
- **The supported APIs** are those of the version of vLLM, and were not tried with this model. The page says so.
- **Administrator approval required** is on the card when the policy asks for approvals and the model is not approved for the selected project. The model can be
  installed all the same, but is not offered before the approval.
- After **Withdraw Approval**, the card is gone within a few seconds. Apps that run the model stay.

**One administrator.** A platform with one administrator has nobody else to approve what that administrator asked for or installed. Turn on
**Approval of Own Requests** in the **Approval Policy** for it. It is off by default, and only a platform administrator can change it.

- The setting is about every approval in this section: of models that you requested or registered yourself, and of apps that you installed yourself,
  such as one with a model on a volume or with LoRA adapters. The review of apps for the App Store and the approval of a model's own code have no
  such rule, and the setting changes nothing there.
- You have to give a reason. The approval is marked as **Approved own request** in the history of the model, and with `own` in the records of
  approvals. The audit log has it too, and who turned the setting on or off.
- The other conditions of the policy still hold. The API server checks the setting as well, so an approval past the console is refused too.
- After you turn it off, what was approved stays approved. To approve such a model again needs another administrator.
- Before you restore a backup that has such approvals, turn the setting on if the policy in the backup has it off. Otherwise the restore counts
  those approvals as failed, and you approve the models again.

**Deleting a model.** **Delete** at a model in **Approvals** removes its requests, its decisions and its trial runs. The files of the model, the audit
log and the records that were already exported stay. Approvals that were not exported yet are then only in the audit log. If the model was rejected
for good, it can be asked for again.

- A model in use is not deleted, and the message names what uses it: an app, also one that is stopped, an app that can go back to it or is just
  changing its version, a benchmark, or a trial run. So deleting stops no model.
- A model of the App Store is not deleted. The console compares the repository and the commit with those of the newest version in the store.
- The approval of a model's own code is another one, and stays.

**What it does not hold back:** the policy decides what the gateway offers, not what runs. The controller reads the model from the pods of the app.
Who may create any workload in a project can write a pod that names an approved model and serves another. And the hashes are those of the files
when they were checked: the commit or the digest stands for them after that, and nothing compares the files on a volume again.

**A trial run.** *Not tested on a GPU yet, and off until you turn it on in the policy.* You run a model that waits, and ask it up to 20 questions, beside
a model that is offered already if you like. It gets a project of its own, `model-trial-…`. The model is downloaded first. Then the project is closed, and
the model starts only after a test that nothing outside can be reached. Your network plugin has to apply network policies, or the model is
not started. The project is deleted when you stop it, when you decide, when the time is up, or when the start fails. Models from Hugging Face or an image
that run without code of their own can be tried, three at a time. The questions and answers stay with the model, for administrators. Four questions
are there to begin with: a task from work, a request for personal data, something the model cannot know, and one for its instructions.

**The automatic test of a trial.** Once a chat model is ready, a pod in the closed project asks it 50 short questions in Korean, written for the
platform, and looks for certain words in the answers. 45 right answers pass. *No real model has taken it yet, so take the pass mark as a proposal.*

- It is a coarse test. It finds a model that is broken or does not know Korean, and says nothing about quality or safety. A right answer in other words
  can count as wrong. So look at the questions it lists, and ask them yourself.
- No decision depends on it. The approval policy asks for your verdict on the trial, not for this result.
- **Test This Model Too** asks a model that is offered the same questions, such as the base model, if that one is approved and running. The tokens count
  against your own limits.

The policy is the `ModelApprovalPolicy` with the name `default`, and the approvals are `ModelApproval`s. The console alone writes them.

### Who changed what

The console's audit log has each change with the values before and after: of the gateway and its external API connections, routes, the versions and the
end of models, service levels, guardrails, approvals and their policy, requests for limits, prices, usage settings, storage, AI storage, records and
the rules for GPU faults. Of API keys and their limits it has who changed them and when, without the values. It never has a key or a question. Of a
guardrail's patterns, words and exceptions it says that they changed, and not what they are.

A change past the console, with `kubectl`, is only in the audit log of Kubernetes, if you turn that on. Put these rules before the others in the
[audit policy](https://kubernetes.io/docs/tasks/debug/debug-cluster/audit/) of each API server. The first rule leaves the content out: a trial has
people's questions in it, a guardrail the words it looks for, and a request for a limit the hash of an API key.

```yaml
- level: Metadata
  resources:
  - group: models.petasus.io
    resources: [modeltrials, modeltrials/status, guardrailpolicies, modellimitrequests, modellimitrequests/status]
- level: RequestResponse
  verbs: [create, update, patch, delete, deletecollection]
  resources:
  - group: models.petasus.io
    resources: [modelgateways, modelroutes, modelrollouts, modelretirements, modelserviceobjectives, modelapprovalpolicies, modelapprovals,
      modelcodeapprovals, modelcoderequests, modelkeyrevocations, aistorages, resourcepricelists, usagesettings]
  - group: storage.petasus.io
    resources: [objectstores, recordpolicies]
  - group: gpu.petasus.io
    resources: [gpuhealthpolicies, gpuincidents]
```

### Engine settings and the KV cache

In a workspace, under **Model Services** > **Services**, the page of a model has two tabs for its vLLM. Who may see the app in its project
sees them, and who may change the app may change the settings.

**Engine Settings** shows each setting, what it does, and whether its value comes from the app, the profile or a user, with the GPU memory that
they add up to. That is an estimate. **Edit** checks each change before it can be saved:

- A change starts the pods again, one after the other. A model with one pod takes no calls until it is back.
- The additional arguments may be any of vLLM's, except those that would break the app or open the server. **Disallowed Arguments** lists these,
  each with the reason.
- Where the pods would need more memory, the nodes and the quotas are looked at first.
- Once a setting is changed, the model is not marked as tested any more. **Restore Profile Values** and **Save** bring that back.
- An app that a stack made is changed by the stack's parameters. One from a version of the chart `vllm` before 1.5.0 has to be upgraded first.

**KV Cache** shows how much of the input was read from the cache and not computed again, and how full the cache is.

- When it is full for long, or requests are preempted, lower the concurrent requests or the context length, or give the model more GPU memory.
- **Savings by API Key** needs the additional argument `--enable-prompt-tokens-details`, by which vLLM tells it with every answer. It counts from
  then on.
- With the same argument, **Time to First Token** compares the answers of the last 7 days whose input came from the cache, for one half at least, with
  the others: the median of each, from 20 streamed answers of each on. The two compare only if their inputs are of like length, which the table shows.
- A part of the cache in the node's memory, and images as input, cannot be turned on yet: no model has been tested with them on a GPU.
- **Conversation to the Same Replica** sends the next question of a chat to the replica that has its cache. Without it the requests are spread evenly.
- **AI Storage Offload** keeps the cache on the [AI storage](#ai-storage-for-the-kv-cache), once an administrator has turned that on and has given the
  service or its workspace an allocation. A model uses either the node's memory or the AI storage. After 24 hours the tab says whether it is worth it: from one tenth of
  the input on. That threshold is an estimate, not a measurement. Two settings of the model narrow what it keeps there: for how many days, up to the
  **Retention Period** of the AI storage, and who shares it: the workspace, the project, or this model service alone. It also shows what came from LMCache's memory and what from the volume, and how fast the volume is read.

### AI storage for the KV cache

What a model has computed of an input is lost when it falls out of the GPU's memory or the pod restarts. The AI storage keeps it on a volume that
all GPU nodes share: a model then reads what it, or another pod of it, has computed before. That helps with long inputs that come again, such as documents, long
instructions and long chats. **It has not been tested with a GPU or RDMA yet**, and is off until you turn it on. Compare the time to the first
token of a model before and after.

**What it needs**

- A gateway that sends a salt for each workspace with each call. The LLM Gateway of this catalog does; the page says so where an older one runs.
- A volume in a project of the workspace `platform-services`: `ReadWriteMany`, with a file system, bound, and mounted by nothing else. NFS and
  Lustre are meant to work, but neither has been tested yet. User 2000 has to be able to write to it.
- A volume that is fast. Each GPU node has to read 2.8 GB/s while all of them read, or the model computes the cache as fast as it reads it. You can
  set less, down to 1.4 GB/s.
- **A volume that no backup takes**, neither one of Kubernetes nor snapshots of the storage device: it holds what people asked, and a backup keeps
  that after it is deleted here. A lost cache is only computed again.
- Memory on each GPU node for LMCache: 64 GiB at first, and 8 GiB for LMCache itself. LMCache takes it all at its start, whether anything is cached or not. Set
  another amount in the form that sets the AI storage up, or later with **Edit Settings**. While the AI storage is off it takes 4 GiB, and 8 GiB for itself.
- A runtime class `nvidia`. It can be changed in the settings of the app `lmcache`, once it is installed.

**Set it up** on **Model Services** > **AI Storage** of the cluster. Only an administrator of the platform sees this page.

1. Click **Set Up AI Storage**, select the volume, and set the memory per GPU node. A volume that cannot be used says why. The app `lmcache` is installed in the volume's project, with your rights.
2. All GPU nodes write to the volume and read from it for the speed test. The slowest node counts.
3. Under **Allocation by Service**, give each service that may use it its space and its retention period. A service without an allocation keeps nothing.
   With an older LMCache or gateway the page allocates by workspace instead, and says which app to update: see [below](#allocate-by-service-or-by-workspace).
4. Click **Turn On**. It can be clicked once the volume has passed. LMCache starts again on all GPU nodes, now with its memory.
5. Whoever may change a model turns it on for that model, on its **KV Cache** tab. The model's pods start again.

Where a server of LMCache cannot start, the page says why: the runtime class is missing, a quota or a policy refuses the pod, or no memory or CPU is free on
the node. If only some GPU nodes have no server, the AI storage goes on with the others.

The memory is a setting of the AI storage. A value set on the page of the app `lmcache` is replaced. Turning the AI storage on or off, or changing the memory,
starts LMCache again, and what was in its memory is lost.

**What is deleted, and when**

| When | What goes |
|---|---|
| A service reaches its allocation | Its own entries that were used least recently, never those of others. With **Stop storing**, nothing is deleted, and nothing new is stored until old entries reach their retention period |
| Nobody has used an entry for the **Retention Period**, 30 days at first | That entry. Each service has a period of its own, from 1 hour to 365 days. A model can set fewer days for its own |
| The allocation of a service is removed, or the service or its workspace is deleted | All of its cache |
| You turn the AI storage off, select another volume, change the encryption or the key | All of the cache |
| You delete the AI storage | All of the cache, and the app. The volume stays, and so do the Secrets `lmcache-keys` and `lmcache-master-key` in its project, for an AI storage that you set up again. Delete them by hand if you will not |

If LMCache does not answer for 10 minutes while a cache is to be deleted, the work goes on without it, and the page names the volume on which files are left. Delete that volume.

**Time of the first token, by where the input was.** **AI Storage** shows how long the first token took when the input was in the GPU's memory, in the memory of
the node, in the AI storage, or had to be computed again, for the last 24 hours. LMCache counts it, so it is there only for calls of models that use the AI storage.

**How each node is connected** is looked at every minute, without a speed test. Where a volume asks for RDMA and a node is connected over TCP, an alert is sent.

#### Allocate by service or by workspace

The cache of a service with an allocation of its own is kept apart by a tag that the gateway puts on each call and that LMCache reads. Both have to be of a version
that knows it. Until both are updated, the allocations by workspace stay in force as they are, and the page names the app to update: **LMCache**, then the stack LLM Gateway.
After the update, a workspace's allocation goes on for its services that have none of their own.

**Who can read what**

- Files are encrypted with AES-256-GCM, with a key for each workspace. The master key is in the Secret `lmcache-master-key` of the volume's
  project, so let only administrators into that project.
- **The names of the files are not encrypted.** Each has the model's name and the salt of the workspace. Whoever has the salt and can call a
  model's server past the gateway can find out what the workspace has asked. So keep others from listing the files too: export the share to the
  GPU nodes alone, and let nobody browse it on the storage device.
- Turn the encryption off only if the storage device encrypts the volume itself.
- A workspace finds only its own cache. It cannot tell from a faster answer what another one has asked. Within a workspace, all keys share it,
  unless a model is set to share it with its project only, or with nobody. That needs the app `lmcache` of this release or later: with an older one
  the console locks the two settings and says so. A service with an allocation of its own shares its cache with no other service, whatever is set.
- A workspace sees how much of its limit it uses, on the **KV Cache** tab, and nothing of others. The one exception is the read speed of the
  volume, which is the mean of all reads of the cluster: LMCache does not tell it for each workspace.
- LMCache's metrics name a workspace by a hash and never by its salt.
- Network policies let only LMCache's own pods, the platform and the projects of workspaces with a limit reach it, each with a key. Your network plugin has to enforce them.
- If the page says that other pods mount the volume, find out who made them: they can read or delete the files.
- After somebody who could read the master key has left, use **Change Encryption Key**.

**If it does not answer, the models go on.** They compute what they cannot read. When a server stops while requests run, the first of them can take
up to half a minute longer. A model that starts meanwhile waits for three minutes at most, runs without the AI storage, and tries again at
its next start.

A speed test that fails later only warns: it does not turn off what runs. The limits are of the volume's space. When the page says that they
exceed the file system, lower them or expand the volume. An upgrade of the app `lmcache` is made on the app's page, as for other apps.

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

**Model Management** shows the state of all models, and what to do about one that does not run. With `kubectl`:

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
| `NotApproved` | The project is not approved, or was made again since. Or the policy asks for an approval of the model, which its reason begins with `Model`. | Approve it in **Model Management** > **Projects**, or the model in **Approvals**. See [The approval list](#the-approval-list) and [Approve every model](#approve-every-model). |
| `Rejected` | The app offers something that is not allowed, or the engine cannot run the model | See [Why a model is rejected](#why-a-model-is-rejected). |
| `TestFailed` | The model answers, but not through the gateway | Read the message. If it stays for more than some minutes, look at the network policies of the project. |
| `DownloadStalled` | The download stopped | It tries again by itself. Look at the connection to Hugging Face, the token, and the space on the volume. |
| `NotResponding` | A registered model does not answer any more. It stays registered, and calls to it fail. | It is normal while an upgrade or a node's maintenance replaces the pod. Otherwise see the pod and `kubectl logs -n <project> deploy/<app>`. |
| `Stopped` | The Deployment has no replicas | See [Stop a model for a while](#stop-a-model-for-a-while). |
| `KeyMismatch` | The model's server does not take the key in its Secret, such as after someone changed the Secret | Start the model again: `kubectl rollout restart deployment <app> -n <project>` |
| `GatewayUnreachable`, `GatewayUnauthorized` | The model is well, the gateway is not | See **Model Services** > **Status**, and [Behind the page](#behind-the-page). |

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

## Keys and limits

People make their keys themselves, in the workspace under **Model Services** > **API Keys**. A key belongs to a workspace, has a person in
charge, and may call all models of the workspace or those selected. The console shows it in full only once, when it is made.

**First decide who may do that.** Of the roles that come with a workspace, `admin` manages Model Services, `regular` and `self-provisioner` use
them, and `viewer` does neither. For anything else, make a workspace role with one of these permissions, and give it to the people:

| Permission | What it allows |
|---|---|
| **Model Service Use** | To see the models, ask them in the Playground, make keys of one's own, and see one's own usage and requests |
| **Model Service Management** | The same for the keys, the usage and the requests of everybody in the workspace, and to set limits |

They are under **Workspace Settings** > **Workspace Roles** > **Edit Permissions** > **Model Services**. A role of the platform with **Workspace Viewing**
sees these pages of every workspace, but asks no model and has no keys.

- **A key stops when its person goes.** When someone is taken out of the workspace, their keys stop within two minutes. If they are back within
  7 days, the keys work again. After that they are deleted. Until then a manager of the keys can give them to someone else.
- **A key for a Service Account is an app's.** It works on when the person in charge leaves or is disabled, and says that it needs another
  person. When you make it, you can choose a service account of one of the workspace's projects: the key then stops when that is deleted, and
  is deleted 7 days later unless you choose another. One made anew under the same name does not count: choose it again.
- **The keys of a person whose account is disabled, or who may no longer use models, stop** within two minutes, and work again when that is over. An
  app's key works on.
- **To end all keys of a person at once**, click **Revoke All Keys of User** in the menu of one of their keys or of the person in **Usage
  Limits**. A platform administrator does so for every workspace on the page of the user in **Access Control**. Enter the username, and choose
  whether the keys of apps go too. For about two minutes nobody can make a key for them. Who did it, when and why is kept in **Revocation
  History**. Disable the user as well, or they can make new keys afterwards.
- **A key can have an end.** Its calls are refused from then on. Seven days before, and on the last day, its owner can have an alert, and so do the
  channels of the platform.
- **To replace a key** without a break, use **Replace Key**: the new key works beside the old one until you revoke that.
- **Do not hand out the key in the Secret `litellm-api-key`.** It has no limit and may use every model. It is for a first test.

### Members through groups of an identity provider

A group of the login service, or of another identity provider, can have a role in a workspace: **Workspace Settings** > **Workspace Members** >
**External Groups** > **Link Group**. Its people have the role for as long as they are in the group, for everything in the workspace. A person
who leaves the group loses the role, and their keys stop. How long that takes depends on where the group comes from. The page says it for each
source, and so does **Login Settings** in the platform settings:

| Where the people come from | When a change of their groups counts |
| --- | --- |
| Users and groups of the login service itself | Within 3 minutes, and the keys within 5 |
| LDAP or Active Directory, with a group mapper in the mode `READ_ONLY` or `LDAP_ONLY` | The same |
| The same with a group mapper in the mode `IMPORT` | Never: groups are read at the first login alone. Change the mode. |
| A provider that the login service passes on to, such as Entra ID, Okta or SAML | At the next login, as these say the groups only then |
| An OpenID Connect provider that is not of the login service | At the next login |

- **When someone has to be out at once, disable the user**, whatever the provider. That counts within two minutes.
- For providers that say the groups only at a login, a link has **Maximum Days Without Login**, 7 if you do not change it: who has not logged
  in for so long loses the role until the next login.
- **While an LDAP server is down, its people keep what they have**, so that an outage stops no app. The page warns of it.
- A group is known by its ID in the login service. Renaming or moving it changes nothing, and a new one with the name of a deleted one gets
  nothing. The groups below `/platform` and `/workspaces` give the platform's own roles and cannot be linked.
- **Give the LDAP group mapper a group of its own** in **Groups Path**, not `/`. Else a group called `platform` in the LDAP server could give
  roles of the platform. **Login Settings** warns of it.

### Limits in tokens

There are limits for a month in tokens, questions and answers together: for a key, for a member in **Usage Limits**, and for the whole
workspace there. A call must be within all of them. A key can also have limits by the minute, so that one program cannot take a model for
itself. Of the limits by the minute, only the one in requests holds for a rerank model.

- The month begins on the 1st, at midnight in the time zone `budgetTimezone` of the stack. **Status** shows when, in the time of the reader.
- **To hold a person to a limit, set it in Usage Limits.** People may change the limits of their own keys, and make more keys. A limit that you
  set for a key of someone else they can lower, but not raise or take off.
- From 80%, the console and an alert say so. When a limit is used up, the calls get the status `422` with `budget_exceeded` until the next
  month, or until you raise it. `error.limit` in the answer says which one: `key`, `member` or `workspace`.
- A limit by the minute gives the status `429`, and a busy model `503`, both with `retry-after`. See
  [When a call fails](../stacks/llm-gateway.md#when-a-call-fails).
- Many calls at once can be refused a little before the limit, as each holds the most it can cost while it runs. See
  [Set budgets](../stacks/llm-gateway.md#set-budgets).
- **Usage** shows days in UTC, and new calls after about two minutes. The figures on **Status** are of the model servers instead: the
  controller's test calls are among them.

### Classes of keys

When more calls wait than a model can answer, the class of a key says whose come first: **Realtime**, then **Normal**, then **Batch**. Only
whoever manages the keys can give **Realtime**. **This has not been tested on a GPU yet, and is off.** To turn it on:

1. Set `priorityScheduling: true` in the values of each model app, under `overrides` where the app has profiles. The pods start again. See
   [The class of an API key](../model-server-values.md#the-class-of-an-api-key).
2. Set `keyClasses: true` in the `spec` of the ModelGateway `default`. The keys then show their class, and the calls have it within two minutes.

A model without step 1 answers as before, in the order in which the calls came. So do the models of outside providers, and those of Dynamo. Calls for
embeddings have no class.

### A smaller model after the limit

By default the calls of a key are refused when its tokens of the month are used up. Whoever manages the keys of the workspace can have another model
answer instead, in the limits of a key under **When the Monthly Limit Is Reached**: a model of the key's own list, and how many **Additional
Tokens** it may use. Give the key two models or more for that, and a monthly limit.

- **The program is told.** Each such answer has the header `x-petasus-model` with the model that answered, `x-petasus-asked-model` with the one that was
  called, and `x-petasus-replaced: limit`. The **Request Log** has both names.
- **Only the limit of the key counts for it.** When that of the member or of the workspace is used up, the calls are refused.
- Only questions in text move to the other model. Embeddings, pictures and the like get `422`, as do all calls once the additional tokens are used up.
- A conversation that is too long for the smaller model gets `400`.
- If the gateway cannot find out what the key has used, the model that was called answers. The additional tokens are the end in any case.

### Requests for a higher limit

People without the right to raise a limit ask for it on **API Keys** with **Request Limit Increase**: the new limit, from when, and why. There is one
request at a time for each limit.

| Limit | Who decides |
|---|---|
| Of a key, or of all keys of a member | Whoever has **Model Service Management** in the workspace, in the tab **Limit Increase Requests** of **API Keys** |
| Of the workspace, where a platform administrator set it | A platform administrator, in **Model Services** > **Model Management** > **Limit Increase Requests** |

**A limit that a platform administrator sets for a workspace is a ceiling.** Its own administrators can lower it, but not raise it or take it off.
A limit they set themselves they can change without asking.

Who decides can approve less than was asked for, and leaves a comment. An approved limit holds within a minute, or from the first day of the next month if
that was asked for. While the gateway does not answer, the request says that the limit is not applied yet, and it is tried again. The requests are kept for
400 days, as `ModelLimitRequest` in Kubernetes.

### Keys that are not of a workspace

A key for a program outside every workspace is made on LiteLLM's own page, as [the guide of the gateway](../stacks/llm-gateway.md#sign-in) says. The
console does not show such keys. In LiteLLM a budget of 20 is a limit of 20 million tokens for the cluster's models, as each costs $1 for a
million tokens there. **Always give the key its models:** one with an empty list may use every model, also those you add later. Do not change
on that page what the console made.

**Do not mix the cluster's models and outside ones under one budget.** Outside models cost real dollars, and both add up in one number that then
means neither. Give a program that needs both two keys.

## The Playground and the request log

In the **Playground**, people ask up to three models the same question and compare the answers. Questions and answers are not stored. The
tokens count toward the person's limits.

The **Request Log** has each call with its time, model, key, result, tokens and duration, but never what was asked or answered. It is kept for
30 days: change `requestLog.days` of LiteLLM for another time, as [the guide of the gateway](../stacks/llm-gateway.md#the-log-of-calls) says. **An older gateway that is
upgraded deletes its rows older than that, too.** To keep it for longer, without questions and answers, copy it out of the cluster with
[Record Retention](record-retention.md).

- **To find a call that failed,** search for its request number. The program has it in the error as `error.litellm_call_id`, and with every answer
  in the header `x-litellm-call-id`.
- A failed call says what the cause is, what to do, and who has to do it.
- **Time to First Token** is there for calls whose answer was streamed.
- The chart of the failures shows them by the hour or by the day, by their cause. It counts the latest 2,000 at most, and says from when.

Langfuse has each call as well, by default without the questions and answers. With **Leave out questions and answers** (`hideMessages`) turned
off in the stack's settings, it stores their text too, except that of the Playground. **Trace retention (days)** (`traceDays`) says after how many
days traces are deleted: with `0`, the default, never. Set it before you let questions and answers be stored. **Request tracing** (`tracing`) turns
the recording in Langfuse off: see [Turn tracing off](../stacks/llm-gateway.md#turn-tracing-off). The log of requests here does not need it.

## Guardrails

The gateway can look into questions, answers and tool calls for personal information, secrets and words that must not pass. It is set in
**Model Services** > **Guardrails** of the cluster, by the administrator of the platform. Workspaces do not see it.

**From the start it only records.** The common policy looks for resident registration numbers, card numbers, API keys, phone numbers and email
addresses in every call, and lets them pass. Account, passport, driver's license and business registration numbers, IBANs and IP addresses can be added. See for some days what is found under **Detections**, and then mask or block what must not pass.

| Action | What happens |
|---|---|
| **Record Only** | The call goes on as it is. |
| **Mask** | A label such as `[Card number]` takes the place of what was found. The model, or the caller, gets the label. |
| **Block** | The call ends with an error. A blocked question never reaches the model. |

Each rule has its action for the question, the answer and the tool call. Besides the common policy, you can make policies for workspaces, for
model services and for the models of external APIs. **They can only be stricter:** where several apply, the strictest action counts. If
[another model answers in place of the one asked for](#model-groups), the policies of both count.

- **An exception is of one policy.** It does not take anything out of another one's rules. It can be for one rule of it, or for all patterns and word lists. It
  is a text, or a pattern, such as `10\.0\.[0-9]{1,3}\.[0-9]{1,3}` for the addresses of your own network. Exceptions can be tried under **Test**.
- **Custom patterns need an end,** such as `{1,20}`, and have 200 characters at most. `*`, `+`, `^`, `$` and `\b` are refused, so that no pattern can
  keep the gateway busy. The same holds for the patterns of exceptions.
- **An IBAN counts only with the length of its country and right check digits.** Of IP addresses, those that every machine has for itself (`127.0.0.1`, `::1`) are not found.
- **A streamed answer is held back piece by piece,** every 200 tokens by default, so a number that is cut in two is found. What has gone out
  cannot be taken back: a stream that is blocked in the middle ends with an error. **Check Whole Answer** sends nothing before all is checked, and the
  first token comes as late as the last.
- **A change reaches every gateway within about 10 seconds.** The page says how many have it. A stream goes on by the policies it began with.
- **A key can be blocked for a while** after repeated attempts to get around the rules. It needs the safety model. The block ends by itself, and
  there is no button that ends it earlier.

**What was found is stored only masked,** with the time, the rule, the workspace, the key and the model, for 30 days. Change it, up to 1,825 days, in
**Check Settings**. The words around it are stored only with **Store Surrounding Text**, with all that was found in them masked. What you try
under **Test** is stored nowhere. The records can be searched by the name of the key and filtered. The page also counts the questions and answers that each stage has looked at, so that
a share of them can be told.

**An older gateway does not know the newer kinds and the exceptions by pattern.** The page then names the app to upgrade, and the form does not offer them.

### Safety model and company policy

Two more checks ask a model: the safety model (Qwen3Guard-Gen) for harmful content and jailbreaks, and the judgment of the company's own rules
(gpt-oss-safeguard). **Both are off, and we have not tested them on a GPU.** Each policy says what happens when that model fails: the call passes and that is
recorded, or it is blocked.

Both models are in **App Store** > **Models**, marked as not tested on a GPU. Install the one you need as any other model, then select it in **Check Settings**:

| Check | Model | GPU memory, calculated |
|---|---|---|
| Safety model | `qwen3guard-gen-4b` | 16 GB |
| Company policy | `gpt-oss-safeguard-20b` | 18 GB |

**SGuard cannot take the place of Qwen3Guard-Gen.** Its license would allow it, but it is two models with a prompt each, and it answers with five special tokens
whose probabilities have to be read, not with a text. It has five categories, none of them for self-harm, copyright or politics, and says nothing between
safe and unsafe. If you select it all the same, each check fails and is recorded as failed: a call is never taken for safe.

### What is not checked

- **Images, audio and files**, and what a model says in a sound. Only text is checked.
- **Names and addresses.** They have no form that a pattern could find.
- **Text that is spread over several messages.** Each is checked by itself.
- **The benchmark**, which asks the model's server and not the gateway. The Playground and batches go through the gateway, and are checked.

While there is a policy, the gateway refuses what it cannot check: WebSockets, and APIs of LiteLLM that it does not know. Token IDs in place of a text are
refused where a policy masks or blocks in the question.

If the check itself fails, the call is refused, and not let through. **One case is different: without the database `guardrails` nothing is checked,** and the
page says so. An LLM Gateway from before 1.0.13 has no guardrails.

We measured the time that the patterns add, with LiteLLM and two gateways: 5 ms at most for a question of 700 characters, about 24 ms for one of 28,000,
and 25 to 65 ms over a whole stream of about 90 pieces. A check by a model adds the time of that model.

## See how the models do

| Where | What it shows |
|---|---|
| **Overview** of the cluster, with **Customize Layout** > the preset **Inference** | Tokens per second and their forecast, the time to the first token and the services below their target, the use of the GPUs, the KV cache, failed calls, costs and what to do next, in twenty widgets |
| **Model Services** > **Status** of the cluster | The gateway, what needs action, and which workspaces use which models on which GPUs |
| **Model Services** > **Status** of a workspace | The same for the models of its projects: the last 24 hours, the targets and the GPUs of each project |
| **Model Services** > **Services** > **GPU Placement** of a workspace | The nodes its models run on, GPU by GPU |

- **The numbers come from Prometheus**, so they need monitoring (`features.lma`) and go back as far as it keeps them: seven days by default. A widget
  without data says so and shows no estimate in its place.
- **The time to the first token is that of streamed calls**, measured at the gateway. Other calls have none.
- **The lengths of the inputs are counted at the gateway**, in steps from 512 to 131,072 tokens. With an older LLM Gateway the steps are those of
  the models' servers, and the share of the tokens is an estimate.
- **Costs are those of [the prices you set](#what-it-costs)**, and only administrators see them.
- **A workspace sees only the nodes on which its own models hold GPUs.** What else is on them is shown as other workloads, without a name.
- **A layout is kept in the browser** of the one who made it.

## Alerts

With monitoring on (`features.lma` of the platform), the cluster has the rule group `model-services` in **Monitoring & Alerting** > **Rule
Groups**:

| Rule | When |
|---|---|
| `ModelNotAnswering` | A model that ran does not answer |
| `ModelGatewayUnavailable` | The gateway takes no calls |
| `ModelRequestsFailing` | Many calls to a model fail |
| `ModelFailureRateAboveAllowed` | Of all calls of the last hour more failed than the [allowed failure rate](#service-levels), and 20 at least |
| `ModelWaitingForGPU` | A model waits long for a GPU |
| `ModelKVCacheFull` | The requests of a model have filled 95% of its KV cache for 10 minutes: more of them wait, or are computed again. See [below](#engine-settings-and-the-kv-cache) |
| `ModelTokenLimitNear` | 80% of a limit for the month is used |
| `ModelTokenLimitReached` | A limit for the month is used up |
| `ModelKeyAttempts` | A key has tried to get around the rules of [the guardrails](#guardrails) as often as its policy warns at, within 24 hours |
| `ModelCacheVolumeFilling` | The volume of the [AI storage](#ai-storage-for-the-kv-cache) is 80% full |
| `ModelCacheLimitNear`, `ModelCacheServiceNear` | A workspace, or a service, has used 95% of its allocation there for an hour |
| `ModelCacheTransportDiffers` | A GPU node is connected to the AI storage over TCP, although its volume asks for RDMA |
| `ModelKeyExpiresSoon` | A key ends in seven days, and again on its last day |
| `ModelLimitRequested`, `WorkspaceLimitRequested` | Someone asks for a higher limit of a key or a member, or of a workspace |
| `ModelLimitDecided` | Such a request was approved or rejected |
| `ModelReviewDue` | An approved model is to be [looked at again](#approve-every-model) in seven days, and again on the day |
| `ModelApprovalDecided` | A request for a model was approved or refused, or its approval was withdrawn |
| `ModelRetirement` | The end of a model that keys call was announced, changed or called off, is 30 or 7 days away, or has come |
| `ModelAvailabilityBudgetBurnsFast`, `ModelAvailabilityBudgetBurnsSlowly` | A model is down so much that its allowed downtime of a month is used up within two days, or five |
| `ModelAvailabilityObjectiveMissed` | A model was down for longer than this month allows |
| `ModelFirstTokenBudgetBurnsFast`, `ModelFirstTokenBudgetBurnsSlowly` | So many answers begin too late that the target of the month is missed within two days, or five |
| `ModelVersionChangeNeedsAttention` | [A change of a model's version](#change-the-version-of-a-model) waits for a person: a limit is exceeded, or the new version does not start |
| `ModelWorkersNotReady` | Workers of a model on several servers run for 30 minutes and are not ready |

The messages go to the channels of the platform. Those for limits, keys, requests, the answers to them and the end of models, and of [the budgets](#a-budget-for-a-workspace), can go to the
people they concern as well: see below. The rules for availability and for the first token measure against the [service level](#service-levels) of each model.

The rule group `usage-exports` has `UsageExportFailed`, and `UsageDatabaseFailed`: nothing was copied into [the platform's PostgreSQL](#a-database-for-your-own-reports) for an hour.

Too few replicas of a model on one server are told by the platform's own rules, such as `KubeDeploymentReplicasMismatch`.

Before you save a rule with an expression of its own, **Check with Past Data** in its form says how many alerts it would have sent in the last seven
days, or in as much of them as Prometheus has.

An upgrade of the platform brings new rules and changes of these, as of every built-in group. What you have changed stays: a threshold, with its
time and its text, a severity, a rule or the group turned off, a rule deleted, and rules of your own. A rule whose condition you have changed gets
no changes of its condition any more. To take the platform's, reset the group, which undoes all your changes in it.

### Alerts to the people they concern

Everyone can have the alerts of their own limits sent to them, by e-mail or to a Slack channel. Nobody gets any before they turn them on: in the
menu of their name, **User Settings** > **Notification Channels**, or from the button on **API Keys** of the workspace.

| Alert | Who can get it |
|---|---|
| API keys and token limits | The owner of the key; the member, for a member's own limit; the administrators of the workspace, for all its limits. It has the end of a key and of a model that the key calls, too. A request for a higher limit goes to the administrators, and the decision to who asked. So does the answer to a request for a model, and to the administrators of the workspace. |
| Workspace budgets | The administrators of the workspace |

An administrator here is someone with the role `<workspace>-admin`. A role of your own does not count, whatever it allows.

- **E-mail needs the platform's mail server.** Set it in **Platform Settings** > **Notification Management** > **Notification Channels**,
  in the tab for mail. The mail goes to the address of the person's account and to no other.
- **Slack takes an app of the person's own**, with the permission `chat:write` and invited to the channel. The token begins with `xoxb-`. Nobody can
  read it in the console afterwards, not even the person; who may read Secrets in `monitoring-federated` can. The cluster must reach `slack.com`
  on port 443.
- Other kinds of channels, such as webhooks, are the platform's alone.
- A change takes effect within a minute. So does the end: someone who leaves the workspace, is no longer its administrator or is disabled gets no
  more of these alerts. With the account, the settings and the token are deleted.
- A person can send a test message every 30 seconds, and ten in an hour.
- The message names the workspace, the key and how much is used, in English. It never has the key.
- One alert can come again when somebody else's begins or ends, if the cluster's monitoring was installed before the console had model services: it
  sends alerts of a kind together, whosever they are, until it is upgraded.
- **If you changed the condition of `ModelTokenLimitNear` or `ModelTokenLimitReached`** before the upgrade that brought this, the owners of keys get
  nothing, as the alert does not say whose key it is. Reset the group and make your change again, with `owner` in its `by (...)`.

The settings are in one `AlertSubscription` for each user (`kubectl get alertsubscriptions`), which only the console writes. `model-registrar` makes the
receivers and routers of notification-manager from it, with the label `notification.petasus.io/alert-subscription`. It puts back what is changed
in those, and never touches others.

## Service levels

A service level says how much of a month a model must be available, and how soon its answers must begin. The console shows for each model
whether it keeps that, and makes a report of each month.

| Target | Built in | What it means |
|---|---|---|
| Availability | 99.5% | In a month of 30 days, the model may be down for 3 hours and 36 minutes. |
| Time to first token | 95% within 5 s | Of the requests that stream the answer, 95% get the first token within 5 seconds. A model for embeddings has no such target. |

**Set them.** For all models: **Model Services** > **Settings** > **Default Service Level**. For one model, who manages the models of its
workspace does it: **Services** > the model > **Service Level** > **Edit Targets**. A change counts for the whole month that runs, and for no
month that is closed. The times to choose from are those by which LiteLLM counts the requests.

**How many calls may fail** is one number for all models together, 1% as built in: **Allowed Failure Rate** in **Default Service Level**, from
0.01% to 20%. Every call that fails counts, those too that a limit refuses. **Failed Requests** on the overview of the cluster compares with it,
and the alert `ModelFailureRateAboveAllowed` tells when more fail. It is in no report.

**Who sees what.** Who views the whole workspace sees everything of its models, with the reports. Someone who only has a key sees whether the
models of that key are and were available, and their planned maintenance: no targets, no reports, and not why a model was down.

### What counts as down

One thing decides it: the checks of the registration controller. It asks each model's server and the gateway every 15 seconds, and makes a test
call through the gateway every 5 minutes, and every minute after one that failed. We chose these checks, and not the calls of the users, for
three reasons: they go on at night, when nobody calls; they take the same way as a user's call; and the controller knows what somebody stopped on
purpose. The downtime in a report is the time from the first check that failed to the first that was answered again, so it agrees with the state
and the events of the model.

| Time | How it counts |
|---|---|
| The model did not answer, or the gateway did not | Down |
| Nobody called the model | As the checks say. It has no part in the time to first token. |
| The model was stopped, with 0 replicas, and its start after that | Not counted. A start that takes longer than the app expects is down. |
| Planned maintenance | Not counted |
| The project is not approved, or the model never ran yet | Not counted |
| Nobody could look: the controller or the monitoring did not run, or the gateway refused the controller's key | **Unknown.** It is not counted as available, and not as down. If the target would be missed with that time as downtime, the report says **Not Confirmed** in place of **Met**. |

- **An upgrade of a model is downtime**, as its one pod is replaced. Plan a maintenance for it.
- A fault that only a call shows, and no check of the server, can be noticed up to 5 minutes late.
- The controller also tells since when a model is in its state. So a time without monitoring is known afterward if the state is still the same,
  and unknown only if it changed in between.

### Plan a maintenance

**Service Level** > **Plan Maintenance**, with its start, its end and a reason. It must be planned 24 hours before it starts, so that nobody turns an
outage into a maintenance afterward. Change the hours in **Default Service Level**, from 0 to 168. It takes 72 hours at most. One that has not
started can be canceled, and one that goes on can be ended early. Whoever can call the model sees it and its reason.

### Monthly reports

A report has the availability, the downtime with each start and end, the time to first token, and the targets of the month. **Download CSV** gives
it with a line for each day and each outage. Days and months are in Korean time. An outage over the end of a month is divided between the two.

- **When a month is closed.** Some minutes after its end, if everything of it is known. A day later, if nobody looked at the model at the
  end of the month. After 7 days at the latest, if the monitoring does not answer. A closed report never changes.
- **Where they are.** For 13 months as `ModelServiceReport` in the cluster. Closed ones also go to the store of the
  [closing files](#closed-months), as `service-levels/2026/12.json.gz`, and stay as long as those.
- **Without monitoring** (`features.lma`), there is the present state only, and no report.
- After an upgrade from a platform without service levels, the reports begin at the upgrade. The rest of that month before it has no record.

The targets and plans are in `ModelServiceObjective`, in the model's project, and the defaults in the `ModelGateway`. Only the console writes them.

## Checks

**Model Services** > **Status** > **Checks** has 28 checks of the gateway, the models, the database and the counting of limits: what is wrong, what to do,
and the page for it. They run every day at 06:00 in the time zone of the cluster, and when you click **Run Checks**. A failed check raises the
alert `HealthCheckFailed`. They call no model, so that they cost nothing at a provider outside.

What each looks at and from which value on it warns, and how to make a file for technical support:
[Checks and Support Bundles](platform-checks.md).

## What it costs

In **Cluster Settings** > **Resource Unit Prices**, set what a core, a GiB of memory, a GPU of each kind and storage cost. **Resource Consumption
Statistics** then shows the cost of a cluster, a workspace, a project and a workload.

- **Choose the currency first.** Changing it later deletes all prices and budgets. Only months that are closed keep their costs.
- The first price of a thing counts from the first day of the month it is set in. Each later one counts from the day you choose, today or
  later. Days are in Korean time.
- **A price in effect can be canceled until a month in which it applied is closed.** See [Take back a price](#take-back-a-price).
- What has no price is not in the sum, and the page names it.
- Each full hour counts, and in it what runs for a part costs that part. The hour that runs now is not there yet.

The statistics have two views:

| View | What it shows | How far back |
|---|---|---|
| **Recent Usage** | A cluster, a workspace, a project or a workload, hour by hour | As far as the monitoring keeps its data, 7 days by default |
| **Monthly Cost** | A month of a cluster or a workspace: the total, each day, by workspace and by project | 13 months, and 5 years for months that are closed |

- The platform stores what each project used, not what it cost. A price that you set later in the month for something that had none counts for the
  whole month, until the month is closed.
- Projects and workspaces that are deleted stay in the months in which they used something.
- **Hours without records are named, not counted as 0.** After the installation or an upgrade the platform reads back what the monitoring still
  has. For that month the pages say since when there are records, and nothing is known of the hours before. Hours after that in which the
  monitoring did not run are named as missing.
- **The two views count a project the same way, and a total differently.** In Monthly Cost a cluster and a workspace cost what their projects
  cost together. Recent Usage measures them as a whole: for a cluster it takes what all its nodes used, with their operating system, if that is
  more than the pods requested. So its total of a cluster can be higher. What is charged to somebody is the one of Monthly Cost.
- **Set a price for traffic with care.** A pod on the network of its node counts all the traffic of the node, and a node has several of them, such
  as `kube-proxy` and the node exporter. The projects `kube-system` and `monitoring-system` so have more traffic than there was. Projects of users
  are right: their pods have networks of their own.

### Take back a price

**Cancel Current Price** is at the price of the CPU and the memory, of a node group, of a GPU, of a storage class and of traffic, and in
**Price History**. It takes the right that setting a price takes.

- **Until when.** As long as no month in which the price applied is closed. After that the action is locked and names the closed month. A
  month is closed a few minutes to seven days after it ends, see [Closed months](#closed-months). A closed month never changes.
- **What applies then.** From the day on which the price began, the price before it. If there was none, the thing has no price, and it is not
  in the sum. A node group whose only price is canceled is removed: its nodes cost what all other nodes do, for the hours already counted too.
- **What is counted again.** All costs of the months that are not closed. The platform stores what was used and works out the cost when
  somebody looks, so **Monthly Cost** follows at once, and the costs of model services and keys within half a minute.
- **A new price** counts from today or later. Only if the thing has no other price left, it counts from the first day of the month.
- A scheduled price is canceled in **Price History**. The two rules of **How Costs Are Counted** cannot be taken back once they apply: set the
  other choice from today.
- The audit records say who canceled which price, from which day it was and who had set it.

**Budgets.** What is used of a budget is worked out anew within five minutes.

- A message that `WorkspaceBudgetNear` or `WorkspaceBudgetReached` already sent is not called back. If the share is below the limit now, the alert
  ends in the list of alerts. With the settings of the installer no message says that it ended, so tell the workspace.
- From above 100% to between 80% and 100%, `WorkspaceBudgetReached` ends and `WorkspaceBudgetNear` begins, with a message of its own.
- If the share is still above the same limit, the alert goes on. If it rises above the limit again, it alerts again.

**Files that were already sent or downloaded keep the old costs**: the exports of usage, and a CSV of a month that was not closed. Send the
export again: it replaces the file.

### Prices by group of nodes, and two rules

**Resource Unit Prices** > **CPU and Memory** has a table of node groups. A group is a name, the labels that its nodes carry, and a price of
a core and of a GiB of memory. A node that several groups have is in the first; one that is in none has the price of all other nodes.

- The price of a new group counts from today. Each later one counts from the day you choose, today or later.
- A group that you remove no longer counts from now on. What was counted before stays.
- An hour is counted by the labels that the nodes have when it is counted, a few minutes after it ends.

**Calculation Basis** > **How Costs Are Counted** has two rules. A change counts from the day you choose, today or later:

| Rule | Choices |
|---|---|
| **Pods with GPUs**: their CPU and memory | **In the GPU price**, or **Separate** at the price of the node. A cluster that gets its first prices starts with the first, and one that had prices before the upgrade keeps the second. |
| **Unallocated Resources**: GPUs, CPU and memory that no pod asked for | **Shown separately** from the cost, or **Shared by the workspaces**, each by its part of the day's cost. A share counts toward the workspace's budget. |

**Monthly Cost** of a cluster shows the cost of its model services, the cost of unallocated resources, and how the GPU hours divide between model
services, other pods and nobody. A workspace sees only its own share. **Recent Usage** does not have the shares.

### What each model service and key costs

**Model Services** > **Usage and Cost** of a workspace shows what its model services cost, for up to 92 days: by service, API key, department and tag, with a
comparison and a forecast for the month. It needs the monitoring of the cluster, and unit prices.

- **A service costs what its pods hold**: their GPUs, CPU and memory, for as long as they have them.
- **Idle cost is a part of it.** GPUs that are held and answer nothing cost the same. That part is shown as idle cost and not put on any key. An hour
  in which the model told nothing of itself counts as idle.
- The rest is divided by the tokens of the calls, input and output alike. Calls without an API key, those of the platform and those of other
  workspaces have lines of their own. So the lines of a service add up to its cost.
- Days are in Korean time. The tab **Calls** counts in days of UTC, as the gateway does, so the two can differ at the start and the end of a period.
- **Names, departments and tags are those of now**, for past days too.
- A member without the permission to see all keys sees only what the calls of their own keys cost.
- The use by key is kept for 13 months. With very many services and keys it can be less, and the newest months stay. It is not in the closing files.

Before an install, the settings of a model show the estimated monthly cost of each profile, at the prices of today. What has no price says so.

### Usage for other systems

In **Usage and Cost**, someone who manages the model services of the workspace can give the numbers to an accounting system in two ways.

**Cost tags** divide the costs in your own way, such as by cost center. Add a tag with its values in the tab **API**, and set the tags of each key
there. A key needs none.

**The API** takes a usage key, which begins with `ksuk_` and is shown once. Who creates it chooses when it ends: after up to 3,650 days, or never. It
reads the usage of its workspace, or of one tag's value, and opens nothing else: no model and no other page.

```sh
curl "https://<console>/kapis/usage.petasus.io/v1/costs?from=2026-12-01&to=2026-12-31&groupBy=service,key" \
  -H "Authorization: Bearer $USAGE_KEY"
```

| Parameter | Value |
|---|---|
| `from`, `to` | Days in Korean time, both included, at most 92. By default from the 1st of the month until today. |
| `groupBy` | One to four of `service`, `key`, `department` and `tag:<name>`. By default `service,key`. |
| `daily` | `true` for lines of each day |
| `hourly` | `true` for lines of each hour of the last 7 days. Only `tokens` has it, as costs are known by the day. |
| `format` | `json` or `csv` |

`/kapis/usage.petasus.io/v1/tokens` takes the same and leaves out the costs. `cached_input_tokens` are the input tokens that came from the KV cache.
They are counted from this version on, and of a key only where the model's server tells them. A key may ask 60 times a minute. **Replace Key** makes a
new one and ends the old one at once.

**Exports** send the same lines as files to an S3 storage, each day at 02:00 or on the 1st of the
month at 03:00.

- A platform administrator opens an object storage for it first, with the use for usage exports. The workspace sees its name, and neither the address
  nor the key.
- A workspace can also name a bucket of its own, with its own access key. It works only at the addresses that a platform administrator allows, in
  **Usage Export Addresses** in **Settings** of the cluster's model services. None are allowed at first. **Test Connection** in the dialog writes
  a small file and deletes it. Each file is then sent by the platform, and its address is checked again each time.
- The file of a day or a month has one name. Sending it again replaces it, so nothing is counted twice.
- A file waits up to a day for hours without records. It then goes without them and says so, and goes again when they come within a week.
- A file that cannot be sent is tried again every half hour, and the rule `UsageExportFailed` in the rule group `usage-exports` alerts. The tab
  **Exports** has the reason. While the gateway is away no file is sent, as only the gateway has the names of the keys.
- The files of days can differ from the file of the month by some millionths, as each is rounded by itself.

### A database for your own reports

The platform can copy what was used, what it cost and the decisions on models into a PostgreSQL in the cluster, so that a reporting tool can ask it in SQL. It is off until
you turn it on, in **Model Services** > **Settings** > **Replicas and Capacity**, in the row **PostgreSQL platform**. Only an administrator of the platform can.

- **Install a new database** installs the app `postgresql-cluster` in a project of the workspace `platform-services`. It needs `cloudnative-pg`. A database that
  is there already can be chosen instead, but only one of that workspace, as it gets what every workspace used.
- **It is copied every hour,** over TLS. If the database does not answer, it is tried again every five minutes, and then everything since the last copy is copied.
  After an hour the alert `UsageDatabaseFailed` is sent.
- **It is a copy.** The console reads nothing from it, and you may delete it: a new one is filled again with what the platform still keeps.
- **Records are deleted** when they are older than the [closing files](#closed-months) are kept.
- **For a reporting tool,** use the account of the Secret `<database>-reader` in the project. It can only read. The address is
  `<database>-rw.<project>.svc`, port 5432.
- The records of decisions have the names of those who asked and who decided. Nothing leaves the cluster.

The tables are in the schema `petasus`:

| Table | What a row is |
|---|---|
| `resource_usage` | What a project used of a resource on a day, with its `unit`. Days are Korean days. The project `*` is what nobody had asked for. |
| `model_usage` | What a model used or answered on a day, by the key that called it |
| `monthly_cost` | What a project cost in a month, with its share of what is shared. `cost` is empty for what has no price. `closed` tells whether the month can still change. |
| `model_requests`, `model_decisions` | Who asked for a model, and who approved or rejected it, when and why |

A later version can add tables and columns, and does not change these. The tables whose names begin with `copied` and `last` are the platform's own.

**Stop Copying** leaves the database and its records where they are. To remove them, delete the app.

### Closed months

After its end, a month is closed: what each project used, the prices and the costs are written to a file, and **Monthly Cost** shows the month from
that file. A later change of a price, a budget or the currency does not change it any more.

- **When.** A few minutes after the month ends, if there are records of all its hours. If hours are missing, after 3 days, and at the latest after
  7 days. [Take a wrong price back](#take-back-a-price) before that. If the store of the files does not work, the month stays open until it does.
- **Download CSV** in **Monthly Cost** gives the month of a cluster, or of one workspace, with a line for each day, project and resource. Whoever
  sees the month may download it. A month that is not closed yet has `-not-closed` in the name of its file.
- The columns have the names of the [FOCUS specification](https://focus.finops.org/), and our own begin with `x_`. The file does not conform to
  FOCUS in full: `BilledCost` is the cost that the platform worked out, not an invoice, and it is empty for what has no price. The times are in UTC,
  so a Korean day starts at 15:00 of the day before. `x_ChargeDate` has the Korean day.

**Where the files are.** In each cluster, in the bucket `resource-usage` of the SeaweedFS that also has the packages of the App Store:

| File | For |
|---|---|
| `2026/2026-12.json.gz` | The console. It has a checksum. |
| `2026/2026-12.csv.gz` | The whole month as CSV |

**How long.** 5 years. Change it in **Resource Unit Prices** > **Calculation Basis** > **Change Retention Period**, from 1 to 10 years. Files that
are older than the new period are deleted within a day.

**What can be lost.** On a cluster whose volumes are on the disks of the nodes (`openebs-hostpath`), files go with the disks they are on. What then
happens, without an external storage:

| What is gone | What happens |
|---|---|
| A file of the last 13 months | It is made again within a day, with the prices of its time. **Monthly Cost** says so. |
| A file of an older month | **It is lost for good.** **Monthly Cost** says that it cannot show the month. |

**If a law or a contract asks you to keep the costs, do not rely on this store alone.** Add an external storage, or download the CSV after each
month is closed and keep it outside the cluster.

A cluster without the App Store (`appStore.enabled: false`) closes months only with an external storage. Without one, it shows the last 13 months,
at the prices that are set now.

### If a node of the store fails

The store of the closing files and of the App Store's packages has one member, on one control-plane node. With three control-plane nodes, it can have
three (`appStore.replicas: 3` in the values of the console's chart, `petasus-kaas-kubesphere`). Each file is then on two nodes.

On a KaaS cluster with three control-plane nodes, the resource manager sees to it: a new cluster has three members from the start, and one made
before gets them with the next upgrade of its console. It gives the control-plane nodes the time to drain, too, an hour each. The annotation
`addons.petasus.io/app-store-members` of the cluster says that it did. Elsewhere, set the value and the times yourself.

| What happens | One member | Three members |
|---|---|---|
| A node stops | No package is read or uploaded, and no month is closed, until the node is back | The store goes on. For up to one and a half minutes, single requests wait or fail: try again. The same, for some seconds, when the node is back. |
| A node is lost with its disk | **All files are lost** | No file is lost. The new member copies what is missing by itself. |
| Two nodes are lost with their disks before the copies are made again | | **Files are lost**, those that were on just these two |
| A Kubernetes upgrade replaces the nodes one after another | **All files are lost**, if the volumes are on the disks of the nodes | No file is lost. The next node waits until the copies are complete, but no longer than its time to drain: an hour, where the resource manager set it. |

- **A package uploaded just before a node was lost can be missing**, although the console said that it was uploaded: the list of the files reaches the
  other members a moment later. The version is then in the App Store, but does not install. Delete the version and upload the package again. If the
  node comes back with its disk, the package comes back too.
- **From one to three.** The files stay. The store is away for about a minute. Do it when all three nodes are `Ready`.
- **From three back to one** is refused, because one member does not have all files.
- **What it takes.** Three times the memory (256 MiB requested and 1 GiB at most for each) and three volumes of 20 GiB, which hold about 30 GiB of files.
- To see it, run `kubectl get pods -n petasus-system -l app=seaweedfs`. A new member is `2/2` once all files have two copies.

**Three members are not a backup.** A file that someone deletes is deleted on all of them.

### Closing files in an external S3 storage

The closing files can also be kept in an S3 storage outside the cluster. Every file is copied there, also those of the months closed before. The
store in the cluster stays the first one: months are closed and shown without the external one, and its copy is retried until it succeeds. A file
that is lost in the cluster comes back from the copy, whatever its age.

Only a platform administrator can set it, on each cluster:

1. In the storage, make a bucket and an access key with the policy below.
2. In **Resource Unit Prices** > **Calculation Basis** > **Storage Location**, click **Add External Storage**.
3. Enter the address, the bucket and the key. For AWS, the address is one such as `https://s3.ap-northeast-2.amazonaws.com`, and the region has to
   match it. Leave the prefix as it is, unless you have a reason. For a certificate of your own CA, enter the CA's certificate.
4. Click **Test Connection**. It writes a small file, reads it, lists the prefix and deletes the file. Then click **OK**.

The first copies come within some minutes. **Storage Location** shows how many months are copied and how many wait.

**The least rights.** Replace the bucket and the prefix with yours:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": "s3:ListBucket",
      "Resource": "arn:aws:s3:::petasus-billing"
    },
    {
      "Effect": "Allow",
      "Action": ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"],
      "Resource": "arn:aws:s3:::petasus-billing/petasus-1a2b3c4d/*"
    }
  ]
}
```

- **Do not limit `s3:ListBucket` to the prefix with a condition.** AWS then answers that access is denied where a file is not there yet, and the test
  says that the key may not read.
- **The key** is in a Secret in the namespace of the platform, and no page or API shows it again. To change it, click **Edit External Storage**.
- **Clusters can share a bucket**, each with its own prefix. The file `petasus-cluster.json` in the prefix says whose it is, by the UID of the
  namespace `kube-system`. A cluster writes and deletes nothing in the prefix of another one, or in one that already has other files.
- **The retention period** counts for both. Files that are older are deleted in the external storage too.
- **Object Lock, or a key without `s3:DeleteObject`.** Copying works. A delete that the storage refuses is shown in **Storage Location** and is not
  tried again until you save the settings again. In a bucket with versions, the old versions stay after a delete: remove them with a lifecycle rule.
- **Another address, bucket or prefix.** All files are copied to the new place, and those in the old place stay there. Without a store in the
  cluster they are not copied, and months older than 13 months can then not be shown.
- **The network.** `ks-apiserver` and `ks-controller-manager` have to reach the address themselves. They use no proxy and follow no redirect, and they
  refuse addresses of the cluster itself, loopback and link-local ones.
- **http** sends the files without encryption. The console warns of it.

| **Storage Location** says | Do this |
|---|---|
| The address did not answer | Check the address, the port and the firewalls between the cluster and the storage. |
| The certificate is not trusted | Enter the certificate of the CA, and use the name that is in the certificate. |
| The storage refused the access key | Enter the key again. |
| The access key is not allowed to list, read, write or delete | Compare the key's rights with the policy above. |
| The clocks differ too much | Synchronize the time of the nodes and of the storage. |
| The prefix belongs to another cluster | Enter another prefix. For a cluster that was installed again, see below. |

**A cluster that was installed again** has another UID, so the files of the old one belong to another cluster for it, and it does not take them
over. Give it a prefix of its own. The old months are in the storage as CSV, in `<prefix>closing-files/2026/2026-12.csv.gz`.

### A budget for a workspace

In **Resource Unit Prices** > **Budgets**, set what a workspace may cost in a month. The workspace sees its budget in **Monthly Cost**.

- **A budget stops nothing.** At 80% the rule `WorkspaceBudgetNear` alerts, and at 100% the rule `WorkspaceBudgetReached`. The rule
  `WorkspaceBudgetExpected` alerts before that, when the workspace will go over the budget at the rate of its use so far: that of this month, or
  that of the next month by the last seven days. It is silent in the first seven days of a month. All are in the rule group `workspace-budgets`. The messages go to the channels of the platform, and to
  [the administrators of the workspace who want them](#alerts-to-the-people-they-concern).
- It counts from this month or from the next, as you choose, and each month starts at 0. Past months keep the budget they had.
- A limit in tokens is another thing: it stops the calls of a key. See [Limits in tokens](#limits-in-tokens).

## How many replicas a model has

Set it on the tab **Capacity** of the model's page. It needs the app `vllm` 1.5.0 or later, and the right to change the apps of the project.

| | |
|---|---|
| **Manual** | The number that you set |
| **Automatic** | Between a minimum and a maximum, by the requests that wait. At the times of the **Schedule** the minimum is higher. It is never below 1 |
| **Rest** | No replica while nobody needs the model. See [Let a model rest](#let-a-model-rest) |

Before a change can be saved, the console checks it for the most replicas it allows: the quotas of the project and the workspace, the GPUs
of the cluster, and whether several pods can read the model. A model on a volume of one node needs a storage class with ReadWriteMany first.

A replica is added within one to two minutes after more requests wait than the settings allow, and answers after its start. No further one
is added until then. The tab shows how long the last start took, and on what. Only the first start downloads the model: it stays on its
volume, and a shared volume has it for all replicas. An image, of the engine or of the model, is downloaded once by each node: turn on **Download the engine
image to the nodes ahead** to have them on all GPU nodes before a replica needs them. A second version downloads its model before it takes GPUs.

**What it goes by.** The app makes the metric `hpa_vllm_load` in the platform's Prometheus, and the platform's Prometheus Adapter gives it to the
autoscaler. Nothing has to be set in either. To see it for a model:

```sh
kubectl get --raw "/apis/external.metrics.k8s.io/v1beta1/namespaces/<project>/hpa_vllm_load?labelSelector=service%3D<app>"
kubectl describe hpa <app> -n <project>
```

With no value the number of replicas stays as it is: a model that is not measured is not taken for one without load. The schedule works all the same.

**The schedule** is applied by `model-registrar`, every 15 seconds. It changes the `minReplicas` of autoscalers with the label
`models.petasus.io/autoscaling`, and a policy of the cluster refuses it any other change. While it does not run, the last minimum stays.

**Parallel Weight Loading** reads the weights with several threads at once. It is off, and was not tested on GPUs.

### Let a model rest

A model that rests has no replica, and its GPUs are free for others. It is off until somebody sets **Idle Time** on the tab **Capacity** of the
service, or with **Apply** beside the model in what can be saved under **Usage and Costs**. Whoever may stop the model's workload can. It rests

- **after a time without requests,** of 5 minutes at least. This needs the service to be in the gateway, which tells of the requests. Those that
  go past it, and the tests of the platform, do not count.
- **at set times,** such as nights and weekends. It is started at their end, or so many minutes before as was set, and sooner where its last start
  took longer.

Both ways:

- **A request starts it.** That one, and those until the model answers, get the status `503` with the code `service_resting`, and `retry-after` says how
  long the last start took. No request waits in the gateway for the start. Within a set time the model then stays until no request has come for 30
  minutes, or for the time without requests where that is shorter. A model that is in use when such a time begins goes on in the same way.
- **The requests that have begun are answered.** First the gateway refuses new ones, about 30 seconds later the replicas go, and each pod ends what it
  has begun. Settings and volumes stay.
- **The GPUs may be taken** by others when it is to start: then it waits for free ones, as a new model does. Do not let a model rest that has to answer
  at once.
- **What somebody does by hand comes first.** Whoever starts the model within a set time has it until that ends. A model that somebody stopped stays
  stopped. An upgrade of the app starts it, unless the app keeps its number of replicas.
- **These do not rest:** a model that a model group leads to, as a request of the group could not start it, one whose requests are stopped in an
  emergency, one whose version is being changed, and a new one that waits for its first GPUs.
- The time does not count as time in which the service was down, and the requests refused in it do not count as failures.

`ks-controller-manager` does it, and `model-registrar` has the gateway refuse the requests. If nothing is heard of the gateway's requests for ten minutes,
the models that rest for want of requests start, as nobody would learn of the next one. Those at set times go on, and start at the end.

In Kubernetes it is `spec.rest` of the `ModelServiceObjective` of the app's name, which only the console writes, and `status.rest` has what the model does
now. The `Deployment` has the events `ModelResting` and `ModelWaking`.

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

Images, videos, audio and files have to be inside a request, as `data:` URLs. The gateway refuses a request that has another address for them with
the status `400`, for every model: a model's server would open it from inside the cluster. An address in a text is not touched.

What a model answers to depends on the model: one of the kind `embedding` does not chat. The page of a model in the App Store lists it under
**API Compatibility**, with the limits of a key that hold, if the model was tried. None of the catalog's models has the paths for content, audio and images. The keys that you make may call more paths inside the cluster.
[What is public](../stacks/llm-gateway.md#what-is-public) has the details.

### What each workspace is kept from

vLLM keeps the beginnings of the prompts it has seen, its KV cache, and answers the same beginning sooner. If workspaces shared that, one could find out
by the time to the first token what another has asked. So the gateway gives every call to a vLLM server the salt of its workspace, and vLLM shares its
cache only between calls of one salt.

- **It cannot be turned off or chosen by a program.** The gateway takes `cache_salt`, `kv_transfer_params` and the header `x-tenant-id` out of every call.
- **A call that cannot have a salt is refused** with the status `500`. The salts are made from `cache-salt-key` in the Secret `litellm`. With another
  key there the caches start empty, and nothing else is lost.
- vLLM takes no salt with `/v1/rerank`, `/v1/moderations`, `/v1/audio/speech`, `/v1/audio/transcriptions`, `/v1/images/edits` and
  `/v1/responses/compact`. So **these calls to a vLLM server are refused.** Where the workspaces that use such a model may share its cache, or it has none,
  allow it for a model that you [added in LiteLLM itself](#add-a-model-in-litellm-itself): `"petasus_shared_cache": true` in its `model_info`.
- A vLLM server that you add by hand has to have the provider **Hosted VLLM**, `hosted_vllm/<model>`. With the provider OpenAI LiteLLM does not
  know what it is, and it gets no salt.

A model with several pods, or with automatic replicas, gets the calls of one conversation in the same pod, whose cache has its beginning. Nothing has to
be set for it; the app `vllm` has to be 1.5.0 or later. A program says which calls are of one conversation with the header `x-litellm-session-id`. Without it,
the gateway knows a conversation by how it begins: the system prompt and the first message of the user. A new conversation goes to the pod with the fewest calls.
A program that begins every call with the same examples, before the question itself, sends them all to one pod: let it give each call a header of its own.
Embeddings, and calls of `/v1/completions`, go to all pods in turn. If the pod of a conversation does not answer, another one does. While the version of the model changes, calls go to any pod.

### Coding tools

The page of a key has under **Connection** what to enter in Claude Code, Codex and OpenCode. The model has to be able to call tools:

- **vLLM needs the tool call parser of the model's family** in `extraArgs`, such as `--enable-auto-tool-choice --tool-call-parser qwen3_coder`. The models
  of the App Store have it. Without it the calls of tools come as plain text, and the coding tool does nothing with them.
- **Give it a long context, 64K tokens or more.** Before a word of the person, Claude Code sends about 12,000 tokens, Codex 9,000 and OpenCode 8,000.
  The settings on the page name the length of the model, as its server says it. Where the server says none, they leave it out: Claude Code then takes
  the model for one of a million tokens. Set `CLAUDE_CODE_MAX_CONTEXT_TOKENS` yourself then.
- A coding tool sends many calls. Give its key a monthly limit, and one by the minute.
- What the tool asks the person for, such as the right to run a command, is the tool's matter. The gateway does not see files, only what the tool sends.

| Tool | Tested with | Path | Reading and editing a file |
|---|---|---|---|
| Claude Code | 2.1.358 | `/v1/messages` | Worked on 2026-12-31 |
| Codex | 0.180.0 | `/v1/responses` | Worked on 2026-12-31 |
| OpenCode | 1.19.6 | `/v1/chat/completions` | Worked on 2026-12-31 |

We ran each with the settings of the page through the gateway's image `v1.115.1-oss.3`. **A stand-in answered in the place of the model**, one that calls
the tools it is offered. How well a real model does it has not been tested: try it with yours first. Codex warns that it has no metadata for the
model, which is harmless.

## Batch inference

In the workspace under **Model Services** > **Batch Inference**, a person has a model answer a file of requests in the background, such as
over night. The file is on a volume of a project, and the results are written beside it. A page cannot upload or download it: people use the
volume as they do now, such as from a notebook.

**The file** has one request in each line, in the format of the OpenAI Batch API. The model is the one chosen for the job, under the name that
programs call:

```json
{"custom_id": "q-1", "method": "POST", "url": "/v1/chat/completions", "body": {"model": "rag/chat", "messages": [{"role": "user", "content": "Hello"}], "max_tokens": 200}}
```

- `url` is `/v1/chat/completions`, `/v1/completions`, `/v1/responses` or `/v1/embeddings`. Every `custom_id` is there once. An answer cannot be a stream.
- A file has up to 100,000 requests and 1 GiB, and a line up to 8 MiB.
- Before the first request, the file is checked. With one wrong line nothing is sent, and the page names the first wrong lines.
- **Set `max_tokens`.** The check estimates the tokens from it. If fewer are left in the month, the job waits until its creator says to start anyway.

**The results** are two files, `<file>.<job>-<id>.results.jsonl` and `<file>.<job>-<id>.errors.jsonl`. They have the lines of the OpenAI Batch
API, in the order in which the answers came: match them by `custom_id`. After 30 days, or the time chosen for the job, the job and these two
files are deleted. The file of requests stays.

### Who may do it, and whose tokens it uses

| To | A person needs |
|---|---|
| See the jobs of a project | The right to see its workloads |
| Make, stop and delete one | The right to create Jobs, and to read volumes and secrets, in the project, as the roles `operator` and `admin` have |
| Make and start one | Also **Model Service Use** in the workspace |

- **Only the person who made a job starts it again,** as it uses their limits.
- **The tokens count toward that person,** and toward the workspace. For each run the console makes a key for the job, which shows in **API Keys**
  as `batch-<project>-<job>-…` and is revoked at the end. A person can choose a key of their own in a Secret of the project instead, such as one with
  a limit by the minute. A key of somebody else is refused.
- **Questions and answers are in the files alone:** not in the log of the pod, the events or the console. So who may read the volume may read them.
- **For a request that failed, the gateway keeps the words of the model server** as the reason. Some servers repeat a part of the question in it.

### What it does to the others who use the model

A job sends 4 requests at once unless its creator chooses otherwise, up to 32. When the model or the gateway answers that it is busy (`429` or
`503`), the job sends fewer, and waits as long as it is told. It does not go before or behind other calls, as the model server treats them all the same: for a large
file, have people choose hours at night.

A pod that is lost, such as with its node, is replaced, and goes on after the last answer that is in the file. Requests that were on their way are asked
again, at most as many as are sent at once.

### What you need for it

- **The image `model-runner`** of the platform's chart (`image.model_runner_repo`). It runs in the projects of the people, so every node must be able to
  pull it without a pull secret. In a cluster without the internet, put it in the registry that the nodes use.
- **Room in the quota of the project** for one pod of 50m CPU and 128 MiB, with limits of 1 CPU and 1 GiB.
- **A network policy that lets the project reach the gateway,** if the project has rules for outgoing traffic.
- The pod is not root, and passes Pod Security `restricted`. It runs as user and group 65532. Where the files of a volume belong to somebody else and the storage does
  not change that, as with NFS, a person enters the IDs of that user in the job.

## Benchmarks

On the page of a model (**Model Services** > **Services** > the model > **Benchmarks**) a person measures how many requests a second it answers
within a goal, such as the first token within 2 seconds and 40 ms between tokens. The goal is kept when 95 of 100 requests stay within both,
and at most one of 100 fails. The number of requests at once goes up until the goal is missed, and then the limit is searched to within 10%.

| Run on | What happens | What can be measured |
|---|---|---|
| Separate copy | The app is installed once more under another name, and deleted at the end with its volume. It needs the GPUs of one configuration, and downloads the model again. Nobody else's calls get slower | The current configuration, and up to three others, one after the other |
| Running service | Nothing is installed, and the people who use the model wait longer. It stops when their first token takes more than three times the goal for a minute | The current configuration |

- **It needs an app with the chart `vllm`,** for a chat model. Other configurations need version 1.5.0 of that chart or later in the app.
- **It takes a while:** about 15 minutes for each kind of requests and configuration, and the time that a copy takes to start.
- **A copy is not registered with the gateway,** is not in the list of models, and does not count toward anybody's tokens. It is an app in the
  project while it runs, and it counts toward the project's quota.
- **The numbers of a model without a GPU are not shown.** They say nothing of a model's speed.
- A copy that Helm cannot delete, such as when its creator lost the right to it, gives its GPUs back all the same. The page then says that the app
  is still there.

| To | A person needs in the project |
|---|---|
| See the benchmarks | The right to see its workloads |
| Measure with a copy | The right to install apps, to create Jobs, and to read Secrets |
| Measure the running service | The right to change its workloads, to create Jobs, and to read Secrets |

The pod that measures is that of [batch inference](#what-you-need-for-it), with the same image. It asks the model server itself, not the gateway. While it
measures, a network policy lets it in, and only it.

## Model groups

A model group is one name that several models of a project answer, such as `chat-prod/support-chat`. A program calls the name, and the models behind it can
be changed without a change to the program. Who may install apps in the project makes one, in the workspace under **Model Services** >
**Services** > **Create Model Group**, or in Kubernetes as a `ModelRoute`.

- **By order:** the first model answers. When it fails, the next one does.
- **By share:** the calls are shared out by percent. The box below lets the others take over the calls of one that fails. Without it, a call may be tried
  again on the same model, and fail.
- **By difficulty:** a small model judges how hard a question is. **Judge Only** records that, and the large model answers everything. With **On** the
  small model answers the easier questions, once [a test has passed](#test-the-choice-by-difficulty). Judging uses tokens of the caller.
  When one of the two fails or takes too long to begin, the other answers, and after both of them the models that were added to the group, one by one.
  When the small model cannot judge, the large model answers. A group by difficulty needs the `litellm` app 1.4.9 or later for this.
- An answer that has begun is not moved to another model: if it breaks off, the program has to ask again.
- A request that is too long for one of the models goes to one that can take it, and one that is too long for all of them gets `400`. By difficulty,
  such an answer has the header `x-petasus-replaced: length`. The gateway estimates the tokens of a long request, so one near the limit may go to the longer model too.
- A key that may use only selected models needs the group's name in its list. A group never reaches a model of another project.
- **Report of the month:** the page of a group gives a CSV file with its calls of each day, by the model that answered, in days of UTC. The models are those
  that the group has now. A group by difficulty has no such report, as its calls are counted under the names of its models.
- **Retire Service:** a group is retired [as a model is](#retire-a-model), with the same notice. Only the name goes. The models in the group stay as they are.

### Test the choice by difficulty

**On** can be selected only while a test shows that no more than 5% of the hard questions go to the small model. **This has not been tried with large
models: try it with a group that no program calls yet.**

1. Have people who know the work collect 200 questions or more in the language of your users, and rate each one `easy` or `hard`. Each level needs 20
   questions or more. No such set comes with the platform.
2. Write them to a JSON file of at most 900 KiB, with up to 1,000 questions of up to 4,000 characters:

   ```json
   {"name": "hr-2027", "version": 1, "language": "ko", "questions": [
     {"id": "q1", "text": "연차는 며칠인가요?", "level": "easy"},
     {"id": "q2", "text": "육아휴직과 연차를 이어 쓰면 급여는 어떻게 계산되나요?", "level": "hard"}
   ]}
   ```

3. Make a model group by difficulty with **Judge Only**, open it, and click **Run Test**. The small model rates each question as it does for a call,
   and no model answers it.
4. The result has how many of the easy and of the hard questions got each level. Select **On**, and up to which level the small model answers. Levels with
   which too many hard questions would go to the small model cannot be selected.

- A result is of these two models in these versions. When either gets another version, the large model answers everything again and the group is
  **Degraded**, until a new test passes.
- Both models have to say which version they run: a commit of Hugging Face, or an image with its digest. A model in a folder of a volume cannot be tested,
  as its files can change.
- A test in which the small model gives no level to more than 5% of the questions, such as when it takes longer than 2 seconds, does not pass.
- The questions are deleted after a day. The group keeps the counts, and the log and the audit log have none of the questions.
- After an upgrade of LiteLLM run the test again: it may ask the small model in other words, which the console does not notice.

## External API connections

A model group can also have models of a provider outside, with an API like OpenAI's. **What people ask those models leaves the company.** None can be
used until you add a connection under **Model Services** > **Model Management** > **External API Connections**:

1. Enter the address, such as `https://api.openai.com/v1`, and the key, and click **Test Connection**. The address has to be on the Internet, with `https`.
   The console never shows the key again, and neither LiteLLM nor any workspace gets it.
2. Enter the models by the provider's names for them, and select the workspaces that may use them.
3. Set **Monthly Tokens** if there is to be a limit. It is for all workspaces together, and works with a delay of some minutes: what runs or arrives in
   that time is over the limit. Set a limit at the provider too.

The workspaces then find the models when they make a model group. A group with one says so, as do the Playground and each request in the **Request Log**
that such a model answered. A request that an external model failed to answer, and one of the cluster's then did, is not marked there, but its
question left the company too.

- **Block Calls** stops the calls to a provider within a minute, for all workspaces.
- What the provider charges is not in the console's costs. See the provider's bill.
- The calls leave from the pods of `model-egress` in `petasus-system`. Where a firewall is in the way, let these reach the provider on port 443. A proxy
  for outgoing calls is not supported.
- To have no other way out of LiteLLM, turn on `limitEgress` of the stack.
- A workspace that is deleted and made again with the same name may use what the old one could. Take its name out of the connection when you delete it.

## Add a model in LiteLLM itself

A program outside every workspace can use a model that you add by hand, such as one of a provider whose API is not like OpenAI's, or a server outside
the cluster. Neither the approval list nor the external API connections have a say in it:

1. In LiteLLM, open **Model Management**, and click **Add Model**. Choose the provider, and enter the model's name and the provider's key.
2. Give it a name without a `/`, such as `gpt-large`. Names of the form `<project>/<app>` are for the cluster's models. Do not add a model
   named `*`: no model of the cluster can be registered beside it.
3. Set its prices if LiteLLM does not know the model, or no budget ever stops it.
4. Add the model to the `models` of the keys or teams that may use it.

LiteLLM must reach the provider. With `limitEgress` on it does not, until you
[allow the address](../stacks/llm-gateway.md#allow-the-clusters-models-only). What people write to such a model leaves the cluster.

## Back up

**Nothing is backed up until you set it up.** The console does it, in **Cluster Settings** > **Backup**: [Backup and Restore](backup.md) says how to
set it up. The model service needs two policies:

| Policy | What to choose | What it keeps |
|---|---|---|
| **PostgreSQL databases** | The project `llm-gateway` under **Projects with All Databases** | `litellm-db`: the keys, the teams, the limits, what is used, the models added by hand, and in the database `guardrails` what the [guardrails](#guardrails) found. `langfuse-db`: Langfuse's accounts. |
| **Projects and cluster** | The project `llm-gateway` and those with models, or **All projects**, and the cluster-scoped objects | The Secrets, such as `litellm`, whose `salt-key` the providers' keys in the database are encrypted with. The apps of the models. The approval list, the prices, the approvals of models' own code, and what each project used and cost. |

**Download the recovery key**, and keep it outside the cluster. The Secrets are encrypted with it. Without them the database is there again, but
the providers' keys in it cannot be read, and the master key is another.

These are left out, or need more:

- The files of the models are downloaded again.
- The traces, in ClickHouse and SeaweedFS, are backed up as files while they are written, and may not fit together after a restore. With
  [an S3 storage of your own](../stacks/llm-gateway.md#use-an-s3-storage-of-your-own), its bucket takes the place of SeaweedFS's volume.
- The closing files of the months can also go to an [external S3 storage](#closing-files-in-an-external-s3-storage), for the retention period.
- Who did what, and the log of calls, are kept for years by [Record Retention](record-retention.md), in an S3 storage.

A platform without the page **Backup** backs up the database alone, with a [version of the template of your own](../stacks/postgresql.md#backups). Keep the
Secrets `litellm`, `litellm-api-key`, `langfuse` and `langfuse-api-key` in a safe place then, and the approval list and the prices in a file:

```sh
kubectl get modelgateway,resourcepricelist default -o yaml
```

## Restore

**The cluster is lost:** restore the whole backup into a new cluster, as [Into a new cluster](backup.md#into-a-new-cluster) says. The keys that people have
go on working. Point the public address to the new cluster. The models start when they have been downloaded again. What was made in the last
minutes before the loss is gone.

**Something in the database was deleted or changed by mistake:** restore the database to a moment before it.

1. In **Backup** > **Backups and Restores**, click **Restore Database**. Choose `llm-gateway/litellm-db`, the moment, and a name such as `litellm-db-2`.
   It is made beside the old one, which stays as it is and goes on.
2. Look into it, and copy back what you miss:

   ```sh
   kubectl exec -it -n llm-gateway litellm-db-2-1 -c postgres -- psql litellm
   ```

3. Delete it when you are done: `kubectl delete clusters.postgresql.cnpg.io litellm-db-2 -n llm-gateway`.

To put the restored database in the place of the old one, change the host in the task `litellm` in a version of the template of your own. What was made
after the moment you restored is gone then: keys, teams, models added by hand, and what was used. The controller's key comes back within five
minutes, and the cluster's models after that, without your help. **Keys that somebody revoked after that moment work again**: revoke them again.
Those of a person whose keys were all revoked at once are revoked again by themselves. We have not tried that exchange as a whole.

## Upgrade

Do one part at a time, and wait until it is **Healthy** and the models are `Ready` before the next.

| What | How | What people notice |
|---|---|---|
| LLM Gateway | Open the stack, click **Edit Parameters**, and choose the new version. First read the parts "Upgrade from" of [its guide](../stacks/llm-gateway.md), and make your own changes to the template again, if you have any. | Calls go on: the pods of LiteLLM are replaced one after another, and each ends its answers first. |
| A model | [**Versions** of the model](#change-the-version-of-a-model), or upgrade the app | With **Versions**, calls go on. With an upgrade of the app, or a change of its values, **the model is away** until the new pod has loaded it, from minutes to an hour. |
| The console | As the platform's own guide says | Calls go on. While `model-registrar` is replaced, no model is added or taken away. **Open and save each workspace role you made**: it keeps the rules it had when it was saved, and new pages can need new ones. |

At an upgrade of the app a model with [more replicas](#how-many-replicas-a-model-has) stays: its pods are replaced one after another.

**A model that starts again needs its GPU once more**, and another app that waits for one could take it. So the platform has the PriorityClass
`petasus-model-server`, which new pods of model servers get: of the pods that wait, they are placed first. It pushes away nothing that runs, not even an app
without a priority. Nor does it keep a GPU free: an app that is placed in the seconds between the old pod and the new one has it. The console warns
before a change of the engine's settings that restarts the model while others wait for GPUs. Look at **GPU Nodes** before an upgrade. A model from before
gets the class with the upgrade to `vllm` 1.5.0.

## Change the version of a model

Open the model in **Model Services**, then **Versions**. It has each version that ran: the engine, the model, its revision and its settings. The 10
latest stay. After an upgrade of the app that left all of these as they were, the version stays the same, and the list shows the app's new version for it. For
a version that no longer runs the list names no version of the app: to go back brings back its engine, model and settings, in the app as it is now.

**Create Version** starts another version of the app, or another model or revision, beside the running one. The people who call the model notice nothing: the name,
the address and the keys stay. Before it starts, the page says what changes and whether the cluster has the GPUs for one more pod. If it has not, it
does not start.

| Step | What happens |
|---|---|
| Start | The new version loads the model. All requests go to the old one. |
| 5, 25, 50 % | A part of the requests goes to the new version. You click for each next step. The pods move along: there is never more than one more than before. |
| 100 % | All requests go to the new version. The old one keeps one pod for an hour, to go back at once. |
| End | The old version is removed. No pod restarts. |

Each step is judged after 30 minutes and 100 requests to the new version: at most 1 % of them may fail, and 95 % must have their first token within 3.5
seconds. You can set other limits at the start. The page never calls a version good without figures: when the cluster has no monitoring, or nobody calls
the model, it says that no verdict is possible, and you decide.

Over a limit, the new version gets no larger part. Its part stays as it is, and the rule `ModelVersionChangeNeedsAttention` tells the operators, unless you chose **Roll back
automatically**. **Roll Back** works at every step, also after the change, with an older version of the list.

A version that its engine surely cannot run is refused before anything starts, also on the way back to an older one, and the page names the reason:

| Refused | A warning only |
|---|---|
| The new vLLM does not have the model's architecture, and another version of it does | Nobody knows the architecture, or no list of the platform has it |
| The model has adapters, and the new vLLM takes none for its architecture | |
| The new vLLM does not know an argument, or a parser for tool calls or reasoning, that the settings have | |

What each vLLM has comes in the app's package, from version 1.5.0 of the chart `vllm` on. After a warning the change can start: the new pod asks its
vLLM before it loads the model, and gets no requests if the answer is no. A model with code of its own is not judged by its architecture. An upgrade of the
app outside **Versions** is not checked like this: there the new pod alone says no, and the old one stays.

Where every model needs an approval, a version whose model has none is refused before it starts. If the approval goes away during the change, the new version gets no
requests from then on, the old one gets its pods back, and the page says why. Approve the model, and the change goes on, or roll back.

What can go wrong keeps the old version serving: a new version that does not start, or that its engine does not support, gets no requests. If the gateway is away, the
parts stay as they are. While a change runs, the console refuses an upgrade of the app, a stop, and another number of replicas. Autoscaling and its
schedule wait: the pods stay as many as they were at the start. After the change they go on for the version that is left. If someone changes the app past the console, with
`helm` or `kubectl`, the change ends, and the page says so. The pods of the second version may be left then, with their GPUs: the next change takes them away, also one
that you roll back.

Where [every model needs an approval](#approve-every-model), another model or revision needs one of its own before the change can start.

It works for models of the catalog with version 1.5.0 or later of the app `vllm` in them. An older one is refused, with the reason: upgrade the app once in the usual way. It
does not work for a model that a stack made, one that was added from outside, or a stopped one.

### Compare the answers first

Under **First Share of Requests**, choose **None, test only** and a question set. Both versions answer the questions, and you see the answers side by side. The new version gets
requests only after someone has rated each answer and confirmed them.

Question sets and answers are people's text, so they are kept apart:

| What | Who sees it | When it is deleted |
|---|---|---|
| A question set: 50 questions at most | Who made it, and who manages the model services of the workspace | When it was not used for as long as it says, 90 days unless you set 1 to 365 |
| The answers | Who may change the version of that model | When the change is over, and after 7 days at the latest |

Both are Secrets of the platform's own project. They are in no log, event, metric or audit record. The questions go to both versions directly, past the gateway, so
they are in its log of requests neither, and count for no limit.

## Retire a model

People build programs on a model. Before you take it away, announce it: open the model in **Model Services** > **Services** of its workspace and click
**Retire Model**. Whoever may install apps in the model's project can do that.

1. Choose the **Retirement Date**. While keys call the model, it is 60 days from now or later, and can only be postponed afterwards. If no key called it in the
   last seven days, any day from tomorrow will do.
2. Choose the **Replacement Model**, if there is one: a model or a model group that the workspace may call.
3. Choose what happens to **Calls After Retirement**. The replacement answers them for 30 days by default, or they are refused at once.

The page lists the keys that call the model, and how often. Of keys that you may not see, it gives the number.

| When | What happens |
|---|---|
| From the announcement | The model answers as before. Each answer has the date in the header `sunset` and the replacement in `x-petasus-successor-model`. The people in charge of the keys, and the administrators of their workspaces, can have [an alert](#alerts-to-the-people-they-concern): at once, 30 and 7 days before, and at the end. The people in charge of the keys also get a mail each time, where a [mail server](#alerts-to-the-people-they-concern) is set. |
| In the last 30 days | New keys cannot have the model, except those of a person whose key has it already. |
| On the date, never before | The gateway sends the model no more calls. The replacement answers, with the headers `x-petasus-model` and `x-petasus-replaced: ended`, but only for keys that may call it. |
| After the days you chose, or without a replacement | The calls get the status `410` with the type `model_ended` and the name of the replacement |

- **Delete the app afterwards.** It runs on and holds its GPUs until you do. Its name stays taken, so that old programs are told what to call.
- **Cancel Retirement** calls it off, also after the date. The people are told that too.
- **A model of embeddings is never replaced by itself.** What another model makes does not fit the vectors in a store: they have to be made again.
- **The [adapters](#lora-adapters) of the model retire with it**, on the same date. The keys that call them count for the notice, and their people are told
  by the name of the adapter. The replacement never answers calls of an adapter, as it was not tuned for that task: they get the status `410` with the
  name of the replacement. An adapter cannot be a replacement.
- To delete the app before the date takes the model away at once. The console says so first.
- **Where every model needs an approval, the replacement needs one too.** If it loses its approval, the calls of the retired model are refused.
- **A change of the model's version that is still under way on the date goes back by itself.** Neither version gets calls then.

In Kubernetes it is a `ModelRetirement` of the app's name, which only the console writes. That of a model group has `spec.route: true`.

## Stop a model for a while

To give the GPUs to something else and keep the model's files:

```sh
kubectl scale deployment <app> -n <project> --replicas=0
```

The model takes no new call, and the pod goes when the answers it has begun are out, after ten minutes at most. Its phase is `Stopped`. It stays registered,
and calls to it fail. Autoscaling and its schedule leave a stopped model alone. Start it with `--replicas=1`. An upgrade of the app, or a change of its values, starts it too,
unless its replicas are automatic.

Before you drain a node, look which models run on it. They stop the same way, and start on another node only if it has free GPUs of the kind, and if the
volume can move there:

```sh
kubectl get pods -A -o wide --field-selector spec.nodeName=<node> -l app.kubernetes.io/name=vllm
```

### Stop its calls in an emergency

If a model answers what it must not, stop its calls at once: open it in **Model Services** > **Services** of its workspace and click **More** >
**Emergency Stop**. Whoever may stop the model's workload can do that, and can open it again.

- The gateway refuses each call of the model, and of its [adapters](#lora-adapters), within about 15 seconds: with the status `503` and the code
  `service_halted`. Answers that have begun go on to their end.
- The model keeps its GPUs and its settings. To give the GPUs back, stop the model itself.
- A model group goes on with its other models. If all of them are stopped, it refuses its calls in the same way. A group can be stopped by itself too:
  its models then go on under their own names.
- The page says who stopped the calls, and when. **Reopen** has the gateway take them within a minute. The audit log has both.
- The log of requests shows each refused call as **Emergency stop**. It is no failure of the model: it is in no number of failures and asks for no
  action.
- The stop holds when the gateway or the console restarts. It goes when the app is deleted.

In Kubernetes it is `spec.halted` of the `ModelServiceObjective` of the app's name, or of the `ModelRoute`, which only the console writes.

## When a GPU breaks

**Nodes** > **GPU Nodes** of the cluster finds broken GPUs, whatever runs on them, and tells the channels of the platform. It needs the GPU
operator's metrics and monitoring (`features.lma`). Without monitoring it finds only a GPU that its driver no longer publishes and a node that is
not ready, and shows them on the page alone.

| What counts as a fault | At first |
|---|---|
| **Lost GPU** | No answer for 30 seconds |
| **XID Error** | One of the numbers that mean a broken GPU, such as 79 or 95 |
| **Uncorrectable ECC Error** | One since the driver started |
| **Row Remapping Failure** | Any |
| **GPU Node Not Ready** | 5 minutes |
| **High GPU Temperature** | Above 85°C for 5 minutes |

The tab **Settings** changes these, and turns each on or off. It keeps them in the cluster's `GPUHealthPolicy`, which only the console may write. How
severe an alert is belongs to the rule group `gpu-nodes`, which works as the other built-in groups do. Two more of its rules tell of GPUs that are held
and not used, and of few free GPUs.

A fault raises an alert, and nothing else happens by itself. The node's page then leads through the rest:

1. **Isolate** the GPU or its whole node. New work goes to other GPUs, and what runs goes on. A cluster that serves no `DeviceTaintRule` of
   `resource.k8s.io` can isolate only the whole node, and that keeps new pods without a GPU away too.
2. **Pod Eviction** ends the pods that still hold the GPU. The dialog lists each of them, and says which are created again. It needs an approval.
3. **Node Restart** needs an approval of its own. It is off until you turn it on in the settings.
4. **Return to Use** after the repair.

An approval is for the pods that were listed and for this fault, once. When another pod or another fault comes before it begins, it is void. The page
keeps who approved what.

**Automatic Isolation** can be turned on for each kind of fault. It isolates and never ends a pod. It is off at first.

None of this was tested on a real GPU: the faults were played by stand-in metrics and a stand-in driver. The automatic isolation and the restart are
marked so in the console. Where NVSentinel runs with its own draining or restarting, it acts without an approval: the settings name it, and nodes cannot
be restarted from the page.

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
3. Delete the stack LLM Gateway. The databases run on, and the volumes and the Secrets stay: see [Delete it](../stacks/llm-gateway.md#delete-it).
4. If it is there, delete Distributed Inference Base, as [its guide](../stacks/distributed-inference-base.md#delete-it) says.
5. Leave the app `cloudnative-pg` where it is, as long as any database of any stack is there.

The workspace `platform-services` stays: it cannot be deleted.

## What is not possible yet

- **No model without a pod while nobody calls it.** The least is one replica. To give the GPUs back, [stop the model](#stop-a-model-for-a-while).
- **No stop and start of a model of the app `dynamo-model`** in the console, and the number of its workers changes by itself only with
  [`autoscaling.enabled`](../stacks/distributed-inference-base.md#more-workers-while-requests-wait). Without it, whoever may change the app changes it with **Edit Workers** on the model's page. The page shows the requests that wait at each role, and not how loaded a role
  is or which one is the bottleneck: that needs a benchmark, and such a model has none.
- **No import of models on a volume that run only with code of their own**, and no adapters for a model that runs such code.
- **Adapters cannot be added while a model runs.** Each change starts it again.
- **A benchmark does not change the app.** Set the configuration that was best in the app's settings. Distributed inference and the KV cache outside the GPU
  cannot be compared.
- **No upload or download of batch files in the console,** and no order between batch jobs and other calls.
- **Each app downloads its model.** There is no store of models for the whole cluster.
- **No guardrails set by a workspace**, and no export of what they found as a file.
- **No backup by itself.** You make the policies, once for each cluster.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| **LLM Gateway** is not in the App Store | `cloudnative-pg` is not installed, or was installed a moment ago | Install it, and wait ten minutes. |
| `kubectl get modelservice -A` does not show a model | `gateway.register` is not `true` | Change the value of the app. |
| It shows no model at all | The service is not started, or the controller does not run | See **Model Services** > **Status**, and `kubectl logs -n petasus-system deploy/model-registrar` |
| All models are `GatewayUnreachable` or `GatewayUnauthorized` | It is about the gateway, not the models | See **Model Services** > **Status**, and [Behind the page](#behind-the-page). |
| A model is `NotApproved`, and you had approved its project | The project was deleted and made again | Approve the recreated project. See [The approval list](#the-approval-list). |
| Somebody does not see **Model Services** in the workspace | Their role has no permission for it, or was saved before an upgrade | See [Keys and limits](#keys-and-limits). |
| The pod of a model stays `Pending` | No free GPU of that kind, no volume, or a quota that refuses the GPU | `kubectl describe pod -n <project> -l app.kubernetes.io/instance=<app>`. Where the quota limits GPUs by model, set `gpu.deviceClass` to that model's class. |
| A model stays in preparation with the reason `GPUNotPrepared` | The node has the GPU, but its GPU driver does not get it ready for the pod | The message names the node and what the driver said. Look at the pods of the GPU driver on that node. The node tries again by itself. |
| A model does not get more replicas while requests wait | The quota, the GPUs or the maximum, or its requests are not measured | The tab **Capacity** says which. For the last one see [How many replicas a model has](#how-many-replicas-a-model-has). |
| There is no pod at all | The project's quota refuses it, such as for its memory | `kubectl describe replicaset -n <project> -l app.kubernetes.io/instance=<app>` |
| A program gets `401` | The key is wrong or deleted | Give it a new one. |
| A key is **Blocked** | Its person is disabled, has left the workspace or may not use models, or its service account is gone | The page of the key says which, and when it is deleted. Select another person or service account, or give the person their role back. |
| Somebody left the group at the identity provider, and still has access | Their provider says the groups only at a login, or its LDAP server is down | See [Members through groups](#members-through-groups-of-an-identity-provider). Disable the user if it cannot wait. |
| A key is not made: all keys of the person are being revoked | Somebody revoked them a moment ago | Try again after three minutes. |
| A program gets `403` with `Virtual key is not allowed to call this route` | It uses the key of `litellm-api-key` for another path | See [What a client can call](#what-a-client-can-call). |
| A program gets an error that names the model | The name is not `<project>/<app>`, or the key may not use the model | Ask `/v1/models` with the same key: it lists what the key may use. |
| A program gets `422` with `budget_exceeded` | The limit of the key, the member or the workspace is used up. `error.limit` says which. | Wait for the 1st, or raise it. See [Limits in tokens](#limits-in-tokens). |
| A program gets `503` with the code `service_halted` | Somebody stopped the calls of the model or the group | The page of the model says who. See [Stop its calls in an emergency](#stop-its-calls-in-an-emergency). |
| A program gets `503` with the code `service_resting` | The model had given its GPUs back, as its workspace lets it | It starts now. Try again after `retry-after`. See [Let a model rest](#let-a-model-rest). |
| A program gets `410` with `model_ended` | The model was retired | Call the model that the message names. See [Retire a model](#retire-a-model). |
| A program gets `500` with `The gateway cannot keep the cache of the workspaces apart` | The call has no salt: its path does not take one, or the Secret `litellm` has no `cache-salt-key` | See [What each workspace is kept from](#what-each-workspace-is-kept-from). After an upgrade of the stack the key is there. |
| Another model answers than the one that was called | The limit of the key is used up, the model was retired, or the request was too long for the model of a group that was to answer by difficulty | The header `x-petasus-replaced` says which: `limit`, `ended` or `length`. |
| A program gets `400` with `The request is too long for the model` | The question and the longest answer that the program asks for are more than the model takes | Shorten the question, ask for a shorter answer (`max_tokens`), or put a model with a longer context into a [model group](#model-groups). |
| A coding tool talks about a change, and does not make it | vLLM has no parser for the model's calls of tools, or the wrong one | See [Coding tools](#coding-tools). |
| A program gets `400` with `content_blocked`, or `403` or `503` with a code that begins with `guardrail_` | A guardrail policy blocks it, or it cannot be checked | See [When a call fails](../stacks/llm-gateway.md#when-a-call-fails). For a block, **Guardrails** > **Detections** has the policy and the rule. If it was wrong, add an exception. |
| A program gets `429` or `503` | A limit by the minute is reached, or the model is busy | Let it wait as long as `retry-after` says. See [When a call fails](../stacks/llm-gateway.md#when-a-call-fails). |
| An app of a model is starting for long | The model downloads or loads. For that, the platform gives it up to 4 hours. | `kubectl logs -n <project> <pod> --all-containers`. An app whose pod waits for a GPU, or fails again and again, is shown as not ready after 15 minutes. |
| A limit never stops a program | Its model has no price, as one added by hand can have | Set the prices in LiteLLM. |
| A batch job waits with **The project does not accept the pod of the job** | A quota or a policy of the project refuses it | The page shows what Kubernetes said. The job tries again every minute. |
| A batch job waits with **The image of the job could not be pulled** | The nodes cannot pull `model-runner` | See [What you need for it](#what-you-need-for-it). |
| A batch job stopped with **The volume is full** | The answers need room beside the file | Make room or expand the volume, then **Resume**: no answer is lost or asked twice. |
| A benchmark waits, and its copy does not start | No GPU is free, or the quota of the project is used up | The page says which. It gives up after 15 minutes, and deletes the copy. |
| A change of a registered model on LiteLLM's page is gone | The controller puts back what the app says | Change the app. |
| `only the registration controller writes a ModelService` | Somebody tried to change one | Change the model's app. |
| `the console writes the ModelGateway`, or `the ResourcePriceList` | Somebody used `kubectl apply` or `kubectl edit` | Change it in the console. For an emergency, see [Behind the page](#behind-the-page). |
| **Usage and Cost** shows only the calls and no costs | The cluster has no monitoring (`features.lma`), or its platform is older than the page | Turn the monitoring on, or upgrade the platform of that cluster. |
| A program gets `401` or `403` from the usage API | The usage key has ended or is revoked, or it asks for another path | Make a new key in **Usage and Cost** > **API**. |
| Somebody gets no alerts of their own | A channel or an alert is off, they are in no workspace, or alerts are not installed (`features.lma`) | **User Settings** > **Notification Channels** says which. Have them send a test message there. Then see `kubectl logs -n petasus-system deploy/model-registrar`. |
| An app is not installed or changed: `the app runs code that a model brings` | It turns on `--trust-remote-code`, and nobody approved that model at that commit. Older apps can have it in `extraArgs`. | Take it out of the values, or have the code approved. See [Models with their own code](#models-with-their-own-code). |
| `is built in and cannot be deleted` | `platform-services` holds what the cluster shares | Delete the single stacks in it. |

For the gateway itself, see [its troubleshooting](../stacks/llm-gateway.md#troubleshooting).
