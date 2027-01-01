# gemma-4-12B-it

gemma-4-12B-it, a language model for chats, tools and reasoning that needs little of a GPU.

| | |
|---|---|
| Model | [google/gemma-4-12B-it](https://huggingface.co/google/gemma-4-12B-it/tree/43c9d014b231474fa7212dbb48a762566c2b255d), commit `43c9d014b231` |
| License | [Apache-2.0](https://huggingface.co/google/gemma-4-12B-it) |
| Weights | 23.9 GB |
| Most tokens | 262,144 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-2g-45gb` | MIG 2g.45gb | 65,536 | about 28 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 65,536 | about 28 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 65,536 | about 28 GB | - | not yet |
| `long-context-b200-180gb` | B200 180GB | 131,072 | about 30 GB | - | not yet |
| `long-context-h100-80gb` | H100 80GB | 131,072 | about 30 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 65,536 | about 28 GB | - | not yet |
| `many-users-h100-80gb` | H100 80GB | 65,536 | about 28 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
