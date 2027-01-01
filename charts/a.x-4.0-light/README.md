# A.X-4.0-Light

A.X-4.0-Light is a small language model for Korean from SK Telecom.

| | |
|---|---|
| Model | [skt/A.X-4.0-Light](https://huggingface.co/skt/A.X-4.0-Light/tree/ba21c20ea1b31ded1ec3e2fb432335077dc4be98), commit `ba21c20ea1b3` |
| License | [Apache-2.0](https://huggingface.co/skt/A.X-4.0-Light/blob/ba21c20ea1b31ded1ec3e2fb432335077dc4be98/LICENSE) |
| Weights | 14.5 GB |
| Most tokens | 16,384 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-1g-23gb` | MIG 1g.23gb | 16,384 | about 20 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 16,384 | about 20 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 16,384 | about 20 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 16,384 | about 20 GB | - | not yet |
| `many-users-h100-80gb` | H100 80GB | 16,384 | about 20 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
