# bge-m3

bge-m3, a model that makes vectors of texts, for the search of documents in many languages.

| | |
|---|---|
| Model | [BAAI/bge-m3](https://huggingface.co/BAAI/bge-m3/tree/5617a9f61b028005a4858fdac845db406aefb181), commit `5617a9f61b02` |
| License | [MIT](https://huggingface.co/BAAI/bge-m3) |
| Weights | 2.3 GB |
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

llama.cpp runs the model without a GPU, from the file [bge-m3-q8_0.gguf](https://huggingface.co/ggml-org/bge-m3-Q8_0-GGUF/blob/9eba04c5d75ba5a1595e45de734d36bef4e5cb98/bge-m3-q8_0.gguf) (Q8_0, 0.6 GB). Up to 4 requests are worked on at once, with 8,192 tokens for all of them together. Each size was measured:

| Size | CPU, memory | Load | Time of a request | All together |
|---|---|---|---|---|
| `cpu-2` | 2 cores, 2Gi | 1 at once, 16 tokens in | 0.10 s | 10.2 texts/s |
| `cpu-2` | 2 cores, 2Gi | 4 at once, 15 tokens in | 0.33 s | 12.2 texts/s |
| `cpu-2` | 2 cores, 2Gi | 1 at once, 222 tokens in | 1.14 s | 0.9 texts/s |
| `cpu-2` | 2 cores, 2Gi | 4 at once, 221 tokens in | 4.69 s | 0.8 texts/s |
| `cpu-2` | 2 cores, 2Gi | 32 texts of 221 tokens in one request | 38.59 s | 0.8 texts/s |
| `cpu-4` | 4 cores, 4Gi | 1 at once, 16 tokens in | 0.05 s | 18.3 texts/s |
| `cpu-4` | 4 cores, 4Gi | 4 at once, 15 tokens in | 0.18 s | 21.9 texts/s |
| `cpu-4` | 4 cores, 4Gi | 1 at once, 222 tokens in | 0.60 s | 1.7 texts/s |
| `cpu-4` | 4 cores, 4Gi | 4 at once, 221 tokens in | 2.50 s | 1.6 texts/s |
| `cpu-4` | 4 cores, 4Gi | 32 texts of 221 tokens in one request | 20.50 s | 1.6 texts/s |
| `cpu-8` | 8 cores, 4Gi | 1 at once, 15 tokens in | 0.03 s | 30.8 texts/s |
| `cpu-8` | 8 cores, 4Gi | 4 at once, 15 tokens in | 0.10 s | 38.2 texts/s |
| `cpu-8` | 8 cores, 4Gi | 1 at once, 222 tokens in | 0.33 s | 3.0 texts/s |
| `cpu-8` | 8 cores, 4Gi | 4 at once, 222 tokens in | 1.32 s | 3.0 texts/s |
| `cpu-8` | 8 cores, 4Gi | 32 texts of 221 tokens in one request | 10.95 s | 2.9 texts/s |

Measured on AMD EPYC 7763 (AVX2) with llama.cpp b13880 on 2027-01-02. Another processor is faster or slower.

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `vllm.overrides`, as in `maxModelLen: 32768`, or under `llama-cpp.overrides`, as in `contextLength: 4096`.
