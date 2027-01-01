# kanana-1.5-8b

kanana-1.5-8b, Kakao's small language model for Korean and English.

| | |
|---|---|
| Model | [kakaocorp/kanana-1.5-8b-instruct-2505](https://huggingface.co/kakaocorp/kanana-1.5-8b-instruct-2505/tree/c963a5f4f6496c749f94064a20b33028b0db9f19), commit `c963a5f4f649` |
| License | [Apache-2.0](https://huggingface.co/kakaocorp/kanana-1.5-8b-instruct-2505/blob/c963a5f4f6496c749f94064a20b33028b0db9f19/LICENSE) |
| Weights | 16.1 GB |
| Most tokens | 32,768 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-2g-45gb` | MIG 2g.45gb | 32,768 | about 23 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 32,768 | about 23 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 32,768 | about 23 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 32,768 | about 23 GB | - | not yet |
| `many-users-h100-80gb` | H100 80GB | 32,768 | about 23 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
