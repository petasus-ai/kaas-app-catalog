# embeddinggemma-2

embeddinggemma-2, a small model that makes vectors of texts, for the search of long documents.

| | |
|---|---|
| Model | [google/embeddinggemma-2](https://huggingface.co/google/embeddinggemma-2/tree/f9972ac22e696a105c482202646979e33e4b5a1e), commit `f9972ac22e69` |
| License | [Apache-2.0](https://huggingface.co/google/embeddinggemma-2) |
| Weights | 1.5 GB |
| Most tokens | 8,192 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-1g-23gb` | MIG 1g.23gb | 8,192 | about 8 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 8,192 | about 8 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 8,192 | about 8 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
