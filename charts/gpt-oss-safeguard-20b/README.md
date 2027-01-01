# gpt-oss-safeguard-20b

gpt-oss-safeguard-20b is a guardrail model that checks questions and answers against rules that a company writes.

| | |
|---|---|
| Model | [openai/gpt-oss-safeguard-20b](https://huggingface.co/openai/gpt-oss-safeguard-20b/tree/8a11e17b25c973a24099d4016bf2e17dd7ec1574), commit `8a11e17b25c9` |
| License | [Apache-2.0](https://huggingface.co/openai/gpt-oss-safeguard-20b/blob/8a11e17b25c973a24099d4016bf2e17dd7ec1574/LICENSE) |
| Weights | 13.8 GB |
| Most tokens | 131,072 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-1g-23gb` | MIG 1g.23gb | 32,768 | about 18 GB | - | not yet |
| `standard-mig-3g-40gb` | MIG 3g.40gb | 32,768 | about 18 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 32,768 | about 18 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
