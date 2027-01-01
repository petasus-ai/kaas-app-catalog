# Muse-Glimmer-1.5-30B

Muse-Glimmer-1.5-30B, a language model for long documents, tools and agents.

| | |
|---|---|
| Model | [meta-models/Muse-Glimmer-1.5-30B](https://huggingface.co/meta-models/Muse-Glimmer-1.5-30B/tree/4bc2b4050e6e7ea0d989131dbe55d7eb5b1a72aa), commit `4bc2b4050e6e` |
| License | [Apache-2.0](https://huggingface.co/meta-models/Muse-Glimmer-1.5-30B/blob/4bc2b4050e6e7ea0d989131dbe55d7eb5b1a72aa/LICENSE) |
| Weights | 59.6 GB |
| Most tokens | 1,048,576 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-b200-180gb` | B200 180GB | 65,536 | about 67 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 65,536 | about 67 GB | - | not yet |
| `long-context-b200-180gb` | B200 180GB | 262,144 | about 70 GB | - | not yet |
| `long-context-h100-80gb` | H100 80GB | 262,144 | about 70 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 65,536 | about 67 GB | - | not yet |
| `many-users-h100-80gb` | H100 80GB | 65,536 | about 67 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
