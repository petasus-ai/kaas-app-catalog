# Agent Builder

The stack template `agent-builder` lets people build agents and other applications of language models in the browser, by drawing them:

- **Langflow** is the page where they do it. A flow is a drawing of steps, such as a prompt, a model, a search in documents, or a tool.
  People try it in a chat beside the drawing, and programs run it over an API.
- **LiteLLM** is the one door to the language models. You add a model there, and it is in every flow's list of models.
- **Qdrant** is a vector database, in which a flow finds the texts that fit a question.
- Two **PostgreSQL** databases and a **Valkey** serve Langflow and LiteLLM.

It runs no model itself, and needs no GPU. A cluster takes one, in the project `agent-builder`.

This page is for the user who installs the stack, and for those who build flows.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `agent-builder`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the operator that runs the stack's PostgreSQL, the
Helm app `cloudnative-pg`: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Agent Builder**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `agent-builder` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `agent-builder.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `vectorStorage` | Vector volume capacity | `20Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `fileStorage` | File volume capacity | `10Gi` by default. As above. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for each of the two databases. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its seven tasks, `gatewaydb`, `flowdb`, `valkey`, `vectors`, `litellm`, `langflow` and `route`, are **Healthy**. The first
install takes some minutes: Langflow's image is large, about 1 GB.

The outputs:

| Output | What it is |
|---|---|
| `url` | Langflow's address |
| `adminSecret` | The Secret with the username and password of Langflow's administrator |
| `gatewayURL` | The address of LiteLLM's page, `http://localhost:4000/litellm/ui/`, while the command [below](#add-a-model) runs. The user is `admin` |
| `gatewaySecret` | The Secret with the password for it, under `master-key` |
| `flowsClusterURL` | Langflow's address inside the cluster, for programs that run a flow |
| `qdrantURL` | Qdrant's address inside the cluster |
| `qdrantSecret` | The Secret with Qdrant's key |

## Add a model

There is no model at first.

LiteLLM's page is not on the hostname, as one key opens all of it. You reach it from a computer with `kubectl`:

1. Open LiteLLM on your computer. The command runs until you stop it:

   ```sh
   kubectl -n agent-builder port-forward svc/litellm 4000
   ```

2. In another terminal, get the password, and sign in at `http://localhost:4000/litellm/ui/` as `admin`:

   ```sh
   kubectl -n agent-builder get secret litellm -o jsonpath='{.data.master-key}' | base64 -d
   ```

3. Open **Model Management**, and click **Add Model**. Choose the provider, and enter the model's name and the provider's key. For a model
   server in the cluster, such as vLLM, choose the provider for OpenAI-compatible servers, and enter its address in the cluster as
   the API base, for example `http://vllm.my-project.svc:8000/v1`. A NetworkPolicy of its project may have to let the project
   `agent-builder` in.
4. For flows that search in documents, add a model for embeddings too.

LiteLLM keeps the providers' keys. Those who build flows do not see them.

