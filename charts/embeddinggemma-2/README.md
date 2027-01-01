# embeddinggemma-2

embeddinggemma-2, a small model that makes vectors of texts, for the search of long documents.

| | |
|---|---|
| Model | [google/embeddinggemma-2](https://huggingface.co/google/embeddinggemma-2/tree/f9972ac22e696a105c482202646979e33e4b5a1e), commit `f9972ac22e69` |
| License | [Apache-2.0](https://huggingface.co/google/embeddinggemma-2) |
| Weights | 1.5 GB |
| Most tokens | 8,192 |
| Needs | Kubernetes >=1.34.0, NVIDIA driver >=580 for a GPU |

## Profiles

A profile that says "not yet" has not been tested on its GPU: its settings and the memory it needs are worked out, not
measured. It may not fit, or be slow. From version 1.0.0 on, every profile of the app has been tested.

| Profile | GPU | Tokens | Memory used | First start | Tested |
|---|---|---|---|---|---|
| `standard-mig-1g-23gb` | MIG 1g.23gb | 8,192 | about 8 GB | - | not yet |
| `standard-b200-180gb` | B200 180GB | 8,192 | about 8 GB | - | not yet |
| `standard-h100-80gb` | H100 80GB | 8,192 | about 8 GB | - | not yet |

## On processors

llama.cpp runs the model without a GPU, from the file [embeddinggemma-2-Q8_0.gguf](https://huggingface.co/ggml-org/embeddinggemma-2-GGUF/blob/6ea3e3a309d12a4779cfda98b8c19800d2d5da71/embeddinggemma-2-Q8_0.gguf) (Q8_0, 0.3 GB). Up to 4 requests are worked on at once, with 8,192 tokens for all of them together. Each size was measured:

| Size | CPU, memory | Load | Time of a request | All together |
|---|---|---|---|---|
| `cpu-2` | 2 cores, 2Gi | 1 at once, 18 tokens in | 0.06 s | 16.7 texts/s |
| `cpu-2` | 2 cores, 2Gi | 4 at once, 18 tokens in | 0.21 s | 19.3 texts/s |
| `cpu-2` | 2 cores, 2Gi | 1 at once, 204 tokens in | 0.60 s | 1.7 texts/s |
| `cpu-2` | 2 cores, 2Gi | 4 at once, 204 tokens in | 2.38 s | 1.7 texts/s |
| `cpu-2` | 2 cores, 2Gi | 32 texts of 203 tokens in one request | 19.55 s | 1.6 texts/s |
| `cpu-4` | 4 cores, 4Gi | 1 at once, 19 tokens in | 0.04 s | 27.7 texts/s |
| `cpu-4` | 4 cores, 4Gi | 4 at once, 18 tokens in | 0.12 s | 34.2 texts/s |
| `cpu-4` | 4 cores, 4Gi | 1 at once, 205 tokens in | 0.33 s | 3.0 texts/s |
| `cpu-4` | 4 cores, 4Gi | 4 at once, 204 tokens in | 1.31 s | 3.0 texts/s |
| `cpu-4` | 4 cores, 4Gi | 32 texts of 203 tokens in one request | 10.33 s | 3.1 texts/s |
| `cpu-8` | 8 cores, 4Gi | 1 at once, 19 tokens in | 0.02 s | 44.2 texts/s |
| `cpu-8` | 8 cores, 4Gi | 4 at once, 18 tokens in | 0.07 s | 54.7 texts/s |
| `cpu-8` | 8 cores, 4Gi | 1 at once, 205 tokens in | 0.19 s | 5.3 texts/s |
| `cpu-8` | 8 cores, 4Gi | 4 at once, 204 tokens in | 0.74 s | 5.4 texts/s |
| `cpu-8` | 8 cores, 4Gi | 32 texts of 203 tokens in one request | 5.80 s | 5.5 texts/s |

Measured on AMD EPYC 7763 (AVX2) with llama.cpp b13880 on 2027-01-02. Another processor is faster or slower.

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`, or under `llama-cpp.overrides`, as in `contextLength: 4096`.
