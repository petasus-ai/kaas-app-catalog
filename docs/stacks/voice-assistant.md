# Voice Assistant

The stack template `voice-assistant` turns speech into text, and lets a language model work with it, such as writing the minutes of a
recorded meeting:

- **Open WebUI** is the page. People speak into the microphone, or upload a recording, and then ask about it.
- **Whisper** writes down what was said, in some 100 languages. It runs on processors alone.
- **LiteLLM** is the one door to Whisper and to the language models, for the page and for your programs, with one key.
- Two **PostgreSQL** databases and a **Valkey** serve Open WebUI and LiteLLM.

It needs no GPU. **It brings no language model**: writing down speech works at once, and for summaries and answers you add a model
of a provider, or one that runs in the cluster, see [Add a language model](#add-a-language-model). A cluster takes one, in the project
`voice-assistant`.

This page is for the user who installs the stack.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 1.3 CPUs and 4.6 GiB requested; the memory limits add up to 21.5 GiB. Whisper uses more CPUs while it works, as many as the node has free. |
| Storage | 78 GiB by default, from the default storage class: 20 for the uploaded files, 10 for Whisper's models, and 8 for each of the three servers of the two databases |
| Operator | The app `cloudnative-pg`, see [The database of a stack](postgresql.md#before-the-first-of-these-stacks) |
| HTTPS | For the microphone: browsers give it only to pages with `https`. Uploads work without. |
| Internet | Whisper's model comes from Hugging Face at the first start, 0.5 GB for the default one. After that nothing does, but for the language model of a provider. |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `voice-assistant`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the operator that runs the stack's PostgreSQL, the
Helm app `cloudnative-pg`: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Voice Assistant**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `voice-assistant` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `voice-assistant.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `whisperModel` | Whisper model | `Systran/faster-whisper-small` by default. See [Better or faster](#better-or-faster). You can change it later. |
   | `fileStorage` | File volume capacity | `20Gi` by default, for the recordings. An hour of speech is 30 to 60 MB. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for each of the two databases. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its seven tasks, `gatewaydb`, `chatdb`, `valkey`, `speech`, `litellm`, `chat` and `route`, are **Healthy**. The first
install takes some minutes: the images are 3 GB together, and Whisper's model is downloaded.

The outputs:

| Output | What it is |
|---|---|
| `url` | The page's address |
| `adminSecret` | The Secret with the `email` and `password` of its administrator |
| `gatewaySecret` | The Secret with the password of LiteLLM's page, under `master-key`. The user is `admin`. |
| `apiURL`, `publicApiURL` | The address of the API, inside the cluster and from outside |
| `apiKeySecret` | The Secret with a key for it, under `api-key`. It may use the models by [the calls below](#from-programs) and nothing else. |

## Sign in, and speak

1. Open `url`, and sign in as `admin@example.com` with this password:

   ```sh
   kubectl -n voice-assistant get secret open-webui-admin -o jsonpath='{.data.password}' | base64 -d
   ```

2. Click the microphone in the message box, allow it, say something, and click the check mark. After some seconds the text is in the
   box. This works before there is a language model.

## Add a language model

LiteLLM keeps the models and the keys of their providers. A model you add there is in the page's list a few seconds later.

LiteLLM's page has no public address, as one master key opens all of it. You reach it with `kubectl port-forward`.

1. On the computer with your browser, run this, and leave it running:

   ```sh
   kubectl -n voice-assistant port-forward svc/litellm 4000
   ```

   Open `http://localhost:4000/litellm/ui/`, and sign in as `admin` with the master key:

   ```sh
   kubectl -n voice-assistant get secret litellm -o jsonpath='{.data.master-key}' | base64 -d
   ```

2. Open **Model Management**, and click **Add Model**.
3. **For a model of a provider**, choose the provider, and enter the model's name and the provider's key. What is said is then sent to that
   provider as text; the recordings stay in the cluster.

**For a small model in the cluster, without a GPU**, first install the app `ollama` from the App Store, **into the project
`voice-assistant`**, as it lets in its own project alone, with the release name `ollama` and these values:

```yaml
models: ["qwen2.5:1.5b"]
contextLength: 16384     # how much text it can read at once, here about an hour of speech
```

Once it is ready, it has downloaded the model, 1 GB. Then in LiteLLM choose the provider **Ollama Chat**, the model name `qwen2.5:1.5b`, and
in place of what stands under **API Base**, `http://ollama.voice-assistant.svc:11434`. Click **Add Model**.

Such a model shows that everything works. For good minutes take a larger one: with a GPU, `ollama` or the app `vllm` runs it.

## Have the minutes written

1. On the page, start a new chat, and see that your model is chosen, beside the microphone.
2. Click **+**, then **Upload Files**, and choose a recording, such as `.m4a`, `.mp3` or `.wav`.
3. Ask, in any language: `Write the minutes of this meeting: the decisions, and who does what until when.`

You need not wait: the question stays above the message box while the recording is written down, and goes to the model after that.

A click on the file shows the whole text. What you can say with the microphone, you can upload too, and the other way round.

## Add people

Nobody can sign up by themselves. Click your picture at the bottom left, then **User Management**, and add people there. To let them sign up, turn that on under
**Settings**, **Authentication**. Everyone sees
their own chats and recordings, and may use all the models.

## From programs

Speech and language models have one address and one key, those of OpenAI's API. The speech model's name is `whisper-1`:

```sh
KEY=$(kubectl -n voice-assistant get secret litellm-api-key -o jsonpath='{.data.api-key}' | base64 -d)
API=https://voice-assistant.c1.example.org/litellm/v1       # the output publicApiURL

TEXT=$(curl -sS $API/audio/transcriptions -H "Authorization: Bearer $KEY" \
  -F model=whisper-1 -F response_format=text -F file=@meeting.m4a)
echo "$TEXT"

jq -n --arg text "$TEXT" '{model: "qwen2.5:1.5b", messages: [
  {role: "user", content: ("List the tasks in this text, one in a line, with the name of who does it:\n\n" + $text)}]}' |
curl -sS $API/chat/completions -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" -d @- |
jq -r '.choices[0].message.content'
```

- From outside, only the calls to models are open, and each needs a key.
- The key in `litellm-api-key` may call only these paths under `/v1`, inside the cluster too: chat, completions, responses, messages, embeddings,
  rerank, moderations, audio, images and the list of models. Another path answers `403` with `Virtual key is not allowed to call this route`:
  use a key that you make under **Virtual Keys**. LiteLLM's pass-throughs, such as `/vllm/`, answer `404` for every key. This is so from
  version 1.0.6 of the template on. See [What is public](llm-gateway.md#what-is-public).
- `response_format=srt` or `vtt` gives subtitles, and `verbose_json` the time of each sentence.
- `-F language=ko` says which language it is. Without it Whisper finds out by itself, from the first half minute.
- Inside the cluster, take `apiURL`, `http://litellm.voice-assistant.svc:4000/v1`.
- Give each program a key of its own, under **Virtual Keys** on [LiteLLM's page](#add-a-language-model). `whisper-1` does not show in the list of models that a key
  gets, as it is no model to chat with, and works all the same.

## Better or faster

With the default model and 5 CPUs, a recording of 35 seconds took 6 seconds, and one of ten minutes a minute and 20 seconds. Where other apps keep
the CPUs busy it takes many times as long. For speed, give Whisper a node with free CPUs.

A larger Whisper model makes fewer mistakes, above all in languages other than English, and with names. Change the parameter `whisperModel` of the
stack: the new model is downloaded, and Whisper is away until then.

## A cluster without the Internet

The stack itself makes no call outside after the first start. For the first one, Whisper needs its model:

- With a mirror of Hugging Face, copy the template, and give the task `speech` the value `huggingFace: {endpoint: https://...}`.
- Without one, give it `huggingFace: {download: false}`, and copy the model to the claim `whisper-models` from a machine with the Internet, as
  the comments in the values of the app `whisper` say.

The language model has to run in the cluster then.

## When you delete the stack

The chats, the recordings, the settings, the models in LiteLLM and the passwords stay in the project, and installing the stack again picks them up.
[The two PostgreSQL databases](postgresql.md#after-you-delete-the-stack) run on until you delete them. The app `ollama` is not part of the stack, and stays
too.

To delete the data for good, delete the PVCs and Secrets in the project `voice-assistant` and the two databases, all of them together, as the passwords in the
Secrets are the ones the databases were made with. The key in the Secret `litellm` is what the providers' keys are encrypted with.

**A backup** needs the databases, the volume `open-webui-data` and the Secrets.

## Limits

- **One Whisper.** Recordings that come at the same time share its CPUs, and each takes longer. Whisper finishes a recording even when the program that sent it has
  given up waiting.
- **It writes down what is said, and not who says it.**
- **The recordings stay** on the volume until their chat or file is deleted. Nothing deletes old ones.
- **Voice mode**, the round button beside the microphone, speaks the answers with the browser's own voice.
- **Open WebUI's tools are off**, such as its notes, its memory and its search in earlier chats: their descriptions go to the model with every question, and are
  more than a small model can read. The administrator turns them on for a model that can, under **Settings**, **Models**, with the pencil
  beside the model, in its **Features**, **Builtin Tools**.
- **One replica of each part but PostgreSQL.** While one restarts, the page or the API is away.
- **License.** Where more than 50 people use Open WebUI in 30 days, its name and logo may not be changed or hidden.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The page has no microphone, or the browser does not ask for it | The page is on `http` | Use `https`. Uploads work without it. |
| The answer has nothing to do with the recording, or is a form with blanks | The model cannot read that much text at once, and the start was cut off | Give it a larger context, for Ollama `contextLength`, or take a larger model |
| **Select a model** instead of a model's name | There is no language model in LiteLLM | See [Add a language model](#add-a-language-model) |
| The pod `litellm` shows `Init:Error` or `Init:CrashLoopBackOff` at first | Its database was not ready yet | Wait: it tries again |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
