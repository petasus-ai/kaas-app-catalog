# Qwen3-Embedding-8B

Qwen3-Embedding-8B, a large model that makes vectors of texts, for a search of documents that has to be exact.

| | |
|---|---|
| Model | [Qwen/Qwen3-Embedding-8B](https://huggingface.co/Qwen/Qwen3-Embedding-8B/tree/1d8ad4ca9b3dd8059ad90a75d4983776a23d44af), commit `1d8ad4ca9b3d` |
| License | [Apache-2.0](https://huggingface.co/Qwen/Qwen3-Embedding-8B/blob/1d8ad4ca9b3dd8059ad90a75d4983776a23d44af/LICENSE) |
| Weights | 15.1 GB |
| Most tokens | 32,768 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-1g-23gb` | MIG 1g.23gb | 32,768 | about 22 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 32,768 | about 22 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 32,768 | about 22 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
