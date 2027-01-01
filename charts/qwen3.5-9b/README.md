# Qwen3.5-9B

Qwen3.5-9B is a small language model for everyday chats, tool use, and reasoning.

| | |
|---|---|
| Model | [Qwen/Qwen3.5-9B](https://huggingface.co/Qwen/Qwen3.5-9B/tree/c202236235762e1c871ad0ccb60c8ee5ba337b9a), commit `c20223623576` |
| License | [Apache-2.0](https://huggingface.co/Qwen/Qwen3.5-9B/blob/c202236235762e1c871ad0ccb60c8ee5ba337b9a/LICENSE) |
| Weights | 19.3 GB |
| Most tokens | 262,144 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-2g-45gb` | MIG 2g.45gb | 65,536 | about 26 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 65,536 | about 26 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 65,536 | about 26 GB | - | not yet |
| `long-context-b200-180gb` | B200 180GB | 131,072 | about 28 GB | - | not yet |
| `long-context-h100-80gb` | H100 80GB | 131,072 | about 28 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 65,536 | about 26 GB | - | not yet |
| `many-users-h100-80gb` | H100 80GB | 65,536 | about 26 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