The stack has a key for the models, in the Secret `litellm-api-key`. **It may call only the paths under `/v1` that use the models**:
chat, completions, responses, messages, embeddings, rerank, moderations, audio, images and the list of models. Another path answers
`403` with `Virtual key is not allowed to call this route`:
for files, batches or realtime audio, make a key on LiteLLM's page under **Virtual Keys**. LiteLLM's pass-throughs, such as `/vllm/` and
`/anthropic/`, answer `404` for every key. This is so from version 1.0.10 of the template on. For more, see
[What is public](llm-gateway.md#what-is-public).

## A first flow

1. Get the password, and sign in at `url` as `admin`:

   ```sh
   kubectl -n agent-builder get secret langflow-admin -o jsonpath='{.data.password}' | base64 -d
   ```

2. Click **New Flow**, and choose the template **Basic Prompting**.
3. In the component **Language Model**, choose your model. It is under **OpenAI Compatible**. If it is not there yet, load the page again.
4. Click **Playground**, and write something.

## Search in documents

In a flow, the component **Qdrant** stores texts and finds them again. Set it up once like this:

| Field | Value |
|---|---|
| **Collection Name** | A name of yours. Qdrant makes the collection at the first text |
| **Host** | Empty. It says `localhost` at first; with a URL below, it must not |
| **URL** | `http://qdrant.agent-builder.svc:6333`, the output `qdrantURL` |
| **API Key** | Click the globe, and choose `QDRANT_API_KEY` |
| **Embedding** | A connection from the component **Embedding Model**, with your model for embeddings |

One flow usually fills the collection: a file, **Split Text**, then **Qdrant**. Another asks it: the chat's input goes to **Search Query**, and
what comes out into the prompt. Both have to use the same model for embeddings.

## Run a flow from a program

1. In Langflow, open **Settings > Langflow API Keys**, and make a key.
2. In the flow, **Share > API access** shows the call. From a pod in the cluster it is:

   ```sh
   curl -X POST "http://langflow.agent-builder.svc/api/v1/run/<flow id>?stream=false" \
     -H "x-api-key: $LANGFLOW_KEY" -H "Content-Type: application/json" \
     -d '{"input_value": "Hello", "input_type": "chat", "output_type": "chat"}'
   ```

From outside the cluster, use `url` in the place of the address.

## Add people

Sign-up is off, though the sign-in page shows a link for it. This version of Langflow has no page to make users either: the
administrator makes them over the API. In one terminal, open Langflow on your computer:

```sh
kubectl -n agent-builder port-forward svc/langflow 7860:80
```

In another, make the user, then let them in:

```sh
PASSWORD=$(kubectl -n agent-builder get secret langflow-admin -o jsonpath='{.data.password}' | base64 -d)
TOKEN=$(curl -s http://localhost:7860/api/v1/login --data-urlencode username=admin --data-urlencode "password=$PASSWORD" \
  | sed 's/.*"access_token":"\([^"]*\)".*/\1/')

ID=$(curl -s http://localhost:7860/api/v1/users/ -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"username": "ann", "password": "<a first password>"}' | sed 's/.*"id":"\([^"]*\)".*/\1/')
curl -X PATCH "http://localhost:7860/api/v1/users/$ID" -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"is_active": true}'
```

Each sees the flows of their own.

**Give an account only to people you trust with the stack.** A flow can hold Python that runs in Langflow's pod, and so can
reach what Langflow reaches: the files, the database with everyone's flows, and the models.

## Upgrade from 1.0.2 or older

The flows, the users, the models and the documents stay, and so does Langflow's address. LiteLLM is no longer on the
hostname: neither its page nor its API, under `/litellm`. The old address of its page shows Langflow. A program outside the
cluster that calls the models there stops working. For such programs, use the template [LLM Gateway](llm-gateway.md).

## What stays when you delete the stack

The flows, the users, the models in LiteLLM, the documents in Qdrant, and the passwords stay. Installing the stack again picks
them up.

To free the space, delete the PVCs and the Secrets in the project `agent-builder`, and
[the databases](postgresql.md#after-you-delete-the-stack), which run on until then.

The Secrets `langflow` and `litellm` have the keys that the databases' contents are encrypted with. A copy of a database is of
little use without them: keep both for a backup.

## Limits

- **One replica of each part but the databases, and no backup.**
- **Langflow blocks addresses inside the cluster** in its components, except LiteLLM and Qdrant, so that a flow does not reach where its
  author may not. The stack has no parameter for more. The app `langflow-ide` has the value `allowedHosts`.
- **Nothing records what a flow asked a model.** For that, use the template [LLM Gateway](llm-gateway.md), which has Langfuse, and
  add its LiteLLM here as a model server.
- **A password that you change on a page** is not written back to the Secret.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | The operator or the shared gateway is missing | Install `cloudnative-pg` |
| LiteLLM's page does not open | `kubectl port-forward` does not run on this computer, or the address has no `/litellm/ui/` | [Add a model](#add-a-model) says how |
| A flow has no model to choose | None is in LiteLLM | [Add a model](#add-a-model), and load the page again |
| The model gives an error | LiteLLM does not reach it, or its key is wrong | Try it in LiteLLM under **Playground** |
| Qdrant says that both a host and a URL are set | **Host** still says `localhost` | Empty it |
| The search finds nothing | The collection was filled with another model for embeddings, or not at all | Fill it again under another name |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
