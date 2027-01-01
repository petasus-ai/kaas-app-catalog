# Helm apps

The Helm charts of the App Catalog, by their category in the App Store. Made by `make apps`
from `charts/` and `catalog/`; do not edit it.

**App version** is the version of the software. **License** covers what the chart installs; the
charts of our own are Apache-2.0. The stack templates have [guides](README.md).

An operator is for the whole cluster, so installing one needs the `cluster-admin` role. An app that
uses an operator needs the operator there first, and the `admin` role in its project.

## AI/ML

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `a.x-4.0-light` | A.X 4.0 Light, SK Telecom's small language model for Korean. Needs a GPU. | `minimal` | 0.1.2 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `clearml` | ClearML, which keeps the experiments, models, datasets, reports and queues of machine learning, on a web page and by its Python package, with its MongoDB, OpenSearch, Valkey and file server. | `standard` | 1.1.0 | 2.6.0 | ClearML Server SSPL-1.0: who offers ClearML itself as a service has to publish the source of that service; OpenSearch Apache-2.0; Percona Server for MongoDB SSPL-1.0; Valkey BSD-3-Clause; nginx BSD-2-Clause; redis_exporter MIT |
| `comfyui` | ComfyUI, a web app that makes images, video and sound with diffusion models, from workflows drawn as graphs, on one GPU. Needs a GPU. | `full` | 1.0.0 | 0.50.0 | GPL-3.0-only; PyTorch's image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `dify` | Dify, a platform to build AI applications: chatbots, agents, workflows and knowledge bases that answer from your documents (RAG). | `standard` | 1.1.0 | 1.21.1 | Dify Open Source License (Apache-2.0 with conditions): no multi-tenant service without Dify's written consent, one workspace being one tenant, and its logo and copyright notice may not be removed; plugin daemon and sandbox Apache-2.0; Squid GPL-2.0-or-later; nginx BSD-2-Clause; PostgreSQL License; Valkey BSD-3-Clause; Qdrant Apache-2.0; postgres_exporter Apache-2.0; redis_exporter MIT |
| `dynamo` | NVIDIA Dynamo, which serves large language models on many GPUs: it splits the work on a prompt from the answer's and sends each request to the best worker. Needs a GPU. | `standard` | 1.0.1 | 1.8.0 | Apache-2.0; its images, under the NVIDIA Software License Agreement |
| `dynamo-model` | One language model served by NVIDIA Dynamo on one GPU or more: a frontend with an OpenAI-compatible API that asks for a key, and vLLM workers, all of one kind, or of two: one that reads the prompts (prefill) and one that writes the answers (decode). Needs a GPU. | `standard` | 1.4.0 | 1.8.0 | Apache-2.0; its image, under the NVIDIA Software License Agreement |
| `feast-feature-server` | Feast, a feature store: it keeps what a model needs to know of each customer or product, and gives the same values to training and, by HTTP, to a model that answers. | `full` | 1.1.0 | 0.69.0 | Feast Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `flyte-binary` | Flyte 2, which runs workflows written in Python: each task is a function that becomes a pod with the CPUs, memory and GPUs it asks for, is tried again when it fails, and has its results kept in S3 and reused. | `full` | 1.1.0 | 2.0.60 | Apache-2.0, PostgreSQL; postgres_exporter Apache-2.0 |
| `gpt-oss-120b` | gpt-oss-120b, OpenAI's open language model for work that needs reasoning and tools. Needs a GPU. | `minimal` | 0.1.2 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `gpt-oss-safeguard-20b` | gpt-oss-safeguard-20b, the model of the guardrails that judges questions and answers by rules that a company writes. Needs a GPU. | `minimal` | 0.1.1 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `grove` | Grove, which runs AI models made of several kinds of pods as one unit: it starts, scales and schedules them together. Needs a GPU. | `standard` | 1.0.0 | 0.2.1-beta1 | Apache-2.0 |
| `jupyterhub` | JupyterHub, notebook servers for many users: each signs in and gets a JupyterLab of their own, with a volume. | `standard` | 1.0.1 | 5.5.5 | BSD-3-Clause; MLflow Apache-2.0 |
| `kagent` | kagent, agents of language models that look after a Kubernetes cluster, made and talked to on a page or as resources of the cluster, with a first one that answers questions about it. | `full` | 1.1.0 | 0.10.7 | kagent Apache-2.0; PostgreSQL License; postgres_exporter Apache-2.0 |
| `kagent-crds` | The kinds of resources that kagent adds to the cluster: Agent, ModelConfig, RemoteMCPServer, MCPServer and others. | `full` | 1.0.0 | 0.10.7 | Apache-2.0 |
| `kai-scheduler` | KAI Scheduler, NVIDIA's scheduler for AI work: queues that share a cluster's GPUs, and groups of pods that start together or not at all. Needs a GPU. | `standard` | 1.2.0 | 0.22.0 | Apache-2.0 |
| `kserve-crd` | The resource types of KServe, which serves machine learning models that you write as resources of the cluster (InferenceService). | `standard` | 1.0.0 | 0.21.0 | Apache-2.0 |
| `kserve-resources` | KServe's controller, which serves machine learning models that you write as resources of the cluster (InferenceService), in every project. | `standard` | 1.0.0 | 0.21.0 | Apache-2.0 |
| `kubeai` | KubeAI, which serves models that you write as resources of the cluster (Model): it downloads each one, starts vLLM, llama.cpp or Ollama for it, starts more or fewer servers as requests come, down to none, and gives all models one OpenAI-compatible API. Needs a GPU. | `full` | 1.1.0 | 0.25.1 | Apache-2.0; vLLM's image Apache-2.0, those of Ollama and llama.cpp MIT, and in all three NVIDIA's CUDA libraries, under NVIDIA's terms |
| `kubeflow-trainer` | Kubeflow Trainer, the operator that runs distributed training jobs (TrainJob) of PyTorch and other frameworks, with JobSet, which it runs them on. | `standard` | 1.1.0 | 2.4.0 | Apache-2.0, BSD-3-Clause, NVIDIA CUDA EULA |
| `kuberay-operator` | KubeRay, the operator that runs Ray clusters, jobs and services (RayCluster, RayJob, RayService). | `standard` | 1.0.0 | 1.8.0 | Apache-2.0 |
| `kueue` | Kueue, a queue for jobs: it starts a job once the cluster has the quota for it, and holds it back until then. | `standard` | 1.1.0 | 0.21.2 | Apache-2.0 |
| `label-studio` | Label Studio, where people label images, text, audio, video and model answers for training and evaluation. | `standard` | 1.1.0 | 1.23.2 | Apache-2.0; PostgreSQL License; postgres_exporter Apache-2.0 |
| `langflow-ide` | Langflow, an editor in the browser for agents and other flows of language models, which also serves each flow as an API and an MCP server, with its PostgreSQL. | `full` | 1.1.0 | 1.14.1 | Langflow MIT; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `langfuse` | Langfuse, which records and measures what LLM applications do: traces, costs, prompts and evaluations. | `standard` | 1.3.0 | 4.106.0 | MIT, but for the images' enterprise directories, under a license of their own; ClickHouse and SeaweedFS Apache-2.0, PostgreSQL License, Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `librechat` | LibreChat, a chat page for language models with agents, tools (MCP) and users, for one or many model providers side by side, with its MongoDB. | `full` | 1.0.0 | 0.8.9 | LibreChat MIT; Percona Server for MongoDB SSPL-1.0 |
| `litellm` | LiteLLM, a gateway that puts language models behind one OpenAI-compatible API with keys, limits and usage records. | `minimal` | 1.4.3 | 1.115.1 | MIT |
| `llm-d` | llm-d serving one language model on several vLLM servers, behind one OpenAI-compatible API that asks for a key: its router sends each request to the server that has the start of the prompt in its cache already, or the least work waiting. Needs a GPU. | `full` | 1.1.0 | 1.1.0 | Apache-2.0; vLLM's image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `lmcache` | LMCache keeps what language models have computed of long inputs on a shared volume, so that no GPU computes it twice (AI storage). Needs a GPU. | `standard` | 1.0.0 | 0.5.8 | Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `mlflow` | MLflow, a tracking server for machine learning and LLM work: runs, metrics, traces, models and their files. | `standard` | 1.0.0 | 3.19.0 | Apache-2.0 |
| `ollama` | Ollama, which runs language and embedding models inside the cluster, on processors alone or on GPUs. | `standard` | 1.0.1 | 0.40.26 | MIT; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `onyx` | Onyx, a page where people ask questions that a language model answers from their organization's documents, which it fetches from files, web pages, Google Drive, Slack, Confluence and many others; it has agents and web search too. | `full` | 1.1.0 | 6.0.3 | Onyx MIT, and the Onyx Enterprise License for its directories ee, which are off but for a few helpers of its pages; OpenSearch Apache-2.0; nginx BSD-2-Clause; PostgreSQL License; Valkey BSD-3-Clause; SeaweedFS Apache-2.0; postgres_exporter Apache-2.0; redis_exporter MIT |
| `open-webui` | Open WebUI, a chat page for language models behind an OpenAI-compatible API, with users, history and documents. | `minimal` | 1.0.0 | 0.14.3 | Open WebUI License: its name and logo may not be changed where more than 50 people use it in 30 days |
| `qwen3-embedding-0.6b` | Qwen3 Embedding 0.6B, a model that makes vectors of texts, for the search of documents. Needs a GPU. | `minimal` | 0.1.2 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `qwen3.5-9b` | Qwen3.5 9B, a small language model for everyday chats, tools and reasoning. Needs a GPU. | `minimal` | 0.1.2 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `qwen3.8-27b` | Qwen3.8 27B, a language model for chats, tools and reasoning in many languages. Needs a GPU. | `minimal` | 0.1.2 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `qwen3guard-gen-4b` | Qwen3Guard-Gen 4B, the safety model of the guardrails. Needs a GPU. | `minimal` | 0.1.1 | 0.36.0 | model Apache-2.0; vLLM Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `ragflow` | RAGFlow, a page and an API where people put documents, which it reads, cuts and indexes, and ask questions that a language model answers from them with the sources named; it has agents too. | `standard` | 1.1.0 | 1.1.0 | RAGFlow Apache-2.0; OpenSearch Apache-2.0; NATS Apache-2.0; MariaDB GPL-2.0-only; Valkey BSD-3-Clause; SeaweedFS Apache-2.0; redis_exporter MIT; mysqld_exporter Apache-2.0 |
| `ray-cluster` | A Ray cluster, for distributed Python and AI work, with a head and a group of workers. | `standard` | 1.1.0 | 2.61.0 | Apache-2.0, NVIDIA CUDA EULA |
| `skypilot` | SkyPilot's server, which starts training jobs, development machines and model servers for a team, on this cluster and on clouds whose keys you give it. | `full` | 1.0.0 | 0.15.0 | Apache-2.0, but for the command line tools of clouds in the image, under their owners' terms |
| `slurm` | Slurm, the workload manager of HPC clusters: a controller, a REST API, a login node and compute nodes, run by Slinky's operator. | `standard` | 1.1.0 | 26.05.6 | GPL-2.0-or-later, Apache-2.0 |
| `slurm-operator` | Slinky's operator, which runs Slurm clusters on Kubernetes. | `standard` | 1.0.0 | 1.3.1 | Apache-2.0 |
| `tei` | Text Embeddings Inference of Hugging Face, which serves one embedding or reranking model, on processors alone or on a GPU, behind an API that asks for a key. | `standard` | 1.0.0 | 1.10.1 | Apache-2.0; the images hold Intel's MKL or NVIDIA's CUDA libraries, under Intel's and NVIDIA's terms |
| `vllm` | vLLM serving one language model on GPUs, behind an OpenAI-compatible API inside the cluster. Needs a GPU. | `minimal` | 1.6.0 | 0.36.0 | Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `volcano` | Volcano, a batch scheduler for training and other jobs whose pods have to start together: gang scheduling, queues with shares of the cluster, and its own kinds Job and JobFlow. | `full` | 1.1.0 | 1.16.1 | Apache-2.0 |
| `whisper` | Speech to text with OpenAI's Whisper models, by the server Speaches and faster-whisper, on processors alone or on a GPU, behind an OpenAI-compatible API that asks for a key. | `standard` | 1.0.1 | 0.8.3 | MIT; the images hold FFmpeg and phonemizer-fork, under the GPL, and the one for GPUs NVIDIA's CUDA libraries, under NVIDIA's terms |

