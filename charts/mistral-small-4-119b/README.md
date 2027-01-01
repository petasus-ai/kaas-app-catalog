# Mistral-Small-4-119B

Mistral-Small-4-119B, a language model for chats, tools and reasoning in many languages.

| | |
|---|---|
| Model | [mistralai/Mistral-Small-4-119B-2603](https://huggingface.co/mistralai/Mistral-Small-4-119B-2603/tree/7ecb947bde3885a67436a956c76681660eb32456), commit `7ecb947bde38` |
| License | [Apache-2.0](https://huggingface.co/mistralai/Mistral-Small-4-119B-2603) |
| Weights | 120.9 GB |
| Most tokens | 1,048,576 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-b200-180gb` | B200 180GB | 65,536 | about 135 GB | - | not yet |
| `long-context-b200-180gb` | B200 180GB | 131,072 | about 137 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 65,536 | about 135 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
