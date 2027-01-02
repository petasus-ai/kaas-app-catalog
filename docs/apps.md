# Helm apps

The Helm charts of the App Catalog, by their category in the App Store. Made by `make apps`
from `charts/` and `catalog/`; do not edit it.

**App version** is the version of the software. **License** covers what the chart installs; the
charts of our own are Apache-2.0. The stack templates have [guides](stacks/README.md).

An operator is for the whole cluster, so installing one needs the `cluster-admin` role. An app that
uses an operator needs the operator there first, and the `admin` role in its project.

## AI Models

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `a.x-4.0-light` | A.X-4.0-Light is a small language model for Korean from SK Telecom. Needs a GPU. | `minimal` | 0.1.10 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `bge-m3` | bge-m3, a model that makes vectors of texts, for the search of documents in many languages. | `minimal` | 0.1.4 | 0.36.0 | model MIT; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms; llama.cpp MIT |
| `deepseek-v4-pro` | DeepSeek-V4-Pro, a very large language model for the hardest reasoning and code. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model MIT; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `deepseek-v4.1-flash` | DeepSeek-V4.1-Flash, a very large language model for reasoning, code and agents. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model MIT; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `devstral-small-2-24b` | Devstral-Small-2-24B, a language model for agents that read and change code. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `embeddinggemma-2` | embeddinggemma-2, a small model that makes vectors of texts, for the search of long documents. | `minimal` | 0.1.4 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms; llama.cpp MIT |
| `gemma-4-12b-it` | gemma-4-12B-it, a language model for chats, tools and reasoning that needs little of a GPU. Needs a GPU. | `minimal` | 0.1.4 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `gemma-4-31b-it` | gemma-4-31B-it, a language model for chats, tools and reasoning in many languages. Needs a GPU. | `minimal` | 0.1.4 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `gemma-4-e2b-it` | gemma-4-E2B-it, a small language model for short chats, summaries and rewriting, which runs on CPUs without a GPU. | `minimal` | 1.0.2 | b13880 | model Apache-2.0; llama.cpp MIT |
| `glm-5.3-flash` | GLM-5.3-Flash, a large language model for code, tools and agents. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model MIT; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `gpt-oss-120b` | gpt-oss-120b is an open language model from OpenAI for work that needs reasoning and tools. Needs a GPU. | `minimal` | 0.1.10 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `gpt-oss-20b` | gpt-oss-20b, OpenAI's small open language model for work that needs reasoning and tools. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `gpt-oss-safeguard-20b` | gpt-oss-safeguard-20b is a guardrail model that checks questions and answers against rules that a company writes. Needs a GPU. | `minimal` | 0.1.9 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `granite-4.2-8b` | granite-4.2-8b, IBM's small language model for the documents of a company, tools and reasoning. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `inkling-2-mini` | Inkling-2-Mini, a language model for reasoning over long texts that needs little of a GPU. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `inkling-2-small` | Inkling-2-Small, a large language model for reasoning over expert work and long texts. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `k-exaone-2.0` | K-EXAONE-2.0, LG AI Research's very large language model for reasoning in Korean and nine other languages. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `kanana-1.5-8b` | kanana-1.5-8b, Kakao's small language model for Korean and English. Needs a GPU. | `minimal` | 0.1.4 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `midm-2.0-base` | Midm-2.0-Base, KT's language model for chats and documents in Korean. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model MIT; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `minicpm5-15b-a2.5b` | MiniCPM5-15B-A2.5B, a light language model for chats and tools, in English and Chinese. Needs a GPU. | `minimal` | 0.1.5 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `mistral-small-4-119b` | Mistral-Small-4-119B, a language model for chats, tools and reasoning in many languages. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `muse-glimmer-1.5-30b` | Muse-Glimmer-1.5-30B, a language model for long documents, tools and agents. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `phi-4` | phi-4, Microsoft's language model for mathematics and logic, in English. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model MIT; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `qwen3-coder-next` | Qwen3-Coder-Next, a language model for writing code and for agents that work on a repository. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `qwen3-embedding-0.6b` | Qwen3-Embedding-0.6B is an embedding model that turns text into vectors for document search. | `minimal` | 0.1.11 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms; llama.cpp MIT |
| `qwen3-embedding-8b` | Qwen3-Embedding-8B, a large model that makes vectors of texts, for a search of documents that has to be exact. Needs a GPU. | `minimal` | 0.1.3 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `qwen3.5-9b` | Qwen3.5-9B is a small language model for everyday chats, tool use, and reasoning. Needs a GPU. | `minimal` | 0.1.11 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `qwen3.8-27b` | Qwen3.8-27B is a language model for chats, tool use, and reasoning in many languages. Needs a GPU. | `minimal` | 0.1.11 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `qwen3guard-gen-4b` | Qwen3Guard-Gen-4B is a guardrail safety model that detects harmful content and jailbreak attempts in questions and answers. Needs a GPU. | `minimal` | 0.1.9 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `qwen4-35b-a3b` | Qwen4-35B-A3B is a language model for chats and for agents that use tools in tasks of many steps. Needs a GPU. | `minimal` | 0.1.4 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |

