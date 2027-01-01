# phi-4

phi-4, Microsoft's language model for mathematics and logic, in English.

| | |
|---|---|
| Model | [microsoft/phi-4](https://huggingface.co/microsoft/phi-4/tree/2db69c1c3e91a05d2c64a3185acfbaf36f744e25), commit `2db69c1c3e91` |
| License | [MIT](https://huggingface.co/microsoft/phi-4/blob/2db69c1c3e91a05d2c64a3185acfbaf36f744e25/LICENSE) |
| Weights | 29.3 GB |
| Most tokens | 16,384 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-2g-45gb` | MIG 2g.45gb | 16,384 | about 36 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 16,384 | about 36 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 16,384 | about 36 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 16,384 | about 36 GB | - | not yet |
| `many-users-h100-80gb` | H100 80GB | 16,384 | about 36 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
