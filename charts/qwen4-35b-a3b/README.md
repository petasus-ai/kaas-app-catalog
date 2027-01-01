# Qwen4-35B-A3B

Qwen4-35B-A3B is a language model for chats and for agents that use tools in tasks of many steps.

| | |
|---|---|
| Model | [Qwen/Qwen4-35B-A3B-FP8](https://huggingface.co/Qwen/Qwen4-35B-A3B-FP8/tree/96ea0a8503cae69ab63ba4710bce595e50d2998e), commit `96ea0a8503ca` |
| License | [Apache-2.0](https://huggingface.co/Qwen/Qwen4-35B-A3B-FP8/blob/96ea0a8503cae69ab63ba4710bce595e50d2998e/LICENSE) |
| Weights | 60.2 GB |
| Most tokens | 1,048,576 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-h100-80gb` | H100 80GB | 65,536 | about 46 GB | - | not yet |

Not offered yet:

- Long documents and chats: It keeps more of the KV cache, in the node's memory. That still has to be tested and measured on a GPU.
- Many users at once: It comes with prefill and decode on GPUs of their own, once that is tested over RDMA.

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`.
