# LLM Gateway

The stack template `llm-gateway` puts one door in front of all the language models you use, and
keeps a record of what goes through it:

- **LiteLLM** is the gateway: one OpenAI-compatible API for models of many providers and for model
  servers in the cluster, with a key, a budget and limits for each program.
- **Langfuse** records each request that LiteLLM gets: the time, the model, the tokens and the cost, and
  the question and the answer if you want them. It also has prompts, evaluations and a playground.
- Two **PostgreSQL** databases, a **ClickHouse** for the traces, a **Valkey** for the counts of the limits and the
  budgets, and an S3 storage (**SeaweedFS**, or [one of your own](#use-an-s3-storage-of-your-own)) serve the two.

It runs no model itself, and needs no GPU. A cluster takes one, in the project `llm-gateway`.
Programs in any project may use it.

This page is for the user who installs the stack.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 1.3 CPUs and 6.5 GiB requested; the memory limits add up to 23.8 GiB. Each more pod of LiteLLM asks for 0.1 CPUs and 1 GiB, and may use 3 GiB and one CPU. |
| Storage | 84 GiB by default, from the default storage class: 20 for the traces, 10 for the S3 storage (none with [one of your own](#use-an-s3-storage-of-your-own)), 8 for each of the three servers of the two databases, and 2 for each of the three servers of Valkey. |
| Internet | None for the stack itself. LiteLLM must reach the providers whose models you add. |
| The shared gateway | Only for the addresses outside the cluster. Without it, both apps are for the cluster alone. |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, and something of the stack
shall be public, the cluster administrator first assigns a hostname to the project `llm-gateway`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **LLM Gateway**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `llm-gateway` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `llm-gateway.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname, or nothing, and then nothing is public. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `publishApi` | Public model API | On by default. See [What is public](#what-is-public). |
   | `publishLangfuse` | Public Langfuse | On by default. See [What is public](#what-is-public). |
   | `tracing` | Request tracing | On by default. See [Turn tracing off](#turn-tracing-off). |
   | `traceDays` | Trace retention (days) | `0` by default: nothing is deleted. See [Delete old traces](#delete-old-traces). |
   | `hideMessages` | Leave out questions and answers | On by default. See [Record questions and answers](#record-questions-and-answers). |
   | `limitEgress` | Models of the cluster only | Off by default. See [Allow the cluster's models only](#allow-the-clusters-models-only). |
   | `budgetTimezone` | Time zone for budgets | `UTC` by default. See [Set budgets](#set-budgets). |
   | `gatewayMin` | Minimum gateway replicas | `2` by default. See [More calls, more pods](#more-calls-more-pods). |
   | `gatewayMax` | Maximum gateway replicas | `4` by default, and `9` at most. See [More calls, more pods](#more-calls-more-pods). |
   | `signUp` | Sign-up in Langfuse | Off by default. See [Add people](#add-people). |
   | `traceStorage` | Trace volume capacity | `20Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for each of the two databases. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |
   | `gatewayDbStorage` | Gateway database volume capacity | `8Gi` by default, for each server of LiteLLM's database. You can make it larger later, if the storage class allows it, but never smaller. See [Give LiteLLM's database more space](#give-litellms-database-more-space). |
   | `traceDbStorage` | Langfuse database volume capacity | `8Gi` by default, for each server of Langfuse's database, which holds its accounts and settings, not the traces. It grows in the same way. |
   | `valkeyReplicas` | Valkey replicas | `3` by default, or `1`. You can change it later. See [One Valkey or three](#one-valkey-or-three). |
   | `builtInStorage` | Built-in S3 storage | On by default. Off, the stack uses the bucket that the next five name. See [Use an S3 storage of your own](#use-an-s3-storage-of-your-own). |
   | `s3Endpoint`, `s3Region`, `s3Bucket`, `s3Secret`, `s3CaConfigMap` | External S3 endpoint, region, bucket, key Secret, CA certificate | They count only with `builtInStorage` off. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its seven tasks are **Healthy**: `gatewaydb`, `tracedb`, `valkey`, `storage`
and `clickhouse` start together, then come `langfuse` and `litellm`. The first install takes some
minutes: `langfuse` and `litellm` prepare their databases.

A cluster that gets the shared gateway only after the template is in its App Store does not lock the
hostname, and does not fill it in: enter `llm-gateway.<domain>` yourself.

## What is public

| What | From outside the cluster |
|---|---|
| The API's calls to models | Under `/litellm/v1` of the hostname, with a key, if `publishApi` is on: chat, completions, responses, messages, embeddings, rerank, moderations, audio, images and the list of models. |
| Langfuse, its page and its API | On the hostname, with an account or a key, if `publishLangfuse` is on. |
| LiteLLM's page, and its API for keys, models and users | Never. One master key opens all of it, so you reach it with `kubectl port-forward`. |

Programs in the cluster reach the APIs of both either way. You can change both parameters later.
LiteLLM has more calls than these, such as for files, batches and realtime audio. For those, use the
address inside the cluster with a key that you make under **Virtual Keys**, or copy the template and set
`route.paths` of the task `litellm`. The key in the Secret `litellm-api-key` may call the public paths and
nothing else, inside the cluster too.

This LiteLLM has no pass-throughs, such as `/vllm/`, `/gigachat/` and `/bedrock/`, for any key: they
send any path to a model's server, past the key's limits of calls and tokens. They answer `404`.

## Sign in

| Output | What it is |
|---|---|
| `url` | Langfuse, `https://llm-gateway.<domain>/`. If it is not public, `http://localhost:3000/`, while the first command below runs. |
| `adminEmail` | The email to sign in to Langfuse with, `admin@example.com` |
| `adminSecret` | `llm-gateway/langfuse`, the Secret with its password, under `admin-password` |
| `gatewayURL` | LiteLLM's page, `http://localhost:4000/litellm/ui/`, while the second command below runs. The user is `admin`. |
| `gatewaySecret` | `llm-gateway/litellm`, the Secret with its password, under `master-key` |

```sh
kubectl port-forward -n llm-gateway svc/langfuse 3000
kubectl port-forward -n llm-gateway svc/litellm 4000
```

Each runs until you stop it, on the computer with your browser. The passwords:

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
   `litellm_request`, with its model and tokens. `redacted-by-litellm` stands in place of the question and the
   answer.

Delete the model `echo` in LiteLLM under **Model Management** when you no longer need it.

## Add your models

In LiteLLM, open **Model Management** and click **Add Model**. Choose the provider, and enter the
model's name and the provider's key. LiteLLM keeps the key encrypted in its database.

For a model server in the cluster that speaks OpenAI's API, enter its address in the
cluster as the API base, for example `http://vllm.llm-chat.svc:8000/v1`. **For vLLM choose the provider Hosted VLLM, not OpenAI**: only then the gateway
[keeps the caches of the teams apart](../operations/model-service-admin.md#what-each-workspace-is-kept-from). A NetworkPolicy of its
project may have to let the project `llm-gateway` in. The vLLM of the template `llm-chat` does
not. One you install as the app `vllm` lets it in with `gateway.register: true` in its values.

The Secret `litellm-registration-key` holds a key, under `api-key`, that can add, change and delete models and
do nothing else. It is for a program that adds the cluster's models by itself. Do not give it to people
or to programs that only use the models: whoever may add a model can make LiteLLM send its own
secrets to an address of theirs.

The Secret `litellm-management-key` holds a key for a program that keeps teams and their API keys, such as the
platform for its workspaces. It cannot add or call models, or change settings. Guard it as you do the master key:
it belongs to an administrator of LiteLLM, who may make a key with more rights. Both keys are made again within
five minutes where LiteLLM's database has lost them.

LiteLLM knows the prices of many models, and the cost in the traces comes from them. For a model it
does not know, set the prices with the model, or the cost is 0.

## Allow the cluster's models only

With `limitEgress` on, LiteLLM can connect to the project `llm-gateway` and to the model servers of the apps
`vllm` and `dynamo-model` in any project, and nowhere else. Models of outside providers, and other model servers in the
cluster, then answer with an error. It works only on a cluster whose network enforces NetworkPolicies.

Models outside that the console offers go on. They are called through the platform's relay, which lets a workspace use only what an
administrator allows it: see [External API connections](../operations/model-service-admin.md#external-api-connections). So turn `limitEgress` on where
that has to be the only way out.

To allow one more address, copy the template and add it to `networkPolicy.egress.rules` of the task
`litellm`.

## Use the API

| Output | What it is |
|---|---|
| `apiURL` | `http://litellm.llm-gateway.svc:4000/v1`, the address inside the cluster |
| `publicApiURL` | `https://llm-gateway.<domain>/litellm/v1`, the address from outside, or `none` |
| `apiKeySecret` | `llm-gateway/litellm-api-key`, the Secret with a key, under `api-key`. The key can use the models by [the public calls](#what-is-public) and nothing else. |

Any program that lets you set OpenAI's address and key works with them. Give each program a key of
its own under **Virtual Keys**, with its models, its budget and its limits: the traces and the
spending can then be told apart.

Where the platform has the model service, people make the keys for the cluster's models in the console instead: see
[Keys and limits](../operations/model-service-admin.md#keys-and-limits).

## The log of calls

LiteLLM keeps a row for each call: when it was, with which key, of which model, the tokens it used, how long it
took and why it failed. The questions and answers are not in it, but the reason of a failure has the model
server's words, which may repeat a part of the question. Every hour LiteLLM deletes the rows older than 30 days,
those from before an upgrade to version 1.0.12 too. For another number of days, copy the template and set
`requestLog.days` of the task `litellm`; `0` keeps them all. The usage by day and the limits do not come from
this log and stay.

## When a call fails

The status tells a program what to do:

| Status | What it means | What to do |
|---|---|---|
| `429` with `retry-after` | The key or its team has reached a limit of calls or tokens by the minute | Wait as many seconds as `retry-after` says, or raise the limit |
| `503` with `retry-after` | The model takes no calls for now: it is busy, it restarts, or LiteLLM pauses it after failures | Wait as many seconds as `retry-after` says |
| `400` with `have to be inside the request` | An image, a video, audio or a file is given by an address, which the model's server would open from inside the cluster | Send it in the request, as a `data:` URL |
| `503` with the code `service_halted` | The workspace has stopped the calls of the model or the group for now | Wait until the workspace opens it again. Trying more often does not help |
| `503` with the code `service_resting` | The model gave its GPUs back, as its workspace lets it while nobody calls it or at set times. Your call starts it | Wait as many seconds as `retry-after` says, which is how long the last start took, and send the call again |
| `410` with the type `model_ended` | The model was retired. The message names the one to call instead | Call that one |
| `400` with `An image may have` or `The longer side of an image` | An image has more megabytes or pixels than the model's service takes. The message has the limit | Make it smaller before you send it. The gateway does not change images |
| `500` with `cannot keep the cache of the workspaces apart` | The path takes no cache salt, or the Secret `litellm` has no `cache-salt-key` | See [What each workspace is kept from](../operations/model-service-admin.md#what-each-workspace-is-kept-from) |
| `400` with the code `content_blocked` | A guardrail policy of the platform blocks what is asked or answered. `error.kinds` says what was found, never the text | Take it out of the text. Sending the same again does not help |
| `400` or `403` with `guardrail_unsupported` | The guardrails cannot check token IDs, a WebSocket or this API | Send the text itself, or use another API |
| `403` with `guardrail_locked` | The key repeated attempts to get around the rules | Wait as many seconds as `retry-after` says |
| `503` with `guardrail_unavailable` | The gateway has just started and has not read its policies, or a model that checks does not answer | Wait as many seconds as `retry-after` says |
| `503` with `records_unavailable` | The storage of the records is away, and the administrator chose that [no call goes without its record](../operations/record-retention.md#when-the-storage-is-away) | Wait as many seconds as `retry-after` says. The administrator looks at the storage |
| `500` with `guardrail_failed` | The check itself failed | Try again. If it stays, see LiteLLM's log for `petasus_guard` |
| `422` with the type `budget_exceeded` | A budget is spent. `error.limit` names whose: `key`, `member` for the person in the team, or `workspace` for the team | Raise it, or wait until it starts again |

The error of a call has its number as `error.litellm_call_id`, and every answer has it in the header `x-litellm-call-id`. The log of
calls finds the call by it. A stream that breaks off has the number in its last event.

A stream that a [guardrail](../operations/model-service-admin.md#guardrails) blocks in the middle has begun with `200`: its last event has the error.

A call that the model cannot take, such as a chat with an embedding model, gets `404` and concerns nobody else. LiteLLM alone would then
give the model no calls for five seconds, from anybody.

**A limit of tokens by the minute does not hold for `/v1/rerank`:** LiteLLM does not count the tokens of these calls for it. Limit such a key by calls by
the minute. Its budget holds.

LiteLLM alone answers `429` for a busy model too. A small callback of the chart tells the two apart. It changes only the answers of
calls that failed, and never lets a call past a limit. If it fails itself, the answer goes out as LiteLLM wrote it, and LiteLLM's
log says `petasus_errors`.

## Set budgets

A key or a team can have a budget in dollars for each day, week or month. When it is spent, LiteLLM refuses
the calls with the status `422` and the type `budget_exceeded` until the budget starts again. All keys
of a team also share the team's.

- **It counts from the prices of the models.** A model without a price costs 0, and no budget ever stops it. Set
  the input and the output price of each model of your own.
- **It starts again at midnight in the time zone `budgetTimezone`**, a month's on the 1st. LiteLLM looks about every
  ten minutes, so calls may work again some minutes later. A budget that runs already keeps
  its time once more after you change the time zone.
- **A call holds its highest possible cost while it runs.** Without `max_tokens` in the call or a maximum of output
  tokens with the model, that is the cost of about 16,000 output tokens, and many calls at once are refused before the budget
  is spent. Set `max_output_tokens` in the model's info.
- While Valkey is down, calls go on, and can go somewhat over a budget. With [three servers](#one-valkey-or-three), that is
  about a minute: another server takes over in seconds, and LiteLLM asks Valkey again a minute after its errors.

## More calls, more pods

LiteLLM runs in `gatewayMin` pods at least, on different nodes where it can: with two, calls go on while one of
them or its node fails. With more to do, the cluster adds pods, up to `gatewayMax`, and takes them away
again after five minutes with less. The same number for both keeps it fixed. You can change both later.

A pod is added when the pods use more than 0.7 CPUs on average. One can use one CPU at most, which is
enough for about 20 short calls a second, or for 1,000 pieces of streamed text a second.

- **A new pod needs about a minute until it takes calls.** For a rush that comes at once, set `gatewayMin` higher.
- **Where all pods are busy, calls wait, and some fail** to connect until there are more pods. Programs should try again
  after a moment, as OpenAI's SDKs do by themselves.
- **A pod that goes ends its answers first**, for ten minutes at most. An answer that takes longer is cut off.
- **Limits and budgets count for all pods together**, in Valkey. A model you add, change or delete is known to all of them
  after 30 seconds at most.
- **More than 9 pods need more connections of the database.** Copy the template, and raise `max_connections` of the task
  `gatewaydb` and `database.maxConnections` of the task `litellm` together.

See the pods and what the cluster knows about them:

```sh
kubectl get hpa litellm -n llm-gateway
```

## One Valkey or three

Valkey counts the limits and the budgets for all pods of LiteLLM, and holds the traces that Langfuse has not written yet.
The parameter `valkeyReplicas` is the number of its servers: `3` by default, or `1`.

| | `3` | `1` |
|---|---|---|
| A node is drained, or a server is stopped in order | Another takes over within 2 seconds | Valkey is away until the server is back |
| A server dies | Another takes over within 3 seconds | The same |
| The node of the main server is lost | Another takes over in about 6 seconds | Valkey is away until the node is back |
| Volumes | 6 GiB | 2 GiB |

With three, give the cluster three nodes or more: the servers go to different nodes where there are enough. Two proxies in
front of them send the programs to the main server, so the address stays the same.

- **When a node is lost, some new connections to Valkey fail for up to a minute**, about half of them if a proxy was on that
  node: until Kubernetes marks the node as not ready, it sends connections there too.
- **You can change the number later, in both directions.** The data stays. Valkey takes no writes for some seconds meanwhile,
  about 8 in our tests, and limits and budgets are less exact for about a minute.
- **From `3` to `1`, the volumes of the other two servers stay.** To free the space, delete the PVCs `data-valkey-1` and
  `data-valkey-2`. They are used again when you go back to `3`.

## Use an S3 storage of your own

Langfuse keeps files in an S3 storage: each trace as it came in, and the images and other files of traces. What the pages
show of the traces themselves is in ClickHouse. By default that storage is a SeaweedFS of the stack: one server, on a volume
of 10 GiB. With `builtInStorage` off, the stack has no SeaweedFS and uses a bucket of yours, such as one of AWS or of
the company's own storage.

1. Make a bucket for this cluster alone. The files of two clusters in one bucket cannot be told apart. The stack reaches
   it by path, `https://<endpoint>/<bucket>`.
2. Make keys that may do this and no more. For AWS, with your bucket's name in place of `my-traces`:

   ```json
   {
     "Version": "2012-10-17",
     "Statement": [
       {"Effect": "Allow", "Action": ["s3:PutObject", "s3:GetObject", "s3:DeleteObject"], "Resource": "arn:aws:s3:::my-traces/*"},
       {"Effect": "Allow", "Action": "s3:ListBucket", "Resource": "arn:aws:s3:::my-traces"}
     ]
   }
   ```

3. Put the keys into a Secret of the project `llm-gateway`. Before the first install, make that project in the workspace
   that you will choose for the stack.

   ```sh
   kubectl create secret generic langfuse-s3 -n llm-gateway \
     --from-literal=accessKey=<access key ID> --from-literal=secretKey=<secret access key>
   ```

4. If the storage has a certificate of an authority of your own, put the authority's certificate into a ConfigMap:

   ```sh
   kubectl create configmap langfuse-s3-ca -n llm-gateway --from-file=ca.crt=<file>
   ```

5. In the install, or in a change of the stack's parameters, turn `builtInStorage` off and enter the endpoint without the
   bucket, such as `https://s3.ap-northeast-2.amazonaws.com`, the region, the bucket, and the names of the Secret and the
   ConfigMap. A storage without regions takes `us-east-1`.

**The bucket is tried first.** The task `storage` writes, reads, lists and deletes a small file in it before anything changes. When
that fails, the stack goes on with the storage it had, and tries again a few times. The reason is in the log, for a day:

```sh
kubectl logs -n llm-gateway job/seaweedfs-check
```

What to know before you change a stack that runs:

- **Nothing is moved**, in either direction. The traces from before stay on the pages, as ClickHouse has them. Their images and
  files are not shown while the other storage is used.
- **Traces of about a minute are missing**, until Langfuse has started again: 50 of 65 in our test with a call each second. The
  calls themselves go on, and are in [the log of calls](#the-log-of-calls).
- **The old volume stays**, as the PVC `data-seaweedfs-0`, and so does the Secret `seaweedfs`. With `builtInStorage` on again, both
  are used again and the old files are back. If you will not go back, delete the two to free the space.
- **Be careful with a rule of the bucket that deletes old files.** Under `media/` are the files that the pages show. Those under
  `events/` have to stay for some days at least, as Langfuse reads each again before it writes the trace to ClickHouse.
- **For new keys in the same Secret, restart Langfuse**: `kubectl rollout restart deployment langfuse langfuse-worker -n llm-gateway`.
- The task `storage`, its Job and the ConfigMap `seaweedfs-connection` keep their names, whichever storage it is.

Without the Internet, the storage has to be one that the cluster reaches.

## Give LiteLLM's database more space

LiteLLM's database holds the keys, the budgets and a record of each call. `gatewayDbStorage` is the capacity of the volume of each
of its servers. See how much is used:

```sh
kubectl exec -n llm-gateway litellm-db-1 -c postgres -- df -h /var/lib/postgresql/data
```

To get more, first see whether the storage class can expand volumes. `ALLOWVOLUMEEXPANSION` has to be `true`:

```sh
kubectl get storageclass
```

Then change `gatewayDbStorage` to the larger number. The volumes grow while the database runs, and the data stays. A smaller number
is refused, and so is a larger one where the storage class cannot expand volumes: the task `gatewaydb` fails, the database goes on
unchanged, and entering the old number ends the failure.

Langfuse's database has a capacity of its own, `traceDbStorage`, which grows in the same way.

The volumes of ClickHouse, Valkey and the S3 storage keep the capacity of the first install, whatever the stack says later. To
give one more, expand the volume itself under **Storage** > **Persistent Volume Claims**, where the storage class can expand
volumes: the pod goes on, and an upgrade of the stack leaves the volume as it is. The S3 storage can also be [one of your own](#use-an-s3-storage-of-your-own).

## Record questions and answers

LiteLLM leaves the questions and the answers out of the traces. To have them, such as to evaluate answers,
turn `hideMessages` off. Everybody in the Langfuse project can then read what people write. A change
counts for new requests: what the traces hold already stays.

Some text stays in the traces even so: the text of an error, in which some model servers quote the
request, and the tools' descriptions and the metadata that a program sends.

It is about LiteLLM alone. A program that sends traces of its own decides what is in them.

## Turn tracing off

With `tracing` off, LiteLLM sends nothing more to Langfuse. Its own request log, the usage and the costs go on as before.

- **Langfuse and its databases keep running**, and need the same CPU, memory and storage. The stack cannot leave them out.
- **The traces from before stay**, and `traceDays` still deletes them.
- Programs that [send traces of their own](#trace-more-than-the-requests) still can.
- The pods of LiteLLM are replaced one after the other. If you turn it on again, the requests in between are missing.

## Delete old traces

Give `traceDays` a number of days. The CronJob `langfuse-retention` then deletes older traces each night at 18:17 UTC, **for good**:

- the traces with their steps, scores, questions and answers, in ClickHouse
- the events as they came in, and the images and other files that no newer trace uses, in the S3 storage

Data sets, prompts, accounts and keys stay. ClickHouse gives the space back some minutes later, when it has written its files anew. To see
what was deleted, look at the log of the latest Job:

```sh
kubectl logs -n llm-gateway -l app.kubernetes.io/instance=langfuse,app.kubernetes.io/component=retention --tail=20
```

Langfuse has a data retention of its own, in its paid edition only. The stack does not use it.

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

## Upgrade from 1.0.12 or older

Nothing changes unless you turn `builtInStorage` off: SeaweedFS and Langfuse do not even restart if you come from 1.0.12. The task
`storage` is of the app `object-storage` now, which has the same SeaweedFS in it. Tracing stays on, and no trace is deleted until you set
`traceDays`.

## Upgrade from 1.0.10 or older

- **The key in the Secret `litellm-api-key` stays the same, and may call less**: [the public calls](#what-is-public) alone, also
  inside the cluster. A program that uses it for files, batches, realtime audio or a path without `/v1` gets
  `403`: give it a key of its own under **Virtual Keys** before the upgrade.
- **LiteLLM's pass-throughs are gone**, for every key. A program that calls one, such as `/vllm/` or `/anthropic/`, gets `404`:
  let it use the calls under `/v1`, which have the same models. For Anthropic's API, that is `/v1/messages`.

Other keys, their models, limits and budgets stay as they are.

## Upgrade from 1.0.8 or older

One Valkey server becomes three, with the same data, password and address. The parameter `valkeyReplicas` set to `1` in the
upgrade keeps it at one.

- **Valkey takes no writes for some seconds**, about 8 in our tests. Calls to models go on, but may go somewhat over a
  limit or a budget for about a minute. In our test under load, none of 3,351 calls failed.
- **Some traces are missing.** Langfuse refuses new ones in those seconds. The calls are still in LiteLLM's own records.
- **It needs 4 GiB more storage**, for the volumes of the two new servers, and about 0.4 GiB more memory requested.
- `gatewayDbStorage` and `traceDbStorage` are new too. Keep their default, `8Gi`, which is what the databases have.

## Upgrade from 1.0.7 or older

LiteLLM becomes two pods, and more when there is more to do: see [More calls, more pods](#more-calls-more-pods).

- **The servers of the database `gatewaydb` restart, one after another**, for more connections. Calls go on, but for some
  seconds in which the database changes to another server. With one server, LiteLLM's page and its API for keys do not
  work until it is back.
- **The old pod goes once the new ones take calls.** This one time, it has 30 seconds to end its answers, and longer ones
  are cut off.

## Upgrade from 1.0.2 or older

The traces, the models and the keys stay, and so does the address of the API. These change:

- **LiteLLM's page is no longer on the hostname.** Neither is its API for keys, models and users, nor any path
  outside [the list](#what-is-public). A program outside the cluster that uses one of them stops working:
  look for them before the upgrade.
- **New traces have no questions and answers.** Turn `hideMessages` off in the upgrade to go on with them. The
  old traces keep theirs.
- **The old route goes away.** The versions before had an HTTPRoute `llm-gateway`, which opened all of LiteLLM.
  The stack deletes it once all tasks are **Healthy**, unless its prune policy is `Retain`. See that it is gone:

  ```sh
  kubectl get httproute -n llm-gateway
  ```

  Only `litellm` and `langfuse` may be there. If `llm-gateway` still is, delete it:
  `kubectl delete httproute llm-gateway -n llm-gateway`.

## Delete it

Deleting the stack leaves the traces, the settings and the keys in the project `llm-gateway`, and
installing it again picks them up. To free the space, delete the PVCs and the Secrets there, and
[the two PostgreSQL databases](postgresql.md#after-you-delete-the-stack), which run on until then: all of
them together, as the passwords in the Secrets are the ones the databases were made with.

Never delete the Secrets `litellm` and `langfuse` alone. They hold what the keys in the databases are
encrypted with.

## Limits

- **Traces stay until you delete them**, unless you [set a number of days](#delete-old-traces). Watch the volumes of ClickHouse
  and SeaweedFS.
- **One replica of each part but PostgreSQL, Valkey and LiteLLM.** While Langfuse, ClickHouse or SeaweedFS restarts, LiteLLM goes on, and traces of
  that time may be lost.
- **No files in the browser.** Images and other files in traces are kept, but the browser cannot open
  them, and exports as files are off: the S3 storage has no route. With [a storage of your own](#use-an-s3-storage-of-your-own),
  the browser gets the files from its address, so it opens them only where it reaches that address too.
- **Refused requests are traces too.** A request with a wrong key shows up as an error, without a model.
- Langfuse's page asks `img.shields.io` for a number of stars and LiteLLM's links to its documents
  lead outside. Without the Internet, both pages work all the same.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The task `langfuse` takes long, and its pod shows `Init:Error` or `Init:CrashLoopBackOff` at first | A database was not ready yet | Wait: it tries again. If it goes on, read `kubectl logs -n llm-gateway deploy/langfuse -c migrations`. |
| The task `storage` fails or goes on with `Upgrading` after `builtInStorage` was turned off | The bucket cannot be used: a wrong address, key, region or bucket, or a firewall | Read `kubectl logs -n llm-gateway job/seaweedfs-check`, which says what the storage answered, and correct the parameter or the Secret. |
| A request works, but there is no trace | Langfuse does not answer, or the time range does not hold it | See the pods of `langfuse` and `langfuse-worker`, and LiteLLM's log for export errors. |
| LiteLLM answers `422` with `budget_exceeded` | The key's or the team's budget is spent, or calls that run at the same time hold the rest | See [Set budgets](#set-budgets). |
| The task `gatewaydb` fails after a change of `gatewayDbStorage` | The number is smaller than before, or the storage class cannot expand volumes | Enter the number from before. See [Give LiteLLM's database more space](#give-litellms-database-more-space). |
| `kubectl get pods` shows a pod `valkey-1` or `valkey-2` that stays `Pending` | There is no space for its volume, or no node with memory for it | See `kubectl describe pod -n llm-gateway` with the pod's name. With fewer resources, set `valkeyReplicas` to `1`. |
| Calls take long to start, or cannot connect | All pods of LiteLLM are busy | See [More calls, more pods](#more-calls-more-pods). If `kubectl get hpa -n llm-gateway` shows as many pods as `gatewayMax`, raise it. |
| `kubectl get hpa` shows `<unknown>` in the first minutes | The cluster has no numbers of LiteLLM yet | Wait two minutes. If it stays, the cluster has no metrics API: `kubectl top pods -n llm-gateway` fails too. |
| LiteLLM answers `Invalid model name` | The model is not added, or the key may not use it | See **Model Management**, and the key's models. |
| Signing in to Langfuse leads to another address | Langfuse takes its address from `scheme` and `host`, and the browser uses another | Open the address in `url` exactly. |
| LiteLLM's page does not open | `kubectl port-forward` does not run on this computer, or the address has no `/litellm/ui/` | Run it, and open `http://localhost:4000/litellm/ui/`. |
| A call from outside gets Langfuse's page, or `404` | The path is not public | See [What is public](#what-is-public). |
| A call answers `403` with `Virtual key is not allowed to call this route` | The key is that of `litellm-api-key`, and the call is none of the public ones | Use a key that you make under **Virtual Keys**. See [What is public](#what-is-public). |
| A model answers with a connection error | `limitEgress` is on, or a NetworkPolicy of the model's project keeps LiteLLM out | See [Allow the cluster's models only](#allow-the-clusters-models-only) and [Add your models](#add-your-models). |
| A model answers with `the server answered with a redirect`, or `Error code: 307` | The model's server sends LiteLLM to another address. LiteLLM does not go there, as it could be any in the cluster. | Enter the address that the server itself answers at as the API base. |
| The playground says that the address is blocked | The connection has another address than `apiURL` | Enter `apiURL` exactly. Langfuse refuses other private addresses. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
