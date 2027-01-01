# Inkling-2-Mini

Inkling-2-Mini, a language model for reasoning over long texts that needs little of a GPU.

| | |
|---|---|
| Model | [thinkingmachines/Inkling-2-Mini](https://huggingface.co/thinkingmachines/Inkling-2-Mini/tree/5703cc202c340ac1bfcaa761345d5fd4cfc1d21c), commit `5703cc202c34` |
| License | [Apache-2.0](https://huggingface.co/thinkingmachines/Inkling-2-Mini) |
| Weights | 20.2 GB |
| Most tokens | 1,048,576 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-2g-45gb` | MIG 2g.45gb | 65,536 | about 25 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 65,536 | about 25 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 65,536 | about 25 GB | - | not yet |
| `long-context-b200-180gb` | B200 180GB | 262,144 | about 32 GB | - | not yet |
| `long-context-h100-80gb` | H100 80GB | 262,144 | about 32 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 65,536 | about 25 GB | - | not yet |
| `many-users-h100-80gb` | H100 80GB | 65,536 | about 25 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
