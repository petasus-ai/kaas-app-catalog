# LLM Gateway

The stack template `llm-gateway` puts one door in front of all the language models you use, and
keeps a record of what goes through it:

- **LiteLLM** is the gateway: one OpenAI-compatible API for models of many providers and for model
  servers in the cluster, with a key, a budget and limits for each program.
- **Langfuse** records each request that LiteLLM gets: the question, the answer, the time, the tokens
  and the cost. It also has prompts, evaluations and a playground.
- Two **PostgreSQL** databases, a **ClickHouse** for the traces, a **Valkey** and an S3 storage
  (**SeaweedFS**) serve the two.

It runs no model itself, and needs no GPU. A cluster takes one, in the project `llm-gateway`.
Programs in any project may use it.

This page is for the user who installs the stack.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 1.1 CPUs and 5.1 GiB requested; the memory limits add up to 18.5 GiB. |
| Storage | 80 GiB by default, from the default storage class: 20 for the traces, 10 for the S3 storage, 8 for each of the three servers of the two databases, and 2 for Valkey. |
| Internet | None for the stack itself. LiteLLM must reach the providers whose models you add. |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `llm-gateway`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **LLM Gateway**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `llm-gateway` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `llm-gateway.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `signUp` | Sign-up in Langfuse | Off by default. See [Add people](#add-people). |
   | `traceStorage` | Trace volume capacity | `20Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for each of the two databases. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its eight tasks are **Healthy**: `gatewaydb`, `tracedb`, `valkey`, `storage`
and `clickhouse` start together, then come `langfuse`, `litellm` and `route`. The first install takes
some minutes: `langfuse` and `litellm` prepare their databases.

## Sign in

Both pages are on one hostname:

| Output | What it is |
|---|---|
| `url` | Langfuse, `https://llm-gateway.<domain>/` |
| `adminEmail` | The email to sign in to Langfuse with, `admin@example.com` |
| `adminSecret` | `llm-gateway/langfuse`, the Secret with its password, under `admin-password` |
| `gatewayURL` | LiteLLM's page, `https://llm-gateway.<domain>/litellm/ui/`. The user is `admin`. |
| `gatewaySecret` | `llm-gateway/litellm`, the Secret with its password, under `master-key` |

```sh
kubectl get secret langfuse -n llm-gateway -o jsonpath='{.data.admin-password}' | base64 -d; echo
kubectl get secret litellm -n llm-gateway -o jsonpath='{.data.master-key}' | base64 -d; echo
```

The master key can do everything in LiteLLM. Do not give it to programs. The Secret `langfuse` holds
the first password only: one changed on the page is not written back to it.

## Send a first request and see its trace

This needs no provider: the model `echo` always gives the answer you set.

1. In one terminal, open LiteLLM on your computer:

   ```sh
   kubectl port-forward -n llm-gateway svc/litellm 4000
   ```

2. In another, add the model, with the master key, and ask it, with the key for programs:

   ```sh
   MASTER=$(kubectl get secret litellm -n llm-gateway -o jsonpath='{.data.master-key}' | base64 -d)
   KEY=$(kubectl get secret litellm-api-key -n llm-gateway -o jsonpath='{.data.api-key}' | base64 -d)

   curl http://localhost:4000/model/new \
     -H "Authorization: Bearer $MASTER" -H "Content-Type: application/json" \
     -d '{"model_name": "echo", "litellm_params": {"model": "openai/echo", "api_key": "none",
          "mock_response": "Hello from the gateway."}}'

   curl http://localhost:4000/v1/chat/completions \
     -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
     -d '{"model": "echo", "messages": [{"role": "user", "content": "Are you there?"}]}'
   ```

3. In Langfuse, open the project **Default**, then **Tracing**. After some seconds the request is there as
   `litellm_request`, with its question and answer.

Delete the model `echo` in LiteLLM under **Model Management** when you no longer need it.

## Add your models

In LiteLLM, open **Model Management** and click **Add Model**. Choose the provider, and enter the
model's name and the provider's key. LiteLLM keeps the key encrypted in its database.

For a model server in the cluster that speaks OpenAI's API, such as vLLM, enter its address in the
cluster as the API base, for example `http://vllm.llm-chat.svc:8000/v1`. A NetworkPolicy of its
project may have to let the project `llm-gateway` in. The vLLM of the template `llm-chat` does
not. One you install as the app `vllm` lets it in with `gateway.register: true` in its values.

LiteLLM knows the prices of many models, and the cost in the traces comes from them. For a model it
does not know, set the prices with the model, or the cost is 0.

