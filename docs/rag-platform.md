# RAG Platform

The stack template `rag-platform` installs Dify, where people build chatbots, agents and workflows
that answer from their own documents. This way of answering is called RAG, retrieval-augmented
generation: the documents are cut into pieces, each piece is stored as a vector, and the pieces
closest to a question go to the language model with it.

- **Dify** has the console where people build, the apps they publish, and an API for each app.
- **Qdrant** holds the vectors of the documents.
- **SeaweedFS** holds the files people upload.
- **PostgreSQL** holds everything else, and **Valkey** the queue of the work to do.

A cluster takes one, in the project `rag-platform`.

The stack brings no language model. Dify uses one that is there: the stack
[Private LLM Chat](llm-chat.md), [the one for CPUs](llm-chat-cpu.md), the app Ollama, or a provider on the Internet.

This page is for the user who installs the stack and for the administrator of Dify.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 0.8 CPUs and 3.9 GiB requested. |
| Storage | 72 GiB by default, from the default storage class: 20 for files, 10 for each of the three database servers, 10 each for the vectors and the plugins, and 2 for the queue. |
| Pod Security | The level `baseline` or `privileged` in the project, if it has one. Under `restricted` the sandbox, which runs the code of workflows, is refused. |
| Models | An embedding model, which makes the vectors, and a chat model |
| Internet | `pypi.org`, when a plugin is installed. See [without the Internet](#a-cluster-without-the-internet). |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `rag-platform`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **RAG Platform**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `rag-platform` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `rag-platform.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `marketplace` | Plugin marketplace | Off by default. On, Dify's console offers the plugins of `marketplace.dify.ai`, which the cluster and the browsers must reach. |
   | `packageIndex` | Python package index | Empty, unless the cluster has no Internet. |
   | `fileStorage` | File volume capacity | `20Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks are **Healthy**: `db`, `cache`, `vectors` and `storage` start
together, then come `dify` and `route`.

## Sign in

Do this right after the install: the first visitor makes the administrator's account.

1. Get the password that lets you make it. The output `setupSecret` names the Secret:

   ```sh
   kubectl get secret dify -n rag-platform -o jsonpath='{.data.init-password}' | base64 -d; echo
   ```

2. Open the output `url`, and enter that password.
3. Enter an email, a name and a password for the administrator. From now on, sign in with these. The
   password in the Secret has done its work.

Nobody can sign up. Invite people with **Invite members** in the menu of the workspace. Without a mail
server, Dify shows a link to send them.

## Add a model

Models come as plugins, which the console calls integrations. One fits most servers:
**OpenAI-API-compatible**.

1. Get the plugin:
   - With `marketplace` on: click **Marketplace** in the console, and find it there.
   - With `marketplace` off: on a computer with the Internet, open
     [its page in the marketplace](https://marketplace.dify.ai/plugin/langgenius/openai_api_compatible)
     and download the `.difypkg` file. Then click **Integrations > Install integration > Local
     Package File** in the console, and choose the file.
2. Under **Integrations > Model Provider**, open **OpenAI-API-compatible** and add an embedding model
   (**Text Embedding**) and a chat model (**LLM**), each by its name, its address and its key:

   | Where the model is | API endpoint URL | Key |
   |---|---|---|
   | The stack Private LLM Chat, a chat model | `http://litellm.llm-chat.svc:4000/v1` | The one in the Secret `llm-chat/litellm-api-key` |
   | The app Ollama, installed in the project `rag-platform` | `http://<release>.rag-platform.svc:11434/v1` | Any text |
   | A provider on the Internet | The provider's | The provider's |

   Ollama runs embedding models well without a GPU: set its value `models`, such as
   `[nomic-embed-text]`.

## Ask your documents

This uses every part of the stack.

1. Click **Knowledge**, create a knowledge base, and upload a document. The file goes to SeaweedFS.
2. Choose **High Quality** and the embedding model, then **Save & Process**. The document is cut into
   pieces, and their vectors go to Qdrant.
3. Open the knowledge base's **Retrieval Testing**, and ask something the document answers. The closest
   pieces come first.
4. Click **Studio > Create from Blank > Chatbot**, choose the chat model, and add the knowledge base
   under **Knowledge**. Ask the same question: the answer names the document it comes from.
5. Click **Publish**. The app now has a page of its own, to give to people, and an API, with keys that
   you make there.

A program in the cluster calls the app with the app's key in `$KEY`, at the output `apiURL`:

```sh
curl http://dify.rag-platform.svc/v1/chat-messages \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"inputs": {}, "query": "What does the contract say?", "response_mode": "blocking", "user": "me"}'
```

From outside the cluster, the address is the output `url` with `v1` at its end.

The outputs `qdrantURL` and `qdrantSecret` are for programs that use the vectors by themselves.

## What workflows may reach

The code and the HTTP requests of workflows go out through a proxy. It lets them reach the Internet,
and refuses private addresses, the cluster's own among them, so that who builds a workflow does not get
into the cluster's network by it. The message then speaks of SSRF protection. To let workflows reach
something inside, copy the template, as [the Three-Tier Web App's guide](three-tier-web-app.md#run-your-own-application)
says, and name it in the values of the task `dify`:

```yaml
ssrfProxy:
  allowDomains: [my-api.my-project.svc]
  allowNetworks: [10.20.0.0/16]
```

Plugins, the models' too, do not use the proxy. A plugin is a program that runs in the cluster: only
administrators should install them, and only ones you trust.

## A cluster without the Internet

Nothing in the stack asks for the Internet by itself. A plugin does when it is installed: the
marketplace's file holds the plugin, but not the Python packages it needs. There are two ways.

**With a mirror of pypi.org.** Nexus, Artifactory and others can be one. Enter its URL as
`packageIndex`, and install the file from the marketplace as above.

**With the packages in the file.** This changes the file, so its signature is no longer valid, and Dify
has to be told not to ask for one:

1. On a computer with the Internet, unpack the plugin, and get its packages for the cluster's
   processors (`manylinux2014_x86_64`, or `manylinux2014_aarch64` for ARM):

   ```sh
   unzip -d plugin openai_api_compatible.difypkg && cd plugin
   pip download -r requirements.txt -d wheels --only-binary=:all: \
     --python-version 3.12 --platform manylinux2014_x86_64 --platform manylinux_2_28_x86_64
   ```

2. Make Dify take them from there, and pack the plugin again. It may have 50 MB at most.

   ```sh
   { echo "--no-index"; echo "--find-links=./wheels/"; cat requirements.txt; } > r && mv r requirements.txt
   rm -f pyproject.toml uv.lock .difyignore
   zip -r ../openai_api_compatible-offline.difypkg .
   ```

3. Copy the template, with `plugins: {verifySignature: false}` in the values of the task `dify`, and
   install the stack from the copy. From then on, anyone who may install plugins may install any file.

## When you delete the stack

The volumes stay in the project `rag-platform`, and so do the Secrets with the passwords and keys.
Installed again, the stack has the same accounts, apps, documents and plugins.

Keep them together, in a backup too: the models' keys in PostgreSQL are encrypted with a key that is in
SeaweedFS, and the vectors in Qdrant belong to documents in PostgreSQL.

To free the space, delete the PVCs and the Secrets there, and
[the database](postgresql.md#after-you-delete-the-stack), which runs on until then.

## Limits

- **One of each.** Every part but the database has one replica. The stack is down for a minute or two while Dify is
  upgraded.
- **Dify's license.** It is the Apache License 2.0 with two conditions. Without a written consent of its
  makers, LangGenius, you may not run a service for several tenants with it, and one workspace of Dify is
  one tenant: keep to the one workspace it makes. And you may not remove or change the logo or the
  copyright notice in its console and apps.
- **Agents that work in a sandbox of their own**, a preview in Dify that is off as Dify comes, are not
  part of the stack.
- **Mail** is not set up. A copy of the template can, with `extraEnv` in the values of the task `dify`.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| A plugin does not install, and the message says `failed to install dependencies` | The plugin's Python packages did not come: the cluster does not reach `pypi.org` | Set `packageIndex`. See [without the Internet](#a-cluster-without-the-internet). |
| A plugin is refused for a bad signature | The file is not as the marketplace has it | Download it again. For one you packed yourself, see [without the Internet](#a-cluster-without-the-internet). |
| A model cannot be added | Dify asks the model once, and got no answer | Check the address, with `/v1` at its end, and the key. The app Ollama answers only its own project. |
| A document stays in the queue, or shows an error | The embedding model does not answer | See the log of the worker: `kubectl logs -n rag-platform deploy/dify-worker -c worker`. |
| A workflow's code step fails at once, and the project has no pod `dify-sandbox` | The project's Pod Security level is `restricted` | Set the level `baseline`, or do without code steps. |
| The worker's log has an error `character varying = uuid` every minute | An error in Dify 1.21.1, in the timeouts of its **Human Input** steps | Nothing, unless workflows use that step: such a step may wait past its timeout. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
