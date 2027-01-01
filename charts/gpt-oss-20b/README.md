# gpt-oss-20b

gpt-oss-20b, OpenAI's small open language model for work that needs reasoning and tools.

| | |
|---|---|
| Model | [openai/gpt-oss-20b](https://huggingface.co/openai/gpt-oss-20b/tree/6cee5e81ee83917806bbde320786a8fb61efebee), commit `6cee5e81ee83` |
| License | [Apache-2.0](https://huggingface.co/openai/gpt-oss-20b/blob/6cee5e81ee83917806bbde320786a8fb61efebee/LICENSE) |
| Weights | 13.8 GB |
| Most tokens | 131,072 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-1g-23gb` | MIG 1g.23gb | 65,536 | about 17 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 65,536 | about 17 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 65,536 | about 17 GB | - | not yet |
| `long-context-b200-180gb` | B200 180GB | 131,072 | about 19 GB | - | not yet |
| `long-context-h100-80gb` | H100 80GB | 131,072 | about 19 GB | - | not yet |
| `many-users-b200-180gb` | B200 180GB | 65,536 | about 17 GB | - | not yet |
| `many-users-h100-80gb` | H100 80GB | 65,536 | about 17 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
