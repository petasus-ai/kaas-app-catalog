# Qwen3-Coder-Next

Qwen3-Coder-Next, a language model for writing code and for agents that work on a repository.

| | |
|---|---|
| Model | [Qwen/Qwen3-Coder-Next-FP8](https://huggingface.co/Qwen/Qwen3-Coder-Next-FP8/tree/da6e2ed27304dd39abadd9c82ef50e8de67bdd4c), commit `da6e2ed27304` |
| License | [Apache-2.0](https://huggingface.co/Qwen/Qwen3-Coder-Next-FP8) |
| Weights | 80.4 GB |
| Most tokens | 262,144 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-b200-180gb` | B200 180GB | 65,536 | about 91 GB | - | not yet |
| `long-context-b200-180gb` | B200 180GB | 262,144 | about 96 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 65,536 | about 91 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