## Use the API

| Output | What it is |
|---|---|
| `apiURL` | `http://litellm.llm-gateway.svc:4000/v1`, the address inside the cluster |
| `publicApiURL` | `https://llm-gateway.<domain>/litellm/v1`, the address from outside |
| `apiKeySecret` | `llm-gateway/litellm-api-key`, the Secret with a key, under `api-key`. The key can use the models and nothing else. |

Any program that lets you set OpenAI's address and key works with them. Give each program a key of
its own under **Virtual Keys**, with its models, its budget and its limits: the traces and the
spending can then be told apart.

## Trace more than the requests

A program can send traces of its own steps to Langfuse too, with Langfuse's SDK or with OpenTelemetry:

| Output | What it is |
|---|---|
| `tracingURL` | `http://langfuse.llm-gateway.svc:3000`, the address inside the cluster (`LANGFUSE_BASE_URL`) |
| `tracingKeySecret` | `llm-gateway/langfuse-api-key`, the Secret with `public-key` and `secret-key` (`LANGFUSE_PUBLIC_KEY`, `LANGFUSE_SECRET_KEY`) |

Use a new SDK: this Langfuse takes traces over OpenTelemetry alone, which SDKs before version 3 of
Python and version 4 of JavaScript do not send.

## Use the playground

Langfuse's playground and evaluators can call the models through LiteLLM. In Langfuse, open
**Settings > LLM Connections**, click **Project Connection**, and enter:

- **LLM adapter**: `openai`. **Provider name**: `litellm`.
- **API Key**: the key of the Secret `litellm-api-key`, or one you made in LiteLLM.
- Under **Show advanced settings**, **API Base URL**: choose **Custom URL**, and enter the output
  `apiURL`.
- **Custom models**: the names of your models in LiteLLM. Turn off **Enable default models**.

## Add people

Nobody can sign up in Langfuse at first. To add people:

1. Change the stack's parameter `signUp` to on, and let them make their accounts at `url`.
2. In Langfuse, add their addresses to the project under **Settings > Members**. An account sees the
   traces only after that.
3. Change `signUp` to off again.

In LiteLLM, the administrator adds users on its page.

## Delete it

Deleting the stack leaves the traces, the settings and the keys in the project `llm-gateway`, and
installing it again picks them up. To free the space, delete the PVCs and the Secrets there, and
[the two PostgreSQL databases](postgresql.md#after-you-delete-the-stack), which run on until then: all of
them together, as the passwords in the Secrets are the ones the databases were made with.

Never delete the Secrets `litellm` and `langfuse` alone. They hold what the keys in the databases are
encrypted with.

## Limits

- **The traces hold what people write.** Questions and answers are kept in full, and everybody in the
  Langfuse project can read them. To record requests without their content, copy the template and set
  `turn_off_message_logging: true` in `litellm_settings` of the task `litellm`.
- **Traces stay until you delete them.** Nothing deletes old ones. Watch the volumes of ClickHouse
  and SeaweedFS.
- **One replica of each part but PostgreSQL.** While LiteLLM restarts, requests fail. While Langfuse does, LiteLLM goes
  on, and traces of that time may be lost.
- **No files in the browser.** Images and other files in traces are kept, but the browser cannot open
  them, and exports as files are off: the S3 storage has no route.
- **Refused requests are traces too.** A request with a wrong key shows up as an error, without a model.
- Langfuse's page asks `img.shields.io` for a number of stars and LiteLLM's links to its documents
  lead outside. Without the Internet, both pages work all the same.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The task `langfuse` takes long, and its pod shows `Init:Error` or `Init:CrashLoopBackOff` at first | A database was not ready yet | Wait: it tries again. If it goes on, read `kubectl logs -n llm-gateway deploy/langfuse -c migrations`. |
| A request works, but there is no trace | Langfuse does not answer, or the time range does not hold it | See the pods of `langfuse` and `langfuse-worker`, and LiteLLM's log for export errors. |
| LiteLLM answers `Invalid model name` | The model is not added, or the key may not use it | See **Model Management**, and the key's models. |
| Signing in to Langfuse leads to another address | Langfuse takes its address from `scheme` and `host`, and the browser uses another | Open the address in `url` exactly. |
| LiteLLM's page does not open after a click on its address | The browser lost its way in the page's redirects | Load the address again. |
| The playground says that the address is blocked | The connection has another address than `apiURL` | Enter `apiURL` exactly. Langfuse refuses other private addresses. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
