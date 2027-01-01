# Qwen3Guard-Gen-4B

Qwen3Guard-Gen-4B is a guardrail safety model that detects harmful content and jailbreak attempts in questions and answers.

| | |
|---|---|
| Model | [Qwen/Qwen3Guard-Gen-4B](https://huggingface.co/Qwen/Qwen3Guard-Gen-4B/tree/6ec42827da0c1ff11e7a49dc269d2e810d27e108), commit `6ec42827da0c` |
| License | [Apache-2.0](https://huggingface.co/Qwen/Qwen3Guard-Gen-4B/blob/6ec42827da0c1ff11e7a49dc269d2e810d27e108/LICENSE) |
| Weights | 8.8 GB |
| Most tokens | 32,768 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-1g-23gb` | MIG 1g.23gb | 32,768 | about 16 GB | - | not yet |
| `standard-mig-2g-20gb` | MIG 2g.20gb | 32,768 | about 16 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 32,768 | about 16 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
