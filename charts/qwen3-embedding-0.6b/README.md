# Qwen3-Embedding-0.6B

Qwen3-Embedding-0.6B is an embedding model that turns text into vectors for document search.

| | |
|---|---|
| Model | [Qwen/Qwen3-Embedding-0.6B](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B/tree/97b0c614be4d77ee51c0cef4e5f07c00f9eb65b3), commit `97b0c614be4d` |
| License | [Apache-2.0](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B) |
| Weights | 1.2 GB |
| Most tokens | 32,768 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-1g-23gb` | MIG 1g.23gb | 32,768 | about 8 GB | - | not yet |
| `standard-mig-1g-10gb` | MIG 1g.10gb | 32,768 | about 8 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
