# Qwen3-Embedding-0.6B

Qwen3-Embedding-0.6B is an embedding model that turns text into vectors for document search.

| | |
|---|---|
| Model | [Qwen/Qwen3-Embedding-0.6B](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B/tree/97b0c614be4d77ee51c0cef4e5f07c00f9eb65b3), commit `97b0c614be4d` |
| License | [Apache-2.0](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B) |
| Weights | 1.2 GB |
| Most tokens | 32,768 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 for a GPU |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-1g-23gb` | MIG 1g.23gb | 32,768 | about 8 GB | - | not yet |
| `standard-mig-1g-10gb` | MIG 1g.10gb | 32,768 | about 8 GB | - | not yet |

## On processors

llama.cpp runs the model without a GPU, from the file [Qwen3-Embedding-0.6B-Q8_0.gguf](https://huggingface.co/Qwen/Qwen3-Embedding-0.6B-GGUF/blob/370f27d7550e0def9b39c1f16d3fbaa13aa67728/Qwen3-Embedding-0.6B-Q8_0.gguf) (Q8_0, 0.6 GB). Up to 4 requests are worked on at once, with 8,192 tokens for all of them together. Each size was measured:

| Size | CPU, memory | Load | Time of a request | All together |
|---|---|---|---|---|
| `cpu-2` | 2 cores, 2Gi | 1 at once, 20 tokens in | 0.16 s | 6.4 texts/s |
| `cpu-2` | 2 cores, 2Gi | 4 at once, 20 tokens in | 0.58 s | 6.9 texts/s |
| `cpu-2` | 2 cores, 2Gi | 1 at once, 275 tokens in | 2.08 s | 0.5 texts/s |
| `cpu-2` | 2 cores, 2Gi | 4 at once, 275 tokens in | 8.42 s | 0.5 texts/s |
| `cpu-2` | 2 cores, 2Gi | 32 texts of 274 tokens in one request | 65.86 s | 0.5 texts/s |
| `cpu-4` | 4 cores, 4Gi | 1 at once, 20 tokens in | 0.09 s | 11.4 texts/s |
| `cpu-4` | 4 cores, 4Gi | 4 at once, 20 tokens in | 0.31 s | 12.8 texts/s |
| `cpu-4` | 4 cores, 4Gi | 1 at once, 275 tokens in | 1.12 s | 0.9 texts/s |
| `cpu-4` | 4 cores, 4Gi | 4 at once, 275 tokens in | 4.30 s | 0.9 texts/s |
| `cpu-4` | 4 cores, 4Gi | 32 texts of 274 tokens in one request | 35.06 s | 0.9 texts/s |
| `cpu-8` | 8 cores, 4Gi | 1 at once, 21 tokens in | 0.05 s | 19.8 texts/s |
| `cpu-8` | 8 cores, 4Gi | 4 at once, 20 tokens in | 0.17 s | 22.7 texts/s |
| `cpu-8` | 8 cores, 4Gi | 1 at once, 276 tokens in | 0.60 s | 1.7 texts/s |
| `cpu-8` | 8 cores, 4Gi | 4 at once, 275 tokens in | 2.36 s | 1.7 texts/s |
| `cpu-8` | 8 cores, 4Gi | 32 texts of 274 tokens in one request | 18.45 s | 1.7 texts/s |

Measured on AMD EPYC 7763 (AVX2) with llama.cpp b13880 on 2027-01-02. Another processor is faster or slower.

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`, or under `llama-cpp.overrides`, as in `contextLength: 4096`.
