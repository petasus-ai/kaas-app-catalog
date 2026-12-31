# Document Q&A

The stack template `document-qa` answers questions from your own documents, with models that run in the cluster. Neither the documents nor the
questions leave it:

- **RAGFlow** is the page. It reads the documents, PDF, Word, Excel, PowerPoint, text and pictures of pages, finds the passages that a question is
  about, and shows them with the answer.
- **vLLM** runs the language model that writes the answers, on the cluster's GPUs.
- **Text Embeddings Inference** (TEI) runs the model `BAAI/bge-m3` on processors. It turns passages and questions into vectors, by which RAGFlow
  finds what means the same in other words, in some 100 languages.
- RAGFlow brings its own **MariaDB**, **OpenSearch**, **Valkey**, **SeaweedFS** and **NATS**.

Every account has both models from the start: nobody has to enter an address or a key. A cluster takes one, in the project `document-qa`.

This page is for the user who installs the stack and for the cluster administrator who prepares the cluster.

The template [`rag-platform`](rag-platform.md) brings Dify instead, to build chatbots and workflows of your own on models that you have
already. This one is a finished page with its models, and needs a GPU.

## What the cluster needs

| What | How much |
|---|---|
| GPU | One NVIDIA GPU with 24 GB of memory or more for the default model, Qwen3-8B, given out by the NVIDIA DRA driver |
| GPU driver | 580 or later: vLLM's image is built with CUDA 13.2 |
| Kubernetes | 1.34 or later. 1.35 or later for a [model from an image](#a-cluster-without-the-internet). |
| CPU and memory | 3.05 CPU and 15 GiB in requests, 51.6 GiB of memory in limits. vLLM has 2 CPU, 8 GiB and 32 GiB of these. |
| Storage | 104 GiB in seven PVCs with the default sizes, 40 GiB of it for the language model |
| Disk of the GPU's node | 10 GB for vLLM's image, compressed, and more once unpacked |
| Pod Security | The project `document-qa` must allow the profile `baseline`: RAGFlow's server runs as root. `restricted` refuses it. |
| Internet | `huggingface.co`, once, for the two models, 16 GB and 2.3 GB. See [without the Internet](#a-cluster-without-the-internet). |

A quota of the project `document-qa` must leave room for this, the GPU included. If it limits GPUs by model, enter that model's device class at
the install.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster administrator first assigns a hostname to the
project `document-qa`, as [the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Document Q&A**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `document-qa` does not exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `document-qa.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `model` | Model | `Qwen/Qwen3-8B` by default. See [Use another model](#use-another-model). |
   | `gpuCount` | GPUs | `1` by default. vLLM splits a larger model over more, all on one node. |
   | `deviceClass` | Device class | `gpu.nvidia.com`, a whole GPU of any model. Name a class such as `b200-180gb.gpu.nvidia.com` to choose the GPU's model, or where the quota limits GPUs by model. |
   | `modelStorage` | Model volume capacity | `40Gi` by default |
   | `modelImage` | Model image | Empty, unless the model comes from an image |
   | `vllmArgs` | vLLM arguments | For Qwen3. Another family of models needs its own. |
   | `documentStorage` | Document volume capacity | `20Gi` by default, for each of two volumes, the documents and the search index. It counts at the first install only: a later change does not resize them. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its four tasks are **Healthy**: `vllm` and `embedding` start together, then come `ragflow` and `route`. `vllm` takes
longest: it pulls a large image, downloads the model and loads it, and shows **Progressing** for that time. If it shows **Failed** after 15 minutes,
its pod does not start, as when no GPU is free. An older platform shows that for a model that still loads, too; there it turns **Healthy** by itself.

The outputs:

| Output | What it is |
|---|---|
| `url` | The page's address |
| `adminURL` | The address of the administrator's page, where the accounts are made |
| `adminSecret` | The Secret with the administrator's email, under `username`, and `password` |
| `apiURL`, `publicApiURL` | The address of the API, inside the cluster and from outside |
| `model` | The language model. RAGFlow and the API know it as `chat-model`. |

## Sign in, and make the accounts

The administrator's account is for the administrator's page alone. The page for documents refuses it.

1. Open the output `adminURL`, and sign in with this email and password:

   ```sh
   kubectl get secret ragflow-admin -n document-qa -o jsonpath='{.data.username}' | base64 -d; echo
   kubectl get secret ragflow-admin -n document-qa -o jsonpath='{.data.password}' | base64 -d; echo
   ```

2. Under **Users**, click **New user**, and enter the email and a password of each person, you included. Nobody can sign up.
3. Each person opens `url`, and signs in with these.

Some seconds after an account is made, it has both models as its defaults, under **Integrations**, **Models**.

## Ask a first question

1. Under **Context**, tab **Dataset**, click **+** at the top right. Enter a name, leave the embedding model and **General** as they are, and click
   **Save**.
2. In the dataset, under **Files**, click **+**, then **Upload file**. Choose your documents, turn on **Parse on creation**, and click **Save**. A document
   is ready when its dot is green. One page of text takes seconds.
3. Under **Application**, tab **Chat**, click **+**, enter a name, and click **Save**. Open the chat, click **Configuration**, choose the dataset under
   **Datasets**, and click **Save**.
4. Click **New conversation**, and ask, in any language. Stay on the page until the answer is there: leaving it stops the answer.
5. Point at a number such as **[1]** in the answer to see the passage it is from, and click the file's name there to open the document. A language model
   can misread a passage, so look at it before you rely on an answer.

Everybody sees their own datasets and chats alone. To share a dataset, invite people under **Team**, which they
accept there, and set the dataset's **Permissions** to **Team** in its configuration. They can change it too then.

## From programs

Each person makes keys of their own: click your picture at the bottom left, then **API**, **API Key** and **Create new key**. With it, and with a file `rules.pdf`:

```sh
KEY=ragflow-...                                             # the key
API=https://document-qa.c1.example.org/api/v1               # the output publicApiURL

curl -sS $API/datasets -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"name": "House rules", "parse_type": 1, "parser_id": "general"}' | tee dataset.json
DATASET=$(jq -r .data.id dataset.json)

curl -sS $API/datasets/$DATASET/documents -H "Authorization: Bearer $KEY" -F file=@rules.pdf | tee document.json
DOCUMENT=$(jq -r '.data[0].id' document.json)
curl -sS $API/datasets/$DATASET/chunks -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d "{\"document_ids\": [\"$DOCUMENT\"]}"
until curl -sS "$API/datasets/$DATASET/documents?id=$DOCUMENT" -H "Authorization: Bearer $KEY" |
  jq -r '.data.docs[0].ingestion_status' | tee /dev/stderr | grep -qE 'COMPLETED|FAILED|STOPPED'; do sleep 5; done

curl -sS $API/chats -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d "{\"name\": \"House rules\", \"dataset_ids\": [\"$DATASET\"]}" | tee chat.json | jq -r .data.llm_id
CHAT=$(jq -r .data.id chat.json)

curl -sS $API/openai/$CHAT/chat/completions -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"model": "model", "stream": false, "extra_body": {"reference": true},
       "messages": [{"role": "user", "content": "How many days before a holiday must I ask for it?"}]}' | jq .
```

The last address is that of OpenAI's API, so a program written for that can ask your documents: its base URL is `$API/openai/$CHAT`. Inside the
cluster, take the output `apiURL`.

## Use another model

Change `model` in the stack's parameters. The answers stop while the new model is downloaded and loaded. RAGFlow knows every model as `chat-model`, so
the accounts and the chats that are there go on with the new one. Whoever chose a default model of their own keeps it.

The default of `vllmArgs` is for Qwen3, and ends with an argument that lets it answer without reasoning first. Without that, each answer takes much longer.
What else to look at with another model, such as its memory, its arguments and its volume, is in
[the LLM chat's guide](llm-chat.md#use-another-model).

The model that makes the vectors, `BAAI/bge-m3`, is no parameter. The vectors of all the documents are its own: with another one they would all have to
be read again.

## A cluster without the Internet

RAGFlow's server makes no call outside, and the two model servers only for their models. The page with the API's description lets the browser load one
picture from GitHub, and does without it. The models:

- **The language model** comes from an image that you make, in a registry the cluster reaches. Enter it as `modelImage`. How to make one is in
  [the LLM chat's guide](llm-chat.md#a-cluster-without-the-internet).
- **The embedding model** has to be on the claim `tei-models` before TEI starts. TEI
  looks for it as Hugging Face's own tool keeps it. On a machine with the Internet:

  ```sh
  hf download BAAI/bge-m3 --cache-dir tei-models
  ```

  Install the stack, copy what is in `tei-models` to the root of the claim with a pod that mounts it, and delete the pod of `tei`. Without the Internet, TEI
  takes two minutes longer to start, as it first waits for an answer from Hugging Face.

## When you delete the stack

The documents, the databases, the accounts, the models and the passwords stay in the project `document-qa`, and installing the stack again picks
them up.

To delete the data for good, delete the PVCs and the Secrets in the project, all of them together: the passwords in the Secrets are the ones that the databases
were made with.

**A backup** needs MariaDB, SeaweedFS and OpenSearch of the same time, and the Secrets. NATS and Valkey hold work in progress alone.

## Limits

- **RAGFlow has one replica**, and so has each of its databases. While one restarts, the page is away.
- **No reranking.** RAGFlow can sort the passages once more with a second model, and asks for that in a form that TEI does not speak. The search takes the
  words and the vectors together without it.
- **Everybody's models are the same**, and vLLM answers many at once, as far as the GPU's memory goes. Reading documents is done one after another.
- **Documents of up to 1 GB** each can be uploaded.
- **A small container beside RAGFlow gives the accounts their models**, as RAGFlow itself knows no defaults for all. It writes a key for itself into RAGFlow's
  database for that, and deletes it at once. A provider **VLLM** that somebody deletes from the own account is back after RAGFlow's next restart.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| `super admin should not login to this page` | The administrator's account is for `adminURL` alone | Make an account there, and use that one |
| A new account has no models | They come some seconds after it is made | `kubectl logs -n document-qa ragflow-0 -c models` says what is missing |
| The pod `ragflow-0` is not made: `violates PodSecurity "restricted"` | The project allows less than RAGFlow needs | Set the project's label `pod-security.kubernetes.io/enforce` to `baseline` |
| A document stays in the state **FAIL** | Its state shows the reason. Most often a model did not answer. | See whether the pods `tei` and `vllm` are ready, and parse it again |
| The template is not in the App Store | The catalog's GPU switch is off, or the cluster has no shared gateway yet | Ask the operator of the Service Hub about the switch. For the gateway, see [the Git server's guide](git-server.md#troubleshooting). |
| The task `vllm` does not get ready | It has no GPU, or the model does not fit | See [the LLM chat's guide](llm-chat.md#troubleshooting) |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