## Big Data

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `airflow` | Apache Airflow 3, a platform to write, schedule and watch workflows in Python, with a PostgreSQL of its own. | `standard` | 1.1.0 | 3.4.1 | Airflow Apache-2.0; PostgreSQL License; postgres_exporter Apache-2.0 |
| `argo-events` | Argo Events, which starts workflows and other things on Kubernetes when an event comes: a webhook, a message, a file in an S3 store, a time. | `standard` | 1.0.1 | 1.9.14 | Apache-2.0 |
| `argo-workflows` | Argo Workflows, which runs workflows of containers on Kubernetes, with its web UI and its CRDs. | `standard` | 1.0.0 | 4.1.8 | Apache-2.0 |
| `dagster` | Dagster, which builds data with Python: it keeps the graph of the tables, files and models that code makes, and makes them again by a schedule or an event, each run in a pod of its own, with a PostgreSQL of its own. | `standard` | 1.1.0 | 1.13.35 | Dagster Apache-2.0; PostgreSQL PostgreSQL License; BusyBox GPL-2.0; postgres_exporter Apache-2.0 |
| `datahub` | DataHub, a catalog of an organization's data: it reads which tables, dashboards and pipelines there are, shows where each one's data comes from, and who owns it, with a PostgreSQL, an OpenSearch and a Kafka of its own. | `full` | 1.1.0 | 1.10.0 | DataHub, OpenSearch and Kafka Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `debezium-operator` | Debezium Operator, which runs Debezium Server for a DebeziumServer resource: it reads each change of a database (PostgreSQL, MySQL, MariaDB, MongoDB, SQL Server, Oracle and others) from its log, and sends it to Kafka, another message broker, an HTTP address or another database. | `full` | 1.0.0 | 3.8.0 | Apache-2.0 |
| `flink-operator` | The Apache Flink Kubernetes Operator, which runs Flink stream processing jobs and clusters as Kubernetes resources. | `standard` | 1.0.0 | 1.16.1 | Apache-2.0 |
| `kestra` | Kestra, which runs workflows written in YAML by a schedule or an event, with its web page and its PostgreSQL. | `full` | 1.1.0 | 2.1.2 | Kestra Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `metabase` | Metabase, a web page to ask questions of databases and to share the answers as charts and dashboards. | `standard` | 1.1.0 | 0.66.3 | Metabase AGPL-3.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `polaris` | Apache Polaris, a catalog of Apache Iceberg tables with users and roles, which engines such as Trino and Spark share. | `standard` | 1.1.0 | 1.10.0 | Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `prefect-server` | Prefect Server, which schedules and watches workflows written in Python, with its web page. | `full` | 1.1.0 | 3.9.9 | Prefect Apache-2.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `prefect-worker` | Prefect's worker for Kubernetes, which takes the workflow runs of a work pool from a Prefect Server and starts each as a Job in its project. | `full` | 1.0.0 | 3.9.9 | Apache-2.0 |
| `redash` | Redash, a web page to write queries for many kinds of databases, and to share the results as charts, dashboards and alerts, with its PostgreSQL and Valkey. | `full` | 1.1.0 | 26.9.0 | Redash BSD-2-Clause, its image with the drivers msodbcsql18 (Microsoft Software License Terms) and Simba Spark ODBC (Databricks' driver license, for Databricks alone); PostgreSQL PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `spark-operator` | Kubeflow Spark Operator, which runs Apache Spark jobs that you write as resources of the cluster (SparkApplication), once or on a schedule, in every project. | `standard` | 1.0.0 | 2.6.1 | Apache-2.0 |
| `superset` | Apache Superset, a web page to explore the data of SQL databases and to make charts and dashboards of it, with its PostgreSQL and Valkey. | `standard` | 1.1.0 | 6.1.0 | Superset Apache-2.0; PostgreSQL PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `trino` | Trino, an engine that runs SQL over many data sources, such as Iceberg tables, PostgreSQL and Kafka, with one coordinator and as many workers as you set. | `standard` | 1.0.1 | 484 | Apache-2.0 |

## CI/CD

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `argo-rollouts` | Argo Rollouts, which brings a new version of an application to its users step by step: as a canary, which gets a part of them first, or blue-green. | `full` | 1.0.0 | 1.11.0 | Apache-2.0 |
| `backstage` | Backstage, a portal for developers: a catalog of your software and who owns it, read from files in your repositories, and templates that start new projects, with a PostgreSQL of its own or one you have. | `standard` | 1.1.0 | 1.55.2 | Apache-2.0; PostgreSQL License; postgres_exporter Apache-2.0 |
| `chaos-mesh` | Chaos Mesh, which breaks things on purpose to see what an application makes of it: it stops pods, slows, cuts or garbles their network, fills their CPU and memory, or makes their disks fail, once or on a schedule. | `full` | 1.0.0 | 2.8.10 | Apache-2.0 |
| `coder` | Coder, a server that gives developers workspaces in the cluster, made from Terraform templates, with a PostgreSQL of its own or one you have. | `standard` | 1.1.0 | 2.40.4 | AGPL-3.0, but for the image's enterprise directory, under the Coder Enterprise License, and Terraform, under the Business Source License 1.1; PostgreSQL License; postgres_exporter Apache-2.0 |
| `gha-runner-scale-set` | Self-hosted runners for GitHub Actions, for a repository, an organization or an enterprise: a pod for each job, as many as there are jobs up to a limit, and none when idle. | `full` | 1.0.0 | 0.15.1 | Chart Apache-2.0; GitHub Actions runner MIT; Docker Apache-2.0 |
| `gha-runner-scale-set-controller` | The controller of GitHub's self-hosted Actions runners (Actions Runner Controller), which starts a pod for each job of a workflow and deletes it after. | `full` | 1.0.0 | 0.15.1 | Apache-2.0 |
| `gitea` | Gitea, a Git server with a web UI, with one replica and an external PostgreSQL. | `minimal` | 1.0.0 | 1.27.0 | MIT |
| `gitea-actions` | Gitea's Actions runner, which runs the workflows of a Gitea server's repositories, each job in a pod of its own. | `standard` | 1.0.0 | 6.2.1 | MIT |
| `gitlab` | GitLab Community Edition: Git repositories with merge requests, issues, pipelines, and registries for images and packages, by GitLab's official chart. | `full` | 1.1.0 | 19.7.0 | MIT; PostgreSQL License, Valkey BSD-3-Clause, SeaweedFS Apache-2.0; postgres_exporter Apache-2.0; redis_exporter MIT |
| `gitlab-runner` | GitLab Runner, which runs the jobs of GitLab's pipelines, each in a pod of its own in the app's project, by GitLab's official chart. | `full` | 1.0.0 | 19.7.0 | MIT |
| `jenkins` | Jenkins, an automation server that builds, tests and deploys software. | `standard` | 1.0.1 | 2.580.3 | MIT |
| `k6-operator` | The k6 operator, which runs load tests written for Grafana k6 inside the cluster, from as many pods at once as a test asks for. | `full` | 1.0.0 | 1.8.0 | k6 operator Apache-2.0; k6, which the tests run, AGPL-3.0-only |
| `selenium-grid` | Selenium Grid, which runs browser tests on many browsers at once: a hub, which the tests connect to, and pods with Chromium and Firefox, as many of each as you say. | `full` | 1.0.0 | 4.55.0 | Selenium Apache-2.0; Chromium BSD-3-Clause and others; Firefox MPL-2.0 |
| `sonarqube` | SonarQube Community Build, a server that checks source code for bugs, weak spots and bad style, with a PostgreSQL of its own or one you have. | `standard` | 1.1.0 | 26.12.0.136340 | LGPL-3.0, but for the image's code analyzers, under the Sonar Source-Available License v1.0, and Elasticsearch, under the Elastic License 2.0; PostgreSQL License; postgres_exporter Apache-2.0 |

## CMS

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `wordpress` | WordPress, a content management system for websites and blogs, run by nginx and PHP-FPM on a MySQL or MariaDB database, such as the app mariadb. | `minimal` | 1.0.1 | 7.2.0 | WordPress GPL-2.0-or-later, PHP License; nginx BSD-2-Clause |

## Collaboration

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `collabora-online` | Collabora Online (CODE), an office suite in the browser for text documents, spreadsheets and presentations, which opens the files of a server such as the app nextcloud. | `standard` | 1.0.1 | 26.04.7.1.1 | MPL-2.0 |
| `erpnext` | ERPNext, for running a company: accounts, sales, purchases, stock, manufacturing, projects and more, on the Frappe framework, with its MariaDB and Valkey. | `standard` | 1.1.0 | 16.64.1 | ERPNext GPL-3.0; Frappe MIT; MariaDB GPL-2.0; Valkey BSD-3-Clause; redis_exporter MIT; mysqld_exporter Apache-2.0 |
| `jitsi-meet` | Jitsi Meet, video meetings in the browser. | `standard` | 1.0.1 | stable-11653 | Jitsi Apache-2.0; Prosody MIT |
| `mattermost` | Mattermost Team Edition, a team chat server with channels, threads and files, with its PostgreSQL. | `standard` | 1.1.0 | 12.2.1 | Mattermost Team Edition MIT (source AGPL-3.0), some plugins Mattermost Source Available License; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `nextcloud` | Nextcloud, a place for a team's files, calendars and contacts, in the browser, on phones and as a folder of the desktop, run by nginx and PHP-FPM with a PostgreSQL and a Valkey of its own or others. | `standard` | 1.1.0 | 35.0.4 | Nextcloud and its app richdocuments AGPL-3.0-or-later, PHP License; nginx BSD-2-Clause; PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `openproject` | OpenProject Community Edition, project management with work packages, Gantt charts and boards, with its PostgreSQL. | `standard` | 1.1.0 | 18.0.3 | OpenProject GPL-3.0; memcached BSD-3-Clause; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `wikijs` | Wiki.js, a wiki with a visual and a Markdown editor, with its PostgreSQL. | `standard` | 1.1.0 | 3.13.0 | Wiki.js AGPL-3.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `zammad` | Zammad, a help desk: the mails, calls, chats and messages of customers as tickets that a team answers, with its PostgreSQL and Valkey. | `standard` | 1.1.0 | 7.3.1 | Zammad AGPL-3.0; PostgreSQL PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |

## Database & Cache

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `chromadb` | Chroma, a vector database for semantic search and RAG that Python and JavaScript programs use with a few lines, with one replica on one volume, behind an API key. | `full` | 1.0.0 | 1.5.9 | Chroma Apache-2.0; nginx BSD-2-Clause |
| `clickhouse` | ClickHouse, a column database for fast queries over many rows, with one replica, from the official image. | `standard` | 1.1.0 | 26.8.79.8 | Apache-2.0 |
| `clickhouse-cluster` | ClickHouse, a column database for fast queries over many rows, as a cluster: two servers that hold the same data, and three Keepers that agree on it, so the database goes on when a server fails. | `standard` | 1.0.0 | 26.8.79.8 | Apache-2.0 |
| `clickhouse-operator` | Altinity's operator for ClickHouse clusters with shards and replicas, for the whole cluster: it makes them from ClickHouseInstallation resources. | `standard` | 1.0.1 | 0.28.1 | Apache-2.0 |
| `cloudnative-pg` | CloudNativePG, an operator that runs PostgreSQL clusters with replicas, automatic failover and backups to an S3 store. | `standard` | 1.0.0 | 1.31.0 | Apache-2.0 |
| `influxdb3-core` | InfluxDB 3 Core, a database for time series such as metrics and sensor data, with SQL and InfluxQL, one replica. | `standard` | 1.0.1 | 3.12.4 | MIT OR Apache-2.0 |
| `k8ssandra-operator` | K8ssandra's operator, which runs Apache Cassandra clusters, with repairs by Reaper and backups by Medusa. | `full` | 1.0.0 | 1.35.0 | Apache-2.0 |
| `kube-starrocks` | The operator of StarRocks, a database that answers analytical queries over billions of rows, spoken to as a MySQL: it runs a StarRocks for each StarRocksCluster resource, in any project. | `full` | 1.0.0 | 1.11.8 | Apache-2.0 |
| `mariadb` | MariaDB, a database that speaks MySQL's protocol, with one replica, from the official image. | `minimal` | 1.2.0 | 11.8.10 | GPL-2.0; mysqld_exporter Apache-2.0 |
| `mariadb-cluster` | A MariaDB cluster of three nodes that hold the same data (Galera) with automatic failover, run by the operator mariadb-operator, which the app of that name installs first. | `standard` | 1.1.0 | 11.8.10 | GPL-2.0; mysqld_exporter Apache-2.0 |
| `mariadb-operator` | mariadb-operator, an operator that runs MariaDB clusters with automatic failover and recovery. | `standard` | 1.0.1 | 26.10.2 | MIT |
| `meilisearch` | Meilisearch, a search engine for the search box of a website or an app, which forgives typing errors, with one replica, from the image of its Community Edition. | `full` | 1.0.0 | 1.60.2 | MIT |
| `milvus-operator` | The operator of Milvus, a vector database for very large collections: it runs a Milvus for each Milvus resource, in any project. | `standard` | 1.0.1 | 1.3.15 | Apache-2.0 |
| `mongodb-cluster` | MongoDB, a document database, as a replica set of three members that takes over by itself when one fails: Percona Server for MongoDB, run by the app mongodb-operator, which has to be there first. | `standard` | 1.1.0 | 8.3.17 | SSPL-1.0, Apache-2.0 |
| `mongodb-operator` | Percona's operator for MongoDB, which runs MongoDB clusters, the app mongodb-cluster, in every project. | `standard` | 1.0.1 | 1.24.0 | Apache-2.0 |
| `mysql-cluster` | A MySQL InnoDB Cluster of three nodes with automatic failover behind MySQL Router, run by MySQL Operator, which the app mysql-operator installs first. | `standard` | 1.1.0 | 9.7.4.1 | GPL-2.0; the operator beside it UPL-1.0; mysqld_exporter Apache-2.0 |
| `mysql-operator` | MySQL Operator, Oracle's operator that runs MySQL clusters with automatic failover and recovery. | `standard` | 1.0.0 | 26.10.0-2.3.2 | UPL-1.0; MySQL Shell, which it runs in, GPL-2.0 |
| `neo4j` | Neo4j Community Edition, a graph database that is asked in Cypher, with one replica, from the official image. | `full` | 1.0.0 | 2026.11.0 | GPL-3.0; Neo4j Browser in the image, off by default, has a license of its own |
| `opensearch-cluster` | OpenSearch, a search and analytics engine, as a cluster of three nodes with OpenSearch Dashboards, its web UI. | `standard` | 1.2.0 | 3.10.1 | Apache-2.0 |
| `opensearch-operator` | The OpenSearch project's operator, which runs OpenSearch clusters, the app opensearch-cluster, in every project. | `standard` | 1.0.1 | 3.0.0 | Apache-2.0 |
| `pgadmin` | pgAdmin, a web page to work with PostgreSQL databases: look at tables, run queries, make backups. | `standard` | 1.0.1 | 9.20 | PostgreSQL License |
| `postgresql` | PostgreSQL with one replica, from the official image. | `minimal` | 1.1.0 | 18 | PostgreSQL License; postgres_exporter Apache-2.0 |
| `postgresql-cluster` | A PostgreSQL cluster of three nodes with automatic failover, run by the operator CloudNativePG, which the app cloudnative-pg installs first. | `standard` | 1.1.2 | 18.7 | PostgreSQL License; postgres_exporter Apache-2.0 |
| `qdrant` | Qdrant, a vector database for semantic search and RAG, with one replica and an API key. | `standard` | 1.0.1 | 1.21.0 | Apache-2.0 |
| `questdb` | QuestDB, a database for time series such as metrics and market data, with SQL, a web console and one replica. | `full` | 1.0.0 | 10.4.0 | Apache-2.0 |
| `valkey` | Valkey, a key-value store that speaks the Redis protocol, with one replica, from the official image. | `minimal` | 1.1.0 | 9.2.2 | BSD-3-Clause; redis_exporter MIT |
| `valkey-cluster` | Valkey, a key-value store that speaks the Redis protocol, on three servers, where another takes over by itself when the main one fails. | `standard` | 1.0.1 | 9.2.2 | BSD-3-Clause; HAProxy GPL-2.0-or-later; redis_exporter MIT |
| `weaviate` | Weaviate, a vector database for semantic and hybrid search and RAG, with one replica and an API key. | `full` | 1.0.0 | 1.41.3 | BSD-3-Clause; the image also holds enterprise code of the Weaviate License (the directory wl), which is off without a license key |
| `yugabyte` | YugabyteDB, a distributed SQL database that applications use as PostgreSQL, from the official image. | `full` | 1.0.0 | 2026.1.3.3 | Apache-2.0 |

## Message Queueing

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `kafka-cluster` | Apache Kafka, a store of event streams, as a cluster of three nodes that loses nothing when one fails. | `standard` | 1.0.0 | 4.4.0 | Apache-2.0 |
| `kafka-ui` | Kafbat UI, a web page to look into Apache Kafka clusters: their topics, messages, consumer groups and settings. | `standard` | 1.1.0 | 1.5.1 | Apache-2.0 |
| `nats` | NATS, a messaging system for applications, with JetStream, which keeps messages on a volume, and one server, or three as a cluster. | `standard` | 1.0.1 | 2.15.4 | Apache-2.0 |
| `pulsar` | Apache Pulsar, a messaging and streaming platform. | `full` | 1.0.0 | 5.0.2 | Apache-2.0 |
| `rabbitmq-cluster` | RabbitMQ, a message broker, as a cluster of three nodes that keeps its queues when one fails. | `standard` | 1.0.0 | 4.4.2 | MPL-2.0 |
| `rabbitmq-operator` | The RabbitMQ Cluster Operator, which runs RabbitMQ clusters, a message broker, in every project. | `standard` | 1.0.1 | 2.23.3 | MPL-2.0 |
| `strimzi-kafka-operator` | Strimzi, an operator that runs Apache Kafka clusters, with their topics and users as Kubernetes resources. | `standard` | 1.0.0 | 1.4.0 | Apache-2.0 |

## Monitoring & Logging

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `grafana` | Grafana, a web UI for dashboards and for exploring metrics, logs and traces, with one replica. | `standard` | 1.0.1 | 13.4.1 | AGPL-3.0-only |
| `opencost` | OpenCost, which says what the projects, workloads and containers of the cluster cost, by the CPU, memory, GPUs and storage they ask for and use, with a web page and an API. | `full` | 1.0.0 | 1.122.0 | Apache-2.0 |
| `opentelemetry-collector` | The OpenTelemetry Collector as a gateway: it takes traces, metrics and logs over OTLP and passes them on to where its values say, such as the app tempo. | `standard` | 1.0.0 | 0.167.0 | Apache-2.0 |
| `signoz` | SigNoz, community edition: the traces, metrics and logs of your apps, sent to it by OpenTelemetry, with dashboards and alerts, and its ClickHouse. | `full` | 1.1.0 | 0.157.2 | SigNoz community edition MIT; SigNoz OpenTelemetry Collector AGPL-3.0; ClickHouse Apache-2.0 |
| `tempo` | Grafana Tempo, a store for traces that takes them over OTLP and that Grafana searches, as a single binary with one replica. | `standard` | 1.0.1 | 3.1.2 | AGPL-3.0-only |
| `uptime-kuma` | Uptime Kuma, a monitor that checks websites, ports and other services, tells when one is down, and shows status pages. | `standard` | 1.0.1 | 2.5.13 | MIT |
| `zabbix` | Zabbix, which watches servers, network devices, applications and services, by agents, SNMP and HTTP, and sends alerts, with its web page and its PostgreSQL. | `standard` | 1.1.0 | 8.0.1 | Zabbix AGPL-3.0; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |

## Platform

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `keda` | KEDA, which scales workloads on Kubernetes by events, such as the length of a queue, a query's result or the time of day, down to no pod at all. | `standard` | 1.0.0 | 2.21.2 | Apache-2.0 |
| `knative-operator` | The Knative operator, which installs and upgrades Knative Serving, for services that scale with their requests down to no pod, and Knative Eventing, which passes events between them. | `full` | 1.1.0 | 1.24.2 | Apache-2.0 |
| `knative-serving` | Knative Serving, which runs a container as a service that scales with its requests, down to no pod when there are none, with Kourier, which takes its requests in. | `full` | 1.1.0 | 1.24.0 | Apache-2.0 |
| `kong` | Kong Gateway, the open source edition, with the Kong Ingress Controller: an API gateway that takes its routes, plugins and consumers from resources of the cluster (Ingress, HTTPRoute, KongPlugin, KongConsumer), in every project, and needs no database. | `full` | 1.0.0 | 3.9.5 | Apache-2.0 |
| `netbox` | NetBox, the record of a network and its data centers: addresses, racks, devices, cables, circuits and virtual machines, with a REST and a GraphQL API, and with its PostgreSQL and Valkey. | `standard` | 1.1.0 | 4.7.8 | NetBox Apache-2.0; PostgreSQL PostgreSQL License; Valkey BSD-3-Clause; postgres_exporter Apache-2.0; redis_exporter MIT |
| `temporal` | Temporal, a server for workflows written as code, which go on where they stopped after any failure, with its web page and its PostgreSQL. | `standard` | 1.1.0 | 1.33.0 | Temporal MIT; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |

## Security

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `dependency-track` | OWASP Dependency-Track, which keeps the software bills of materials (SBOMs, in CycloneDX) of your projects and says which of their components have known vulnerabilities, with its PostgreSQL. | `full` | 1.1.0 | 5.2.3 | Dependency-Track Apache-2.0; curl curl; PostgreSQL PostgreSQL License; postgres_exporter Apache-2.0 |
| `external-secrets` | External Secrets Operator, which copies secrets from an outside store, such as OpenBao, Vault or a cloud's secret manager, into Kubernetes Secrets and keeps them up to date. | `standard` | 1.0.0 | 3.0.0 | Apache-2.0 |
| `falco` | Falco, which watches the system calls of every container and node of the cluster and reports what looks like an attack: a shell in a container, a read of a password file, a new program in a running container. | `full` | 1.0.0 | 0.45.2 | Apache-2.0 |
| `kyverno` | Kyverno, a policy engine that checks, changes and makes Kubernetes resources by rules written as resources. | `standard` | 1.0.0 | 1.20.0 | Apache-2.0 |
| `kyverno-policies` | The Pod Security Standards as Kyverno policies, which report the pods that break the baseline level and refuse none. | `standard` | 1.0.0 | 1.20.0 | Apache-2.0 |
| `openbao` | OpenBao, a server that keeps secrets, with a web UI: the open source fork of HashiCorp Vault, with one replica. | `standard` | 1.0.1 | 2.7.4 | MPL-2.0 |
| `trivy-operator` | Trivy Operator, which scans the images that run in the cluster for known vulnerabilities and left secrets, and the settings of workloads and roles for risks, and writes a report beside each. | `standard` | 1.0.0 | 0.37.0 | Apache-2.0 |

## Storage

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `juicefs-csi-driver` | JuiceFS CSI Driver, which gives pods volumes that many of them share, on every node at once, with the files in an S3 bucket and their names in a PostgreSQL or Valkey. | `full` | 1.0.0 | 0.34.0 | Apache-2.0, but for the client of JuiceFS Enterprise Edition in the driver's image, under Juicedata's own terms, which runs only with a token of that edition |
| `object-storage` | The S3 storage of another app: SeaweedFS in the project, or a bucket of an S3 storage outside, by its address and a Secret with its keys. | `standard` | 1.0.0 | 4.59 | Apache-2.0 |
| `seaweedfs` | SeaweedFS, an object store that speaks the S3 protocol, on one node, from the official image. | `standard` | 1.1.0 | 4.59 | Apache-2.0 |
| `velero` | Velero, which backs up the Kubernetes objects of projects, and their volumes, to an S3 bucket outside the cluster, and restores them. | `minimal` | 1.0.0 | 1.18.2 | Apache-2.0 |

## Web Server

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `web-app` | A web application with a database and a cache: a Deployment and a Service that give the application's container how to reach PostgreSQL and Valkey as environment variables. | `minimal` | 1.0.2 | 1.5.0 | MIT; Bun links WebKit's JavaScriptCore, LGPL-2.0 |