## AI/ML

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `clearml` | ClearML keeps track of machine learning work: experiments, models, datasets, reports, and queues. | `standard` | 1.1.1 | 2.6.0 | ClearML Server SSPL-1.0: who offers ClearML itself as a service has to publish the source of that service; OpenSearch Apache-2.0; Percona Server for MongoDB SSPL-1.0; Valkey BSD-3-Clause; nginx BSD-2-Clause; redis_exporter MIT |
| `comfyui` | ComfyUI is a web app that generates images, video, and sound with diffusion models from workflows that you draw as graphs. Needs a GPU. | `full` | 1.0.1 | 0.50.0 | GPL-3.0-only; PyTorch's image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `dify` | Dify is a platform for building AI applications, such as chatbots, agents, workflows, and knowledge bases that answer from your documents (RAG). | `standard` | 1.1.1 | 1.21.1 | Dify Open Source License (Apache-2.0 with conditions): no multi-tenant service without Dify's written consent, one workspace being one tenant, and its logo and copyright notice may not be removed; plugin daemon and sandbox Apache-2.0; Squid GPL-2.0-or-later; nginx BSD-2-Clause; PostgreSQL License; Valkey BSD-3-Clause; Qdrant Apache-2.0; postgres_exporter Apache-2.0; redis_exporter MIT |
| `dynamo` | NVIDIA Dynamo serves large language models on many GPUs. Needs a GPU. | `standard` | 1.0.2 | 1.8.0 | Apache-2.0; its images, under the NVIDIA Software License Agreement |
| `dynamo-model` | This app serves one language model with NVIDIA Dynamo on one or more GPUs. Needs a GPU. | `standard` | 1.6.2 | 1.8.0 | Apache-2.0; its image, under the NVIDIA Software License Agreement |
| `feast-feature-server` | Feast is a feature store: it stores the values that a model needs to know about each customer or product, and provides the same values for training and, over HTTP, for live predictions. | `full` | 1.1.1 | 0.69.0 | Feast Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `flyte-binary` | Flyte 2 runs workflows that are written in Python. | `full` | 1.1.1 | 2.0.60 | Apache-2.0, PostgreSQL; postgres_exporter Apache-2.0 |
| `grove` | Grove runs AI models that consist of several kinds of pods as one unit: it starts, scales, and schedules the pods together. Needs a GPU. | `standard` | 1.0.1 | 0.2.1-beta1 | Apache-2.0 |
| `jupyterhub` | JupyterHub provides notebook servers for many users: each user signs in and gets their own JupyterLab with a volume. | `standard` | 1.0.2 | 5.5.5 | BSD-3-Clause; MLflow Apache-2.0 |
| `kagent` | kagent runs AI agents that help you operate a Kubernetes cluster. | `full` | 1.1.2 | 0.10.8 | kagent Apache-2.0; PostgreSQL License; postgres_exporter Apache-2.0 |
| `kagent-crds` | This app installs the CRDs of kagent, such as Agent, ModelConfig, RemoteMCPServer, and MCPServer. | `full` | 1.0.2 | 0.10.8 | Apache-2.0 |
| `kai-scheduler` | KAI Scheduler is the NVIDIA scheduler for AI workloads. Needs a GPU. | `standard` | 1.2.1 | 0.22.0 | Apache-2.0 |
| `kserve-crd` | This app installs the CRDs of KServe, which serves machine learning models that you define as Kubernetes resources (InferenceService). | `standard` | 1.0.1 | 0.21.0 | Apache-2.0 |
| `kserve-resources` | KServe serves machine learning models that you define as Kubernetes resources (InferenceService); this app installs its controller. | `standard` | 1.0.1 | 0.21.0 | Apache-2.0 |
| `kubeai` | KubeAI serves AI models that you define as Kubernetes resources (Model). Needs a GPU. | `full` | 1.1.1 | 0.25.1 | Apache-2.0; vLLM's image Apache-2.0, those of Ollama and llama.cpp MIT, and in all three NVIDIA's CUDA libraries, under NVIDIA's terms |
| `kubeflow-trainer` | Kubeflow Trainer is an operator that runs distributed training jobs (TrainJob) with PyTorch and other frameworks. | `standard` | 1.1.1 | 2.4.0 | Apache-2.0, BSD-3-Clause, NVIDIA CUDA EULA |
| `kuberay-operator` | KubeRay is an operator that runs Ray clusters, jobs, and services (RayCluster, RayJob, RayService). | `standard` | 1.0.1 | 1.8.0 | Apache-2.0 |
| `kueue` | Kueue is a job queue that starts a job when the cluster has enough quota for it, and holds the job back until then. | `standard` | 1.1.1 | 0.21.2 | Apache-2.0 |
| `label-studio` | Label Studio is a tool with which people label images, text, audio, video, and model answers for training and evaluation. | `standard` | 1.1.1 | 1.23.2 | Apache-2.0; PostgreSQL License; postgres_exporter Apache-2.0 |
| `langflow-ide` | Langflow is a browser-based editor for agents and other language model workflows (flows), and it serves each flow as an API and an MCP server. | `full` | 1.1.1 | 1.14.1 | Langflow MIT; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `langfuse` | Langfuse records and measures the activity of LLM applications, including traces, costs, prompts, and evaluations. | `standard` | 1.3.1 | 4.106.0 | MIT, but for the images' enterprise directories, under a license of their own; ClickHouse and SeaweedFS Apache-2.0, PostgreSQL License, Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `librechat` | LibreChat is a chat page for language models from one or more providers, with agents, tools (MCP), and user accounts. | `full` | 1.0.1 | 0.8.9 | LibreChat MIT; Percona Server for MongoDB SSPL-1.0 |
| `litellm` | LiteLLM is a gateway that provides one OpenAI-compatible API for many language models, with API keys, limits, and usage records. | `minimal` | 1.4.10 | 1.115.1 | MIT |
| `llama-cpp` | llama.cpp serves one small chat model or embedding model on CPUs only, through an OpenAI-compatible API inside the cluster. | `minimal` | 1.0.1 | b13880 | MIT |
| `llm-d` | llm-d serves one language model on several vLLM servers behind one OpenAI-compatible API that requires a key. Needs a GPU. | `full` | 1.2.1 | 1.1.0 | Apache-2.0; vLLM's image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `lmcache` | LMCache provides AI storage: it stores the results that language models have computed for long inputs on a shared volume, so that no GPU has to compute them again. Needs a GPU. | `standard` | 1.1.2 | 0.5.8 | Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `mlflow` | MLflow is a tracking server for machine learning and LLM development that stores runs, metrics, traces, models, and their files. | `standard` | 1.0.1 | 3.19.0 | Apache-2.0 |
| `ollama` | Ollama runs language models and embedding models inside the cluster, on CPUs only or on GPUs. | `standard` | 1.0.2 | 0.40.26 | MIT; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `onyx` | Onyx Community Edition is a web page on which people ask questions that a language model answers from their organization's documents. | `full` | 1.1.1 | 6.0.3 | Onyx MIT, and the Onyx Enterprise License for its directories ee, which are off but for a few helpers of its pages; OpenSearch Apache-2.0; nginx BSD-2-Clause; PostgreSQL License; Valkey BSD-3-Clause; SeaweedFS Apache-2.0; postgres_exporter Apache-2.0; redis_exporter MIT |
| `open-webui` | Open WebUI is a chat page for language models behind an OpenAI-compatible API, with user accounts, chat history, and documents. | `minimal` | 1.0.1 | 0.14.3 | Open WebUI License: its name and logo may not be changed where more than 50 people use it in 30 days |
| `ragflow` | RAGFlow is a web page and an API that answer questions from your documents with a language model and cite the sources. | `standard` | 1.1.1 | 1.1.0 | RAGFlow Apache-2.0; OpenSearch Apache-2.0; NATS Apache-2.0; MariaDB GPL-2.0-only; Valkey BSD-3-Clause; SeaweedFS Apache-2.0; redis_exporter MIT; mysqld_exporter Apache-2.0 |
| `ray-cluster` | Ray is a framework for distributed Python and AI workloads; this app creates a Ray cluster with a head and a group of workers. | `standard` | 1.1.1 | 2.61.0 | Apache-2.0, NVIDIA CUDA EULA |
| `skypilot` | SkyPilot is a server that starts training jobs, development machines, and model servers for a team, in this cluster and in the clouds for which you provide keys. | `full` | 1.0.1 | 0.15.0 | Apache-2.0, but for the command line tools of clouds in the image, under their owners' terms |
| `slurm` | Slurm is a workload manager for HPC clusters. | `standard` | 1.1.1 | 26.05.6 | GPL-2.0-or-later, Apache-2.0 |
| `slurm-operator` | Slinky Slurm Operator runs Slurm clusters on Kubernetes. | `standard` | 1.0.1 | 1.3.1 | Apache-2.0 |
| `tei` | Text Embeddings Inference (TEI) from Hugging Face serves one embedding or reranking model, on CPUs only or on a GPU. | `standard` | 1.1.1 | 1.10.1 | Apache-2.0; the images hold Intel's MKL or NVIDIA's CUDA libraries, under Intel's and NVIDIA's terms |
| `vllm` | vLLM serves one language model on GPUs through an OpenAI-compatible API inside the cluster. Needs a GPU. | `minimal` | 1.9.3 | 0.36.0 | Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `volcano` | Volcano is a batch scheduler for training jobs and other jobs whose pods must start together. | `full` | 1.1.1 | 1.16.1 | Apache-2.0 |
| `whisper` | Whisper, a family of speech recognition models from OpenAI, turns speech into text; this app serves the models with the Speaches server and faster-whisper. | `standard` | 1.1.1 | 0.8.3 | MIT; the images hold FFmpeg and phonemizer-fork, under the GPL, and the one for GPUs NVIDIA's CUDA libraries, under NVIDIA's terms |

