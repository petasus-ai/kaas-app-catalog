# gpt-oss-120b

gpt-oss-120b is an open language model from OpenAI for work that needs reasoning and tools.

| | |
|---|---|
| Model | [openai/gpt-oss-120b](https://huggingface.co/openai/gpt-oss-120b/tree/b5c939de8f754692c1647ca79fbf85e8c1e70f8a), commit `b5c939de8f75` |
| License | [Apache-2.0](https://huggingface.co/openai/gpt-oss-120b/blob/b5c939de8f754692c1647ca79fbf85e8c1e70f8a/LICENSE) |
| Weights | 65.3 GB |
| Most tokens | 131,072 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-b200-180gb` | B200 180GB | 65,536 | about 78 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 65,536 | about 78 GB | - | not yet |
| `long-context-b200-180gb` | B200 180GB | 131,072 | about 83 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 65,536 | about 78 GB | - | not yet |
| `many-users-h100-80gb` | H100 80GB | 65,536 | about 78 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
