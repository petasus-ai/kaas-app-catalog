# gemma-4-E2B-it

gemma-4-E2B-it, a small language model for short chats, summaries and rewriting, which runs on CPUs without a GPU.

| | |
|---|---|
| Model | [google/gemma-4-E2B-it-qat-q4_0-gguf](https://huggingface.co/google/gemma-4-E2B-it-qat-q4_0-gguf/tree/675cff42a74c774d6cb76f76d8eacb49b48c9b93), commit `675cff42a74c` |
| License | [Apache-2.0](https://huggingface.co/google/gemma-4-E2B-it-qat-q4_0-gguf) |
| Weights | 3.4 GB |
| Most tokens | 131,072 |
| Needs | Kubernetes >=1.30.0 |

## On processors

llama.cpp runs the model without a GPU, from the file [gemma-4-E2B_q4_0-it.gguf](https://huggingface.co/google/gemma-4-E2B-it-qat-q4_0-gguf/blob/675cff42a74c774d6cb76f76d8eacb49b48c9b93/gemma-4-E2B_q4_0-it.gguf) (Q4_0, 3.4 GB). Up to 4 requests are worked on at once, with 16,384 tokens for all of them together. Each size was measured:

| Size | CPU, memory | Load | First token | Each request | All together |
|---|---|---|---|---|---|
| `cpu-4` | 4 cores, 6Gi | 1 at once, 132 tokens in | 0.6 s | 26 tokens/s | 24 tokens/s |
| `cpu-4` | 4 cores, 6Gi | 4 at once, 132 tokens in | 2.3 s | 10 tokens/s | 34 tokens/s |
| `cpu-4` | 4 cores, 6Gi | 1 at once, 825 tokens in | 3.7 s | 25 tokens/s | 14 tokens/s |
| `cpu-4` | 4 cores, 6Gi | 4 at once, 825 tokens in | 14.8 s | 9 tokens/s | 18 tokens/s |
| `cpu-8` | 8 cores, 8Gi | 1 at once, 132 tokens in | 0.3 s | 41 tokens/s | 37 tokens/s |
| `cpu-8` | 8 cores, 8Gi | 4 at once, 132 tokens in | 1.2 s | 17 tokens/s | 60 tokens/s |
| `cpu-8` | 8 cores, 8Gi | 1 at once, 825 tokens in | 1.9 s | 39 tokens/s | 25 tokens/s |
| `cpu-8` | 8 cores, 8Gi | 4 at once, 825 tokens in | 7.7 s | 16 tokens/s | 33 tokens/s |

Measured on AMD EPYC 7763 (AVX2) with llama.cpp b13880 on 2027-01-02. Another processor is faster or slower.

## Use it

Install the app in a project that an administrator has approved for models. Once the model answers, the model gateway offers it, and a key of the gateway calls it. The app's ConfigMap `<release>-connection` holds its name and its address inside the cluster.

To change a setting, put it under `llama-cpp.overrides`, as in `contextLength: 4096`. That is no longer what was tested.