## Big Data

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `airflow` | Apache Airflow 3 is a platform for writing, scheduling, and monitoring workflows in Python. | `standard` | 1.1.1 | 3.4.1 | Airflow Apache-2.0; PostgreSQL License; postgres_exporter Apache-2.0 |
| `argo-events` | Argo Events starts workflows and other actions on Kubernetes when an event occurs, such as a webhook call, a message, a new file in S3 storage, or a scheduled time. | `standard` | 1.0.2 | 1.9.14 | Apache-2.0 |
| `argo-workflows` | Argo Workflows runs container-based workflows on Kubernetes and includes a web UI. | `standard` | 1.0.1 | 4.1.8 | Apache-2.0 |
| `dagster` | Dagster is a data orchestrator for Python. | `standard` | 1.1.1 | 1.13.35 | Dagster Apache-2.0; PostgreSQL PostgreSQL License; BusyBox GPL-2.0; postgres_exporter Apache-2.0 |
| `datahub` | DataHub is a catalog of an organization's data. | `full` | 1.1.1 | 1.10.0 | DataHub, OpenSearch and Kafka Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `debezium-operator` | Debezium Operator runs Debezium Server instances, which capture every change in a database and send it to another system. | `full` | 1.0.1 | 3.8.0 | Apache-2.0 |
| `flink-operator` | The Apache Flink Kubernetes Operator runs Flink stream processing jobs and clusters as Kubernetes resources. | `standard` | 1.0.1 | 1.16.1 | Apache-2.0 |
| `kestra` | Kestra runs workflows that are written in YAML, on a schedule or when an event occurs. | `full` | 1.1.1 | 2.1.2 | Kestra Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `metabase` | Metabase is a web page on which people query databases and share the results as charts and dashboards. | `standard` | 1.1.1 | 0.66.3 | Metabase AGPL-3.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `polaris` | Apache Polaris is a catalog for Apache Iceberg tables, with users and roles, that engines such as Trino and Spark can share. | `standard` | 1.1.1 | 1.10.0 | Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `prefect-server` | Prefect Server schedules and monitors workflows that are written in Python, and includes a web page. | `full` | 1.1.1 | 3.9.9 | Prefect Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `prefect-worker` | The Prefect worker for Kubernetes takes workflow runs from a work pool in Prefect Server and starts each run as a Job in its project. | `full` | 1.0.1 | 3.9.9 | Apache-2.0 |
| `redash` | Redash is a web page for writing queries for many kinds of databases and sharing the results as charts, dashboards, and alerts. | `full` | 1.1.1 | 26.9.0 | Redash BSD-2-Clause, its image with the drivers msodbcsql18 (Microsoft Software License Terms) and Simba Spark ODBC (Databricks' driver license, for Databricks alone); PostgreSQL PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `spark-operator` | Kubeflow Spark Operator runs Apache Spark jobs that you define as Kubernetes resources (SparkApplication), once or on a schedule. | `standard` | 1.0.1 | 2.6.1 | Apache-2.0 |
| `superset` | Apache Superset is a web page for exploring data in SQL databases and creating charts and dashboards from it. | `standard` | 1.1.1 | 6.1.0 | Superset Apache-2.0; PostgreSQL PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `trino` | Trino is an engine that runs SQL queries on many data sources, such as Iceberg tables, PostgreSQL, and Kafka. | `standard` | 1.0.2 | 484 | Apache-2.0 |

## CI/CD

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `argo-rollouts` | Argo Rollouts releases a new version of an application step by step, either as a canary release, which gives the new version to some of the users first, or as a blue-green release. | `full` | 1.0.1 | 1.11.0 | Apache-2.0 |
| `backstage` | Backstage is a developer portal with a catalog of your software and its owners, which it reads from files in your repositories, and with templates that start new projects. | `standard` | 1.1.1 | 1.55.2 | Apache-2.0; PostgreSQL License; postgres_exporter Apache-2.0 |
| `chaos-mesh` | Chaos Mesh injects faults on purpose so that you can see how an application handles them. | `full` | 1.0.1 | 2.8.10 | Apache-2.0 |
| `coder` | Coder is a server that provides developers with development environments in the cluster (Coder workspaces), which it creates from Terraform templates. | `standard` | 1.1.1 | 2.40.4 | AGPL-3.0, but for the image's enterprise directory, under the Coder Enterprise License, and Terraform, under the Business Source License 1.1; PostgreSQL License; postgres_exporter Apache-2.0 |
| `gha-runner-scale-set` | This app provides self-hosted GitHub Actions runners for a repository, an organization, or an enterprise. | `full` | 1.0.1 | 0.15.1 | Chart Apache-2.0; GitHub Actions runner MIT; Docker Apache-2.0 |
| `gha-runner-scale-set-controller` | Actions Runner Controller (ARC) is the GitHub controller for self-hosted GitHub Actions runners. | `full` | 1.0.1 | 0.15.1 | Apache-2.0 |
| `gitea` | Gitea is a Git server with a web UI. | `minimal` | 1.0.1 | 1.27.0 | MIT |
| `gitea-actions` | The Gitea Actions runner runs the workflows of the repositories on a Gitea server, with each job in a pod of its own. | `standard` | 1.0.1 | 6.2.1 | MIT |
| `gitlab` | GitLab Community Edition provides Git repositories with merge requests, issues, pipelines, and registries for container images and packages. | `full` | 1.1.1 | 19.7.0 | MIT; PostgreSQL License, Valkey BSD-3-Clause, SeaweedFS Apache-2.0; postgres_exporter Apache-2.0; redis_exporter MIT |
| `gitlab-runner` | GitLab Runner runs the jobs of GitLab pipelines, with each job in a pod of its own in the app's project. | `full` | 1.0.1 | 19.7.0 | MIT |
| `jenkins` | Jenkins is an automation server that builds, tests, and deploys software. | `standard` | 1.0.2 | 2.580.3 | MIT |
| `k6-operator` | The k6 operator runs Grafana k6 load tests inside the cluster. | `full` | 1.0.1 | 1.8.0 | k6 operator Apache-2.0; k6, which the tests run, AGPL-3.0-only |
| `selenium-grid` | Selenium Grid runs browser tests on many browsers at the same time. | `full` | 1.0.1 | 4.55.0 | Selenium Apache-2.0; Chromium BSD-3-Clause and others; Firefox MPL-2.0 |
| `sonarqube` | SonarQube Community Build is a server that checks source code for bugs, vulnerabilities, and maintainability problems. | `standard` | 1.1.1 | 26.12.0.136340 | LGPL-3.0, but for the image's code analyzers, under the Sonar Source-Available License v1.0, and Elasticsearch, under the Elastic License 2.0; PostgreSQL License; postgres_exporter Apache-2.0 |

## CMS

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `wordpress` | WordPress is a content management system for websites and blogs. | `minimal` | 1.0.2 | 7.2.0 | WordPress GPL-2.0-or-later, PHP License; nginx BSD-2-Clause |

## Collaboration

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `collabora-online` | Collabora Online Development Edition (CODE) is a browser-based office suite for text documents, spreadsheets, and presentations. | `standard` | 1.0.2 | 26.04.7.1.1 | MPL-2.0 |
| `erpnext` | ERPNext is business management software for accounting, sales, purchasing, inventory, manufacturing, projects, and more, built on the Frappe framework. | `standard` | 1.1.1 | 16.64.1 | ERPNext GPL-3.0; Frappe MIT; MariaDB GPL-2.0; Valkey BSD-3-Clause; redis_exporter MIT; mysqld_exporter Apache-2.0 |
| `jitsi-meet` | Jitsi Meet provides video meetings in the browser. | `standard` | 1.0.2 | stable-11653 | Jitsi Apache-2.0; Prosody MIT |
| `mattermost` | Mattermost Team Edition is a team chat server with channels, threads, and file sharing. | `standard` | 1.1.1 | 12.2.1 | Mattermost Team Edition MIT (source AGPL-3.0), some plugins Mattermost Source Available License; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `nextcloud` | Nextcloud is a platform for a team's files, calendars, and contacts, which people use in the browser, on phones, and as a folder on the desktop. | `standard` | 1.1.2 | 35.0.4 | Nextcloud and its app richdocuments AGPL-3.0-or-later, PHP License; nginx BSD-2-Clause; PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `openproject` | OpenProject Community Edition is project management software with work packages, Gantt charts, and boards. | `standard` | 1.1.1 | 18.0.3 | OpenProject GPL-3.0; memcached BSD-3-Clause; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `wikijs` | Wiki.js is a wiki with a visual editor and a Markdown editor. | `standard` | 1.1.1 | 3.13.0 | Wiki.js AGPL-3.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `zammad` | Zammad is a help desk system that turns customer emails, calls, chats, and messages into tickets that a team answers. | `standard` | 1.1.1 | 7.3.1 | Zammad AGPL-3.0; PostgreSQL PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |

## Database & Cache

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `chromadb` | Chroma is a vector database for semantic search and RAG that Python and JavaScript programs can use with a few lines of code. | `full` | 1.0.1 | 1.5.9 | Chroma Apache-2.0; nginx BSD-2-Clause |
| `clickhouse` | ClickHouse is a column-oriented database for fast queries over large numbers of rows. | `standard` | 1.1.1 | 26.8.79.8 | Apache-2.0 |
| `clickhouse-cluster` | ClickHouse is a column-oriented database for fast queries over large numbers of rows, here installed as a cluster. | `standard` | 1.0.1 | 26.8.79.8 | Apache-2.0 |
| `clickhouse-operator` | The Altinity operator for ClickHouse creates and manages ClickHouse clusters with shards and replicas from ClickHouseInstallation resources. | `standard` | 1.0.2 | 0.28.1 | Apache-2.0 |
| `cloudnative-pg` | CloudNativePG is an operator that runs PostgreSQL clusters with replicas, automatic failover, and backups to S3 storage. | `standard` | 1.0.1 | 1.31.0 | Apache-2.0 |
| `influxdb3-core` | InfluxDB 3 Core is a time series database for metrics, sensor data, and similar data, with support for SQL and InfluxQL. | `standard` | 1.0.3 | 3.12.4 | MIT OR Apache-2.0 |
| `k8ssandra-operator` | K8ssandra Operator runs Apache Cassandra clusters, with repairs by Reaper and backups by Medusa. | `full` | 1.0.1 | 1.35.0 | Apache-2.0 |
| `kube-starrocks` | The StarRocks operator runs StarRocks, an analytical database for queries over billions of rows. | `full` | 1.0.1 | 1.11.8 | Apache-2.0 |
| `mariadb` | MariaDB is a relational database that is compatible with the MySQL protocol. | `minimal` | 1.2.1 | 11.8.10 | GPL-2.0; mysqld_exporter Apache-2.0 |
| `mariadb-cluster` | This app creates a MariaDB cluster of three nodes that hold the same data (Galera), with automatic failover. | `standard` | 1.1.1 | 11.8.10 | GPL-2.0; mysqld_exporter Apache-2.0 |
| `mariadb-operator` | mariadb-operator is an operator that runs MariaDB clusters with automatic failover and recovery. | `standard` | 1.0.2 | 26.10.2 | MIT |
| `meilisearch` | Meilisearch is a typo-tolerant search engine for websites and applications. | `full` | 1.0.2 | 1.60.2 | MIT |
| `milvus-operator` | Milvus Operator runs Milvus, a vector database for very large collections. | `standard` | 1.0.2 | 1.3.15 | Apache-2.0 |
| `mongodb-cluster` | This app creates a MongoDB document database as a replica set of three members with automatic failover. | `standard` | 1.1.1 | 8.3.17 | SSPL-1.0, Apache-2.0 |
| `mongodb-operator` | Percona Operator for MongoDB runs MongoDB clusters, such as those that the app mongodb-cluster creates, in all projects. | `standard` | 1.0.2 | 1.24.0 | Apache-2.0 |
| `mysql-cluster` | This app creates a MySQL InnoDB Cluster of three nodes with automatic failover behind MySQL Router. | `standard` | 1.1.1 | 9.7.4.1 | GPL-2.0; the operator beside it UPL-1.0; mysqld_exporter Apache-2.0 |
| `mysql-operator` | MySQL Operator, which is developed by Oracle, runs MySQL clusters with automatic failover and recovery. | `standard` | 1.0.1 | 26.10.0-2.3.2 | UPL-1.0; MySQL Shell, which it runs in, GPL-2.0 |
| `neo4j` | Neo4j Community Edition is a graph database that you query with Cypher. | `full` | 1.0.1 | 2026.11.0 | GPL-3.0; Neo4j Browser in the image, off by default, has a license of its own |
| `opensearch-cluster` | OpenSearch is a search and analytics engine, here installed as a cluster of three nodes with the web UI OpenSearch Dashboards. | `standard` | 1.2.1 | 3.10.1 | Apache-2.0 |
| `opensearch-operator` | OpenSearch Kubernetes Operator runs OpenSearch clusters, such as those that the app opensearch-cluster creates, in all projects. | `standard` | 1.0.2 | 3.0.0 | Apache-2.0 |
| `pgadmin` | pgAdmin is a web page for working with PostgreSQL databases, where you can view tables, run queries, and make backups. | `standard` | 1.0.2 | 9.20 | PostgreSQL License |
| `postgresql` | PostgreSQL is a relational database, here installed as one replica from the official image. | `minimal` | 1.1.1 | 18 | PostgreSQL License; postgres_exporter Apache-2.0 |
| `postgresql-cluster` | This app creates a PostgreSQL cluster of three nodes with automatic failover. | `standard` | 1.1.3 | 18.7 | PostgreSQL License; postgres_exporter Apache-2.0 |
| `qdrant` | Qdrant is a vector database for semantic search and RAG. | `standard` | 1.0.2 | 1.21.0 | Apache-2.0 |
| `questdb` | QuestDB is a time series database for metrics, market data, and similar data, with SQL support and a web console. | `full` | 1.0.1 | 10.4.0 | Apache-2.0 |
| `valkey` | Valkey is a key-value store that is compatible with the Redis protocol. | `minimal` | 1.1.1 | 9.2.2 | BSD-3-Clause; redis_exporter MIT |
| `valkey-cluster` | Valkey is a key-value store that is compatible with the Redis protocol, here installed on three servers with automatic failover. | `standard` | 1.0.2 | 9.2.2 | BSD-3-Clause; HAProxy GPL-2.0-or-later; redis_exporter MIT |
| `weaviate` | Weaviate is a vector database for semantic search, hybrid search, and RAG. | `full` | 1.0.1 | 1.41.3 | BSD-3-Clause; the image also holds enterprise code of the Weaviate License (the directory wl), which is off without a license key |
| `yugabyte` | YugabyteDB is a distributed SQL database that applications use like PostgreSQL. | `full` | 1.0.1 | 2026.1.3.3 | Apache-2.0 |

## Message Queueing

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `kafka-cluster` | Apache Kafka is an event streaming platform, here installed as a cluster of three nodes that loses no data when one node fails. | `standard` | 1.0.1 | 4.4.0 | Apache-2.0 |
| `kafka-ui` | Kafbat UI is a web page for viewing Apache Kafka clusters, including their topics, messages, consumer groups, and settings. | `standard` | 1.1.1 | 1.5.1 | Apache-2.0 |
| `nats` | NATS is a messaging system for applications, with JetStream, which stores messages on a volume. | `standard` | 1.0.2 | 2.15.4 | Apache-2.0 |
| `pulsar` | Apache Pulsar is a messaging and streaming platform. | `full` | 1.0.1 | 5.0.2 | Apache-2.0 |
| `rabbitmq-cluster` | RabbitMQ is a message broker, here installed as a cluster of three nodes that keeps its queues when one node fails. | `standard` | 1.0.1 | 4.4.2 | MPL-2.0 |
| `rabbitmq-operator` | RabbitMQ Cluster Operator runs clusters of the message broker RabbitMQ in all projects. | `standard` | 1.0.2 | 2.23.3 | MPL-2.0 |
| `strimzi-kafka-operator` | Strimzi is an operator that runs Apache Kafka clusters and manages their topics and users as Kubernetes resources. | `standard` | 1.0.1 | 1.4.0 | Apache-2.0 |

## Monitoring & Logging

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `grafana` | Grafana is a web UI for dashboards and for exploring metrics, logs, and traces. | `standard` | 1.0.3 | 13.4.1 | AGPL-3.0-only |
| `opencost` | OpenCost shows the cost of the projects, workloads, and containers in the cluster, based on the CPU, memory, GPUs, and storage that they request and use. | `full` | 1.0.1 | 1.122.0 | Apache-2.0 |
| `opentelemetry-collector` | OpenTelemetry Collector receives traces, metrics, and logs over OTLP and forwards them to the destinations that you set, such as the app tempo. | `standard` | 1.0.1 | 0.167.0 | Apache-2.0 |
| `signoz` | SigNoz Community Edition collects the traces, metrics, and logs that your apps send with OpenTelemetry, and provides dashboards and alerts. | `full` | 1.1.1 | 0.157.2 | SigNoz community edition MIT; SigNoz OpenTelemetry Collector AGPL-3.0; ClickHouse Apache-2.0 |
| `tempo` | Grafana Tempo is a trace store that receives traces over OTLP and lets you search them in Grafana. | `standard` | 1.0.2 | 3.1.2 | AGPL-3.0-only |
| `uptime-kuma` | Uptime Kuma monitors websites, ports, and other services, sends a notification when one is down, and provides status pages. | `standard` | 1.0.2 | 2.5.13 | MIT |
| `zabbix` | Zabbix monitors servers, network devices, applications, and services through agents, SNMP, and HTTP, and sends alerts. | `standard` | 1.1.1 | 8.0.1 | Zabbix AGPL-3.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |

## Platform

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `keda` | KEDA scales Kubernetes workloads based on events, such as the length of a queue, the result of a query, or the time of day, and can scale them to zero. | `standard` | 1.0.1 | 2.21.2 | Apache-2.0 |
| `knative-operator` | Knative Operator installs and upgrades Knative Serving, which runs services that scale with the number of requests and can scale to zero, and Knative Eventing, which passes events between services. | `full` | 1.1.1 | 1.24.2 | Apache-2.0 |
| `knative-serving` | Knative Serving runs containers as services that scale with the number of requests, and scales them to zero when there are none. | `full` | 1.1.1 | 1.24.0 | Apache-2.0 |
| `kong` | Kong Gateway is an API gateway, here installed as the open source edition with Kong Ingress Controller. | `full` | 1.0.1 | 3.9.5 | Apache-2.0 |
| `netbox` | NetBox is a source of record for networks and data centers that documents IP addresses, racks, devices, cables, circuits, and virtual machines. | `standard` | 1.1.1 | 4.7.8 | NetBox Apache-2.0; PostgreSQL PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `temporal` | Temporal is a server for workflows that are written as code and that continue from where they stopped after a failure. | `standard` | 1.1.1 | 1.33.0 | Temporal MIT; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |

## Security

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `dependency-track` | OWASP Dependency-Track stores the software bills of materials (SBOMs, in CycloneDX format) of your software projects and shows which of their components have known vulnerabilities. | `full` | 1.1.1 | 5.2.3 | Dependency-Track Apache-2.0; curl curl; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `external-secrets` | External Secrets Operator copies secrets from an external store, such as OpenBao, Vault, or the secret manager of a cloud provider, into Kubernetes Secrets and keeps them up to date. | `standard` | 1.0.1 | 3.0.0 | Apache-2.0 |
| `falco` | Falco monitors the system calls of all containers and nodes in the cluster and reports activity that looks like an attack. | `full` | 1.0.1 | 0.45.2 | Apache-2.0 |
| `kyverno` | Kyverno is a policy engine that validates, changes, and generates Kubernetes resources according to rules that are also written as Kubernetes resources. | `standard` | 1.0.1 | 1.20.0 | Apache-2.0 |
| `kyverno-policies` | This app provides the Pod Security Standards as Kyverno policies, which report pods that violate the baseline level but do not block them. | `standard` | 1.0.1 | 1.20.0 | Apache-2.0 |
| `openbao` | OpenBao is a server that stores secrets, with a web UI; it is the open source fork of HashiCorp Vault. | `standard` | 1.0.2 | 2.7.4 | MPL-2.0 |
| `trivy-operator` | Trivy Operator scans the images that run in the cluster for known vulnerabilities and exposed secrets, and checks the settings of workloads and roles for risks. | `standard` | 1.0.1 | 0.37.0 | Apache-2.0 |

## Storage

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `juicefs-csi-driver` | JuiceFS CSI Driver provides volumes that many pods on all nodes can use at the same time. | `full` | 1.0.1 | 0.34.0 | Apache-2.0, but for the client of JuiceFS Enterprise Edition in the driver's image, under Juicedata's own terms, which runs only with a token of that edition |
| `object-storage` | This app provides S3 storage for another app: either SeaweedFS in the project, or a bucket in external S3 storage. | `standard` | 1.0.1 | 4.59 | Apache-2.0 |
| `seaweedfs` | SeaweedFS is an object store that is compatible with the S3 protocol. | `standard` | 1.1.1 | 4.59 | Apache-2.0 |
| `velero` | Velero backs up the Kubernetes objects and volumes of projects to an S3 bucket outside the cluster, and restores them. | `minimal` | 1.0.1 | 1.18.2 | Apache-2.0 |

## Web Server

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `web-app` | This app runs a web application that uses a database and a cache. | `minimal` | 1.0.3 | 1.5.0 | MIT; Bun links WebKit's JavaScriptCore, LGPL-2.0 |
