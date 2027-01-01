# GLM-5.3-Flash

GLM-5.3-Flash, a large language model for code, tools and agents.

| | |
|---|---|
| Model | [zai-org/GLM-5.3-Flash](https://huggingface.co/zai-org/GLM-5.3-Flash/tree/46a050bec13002ad29ee795c16e61cf4fa3c4a9c), commit `46a050bec130` |
| License | [MIT](https://huggingface.co/zai-org/GLM-5.3-Flash/blob/46a050bec13002ad29ee795c16e61cf4fa3c4a9c/LICENSE) |
| Weights | 328.3 GB |
| Most tokens | 1,048,576 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-b200-180gb` | B200 180GB | 65,536 | about 92 GB | - | not yet |

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
