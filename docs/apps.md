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
| `dify` | Dify, a platform to build AI applications: chatbots, agents, workflows and knowledge bases that answer from your documents (RAG). | `standard` | 1.0.0 | 1.21.1 | Dify Open Source License (Apache-2.0 with conditions): no multi-tenant service without Dify's written consent, one workspace being one tenant, and its logo and copyright notice may not be removed; plugin daemon and sandbox Apache-2.0; Squid GPL-2.0-or-later; nginx BSD-2-Clause; PostgreSQL License; Valkey BSD-3-Clause; Qdrant Apache-2.0 |
| `dynamo` | NVIDIA Dynamo, which serves large language models on many GPUs: it splits the work on a prompt from the answer's and sends each request to the best worker. Needs a GPU. | `standard` | 1.0.0 | 1.8.0 | Apache-2.0; its images, under the NVIDIA Software License Agreement |
| `dynamo-model` | One language model served by NVIDIA Dynamo on two GPUs or more: a frontend with an OpenAI-compatible API inside the cluster, and vLLM workers of two kinds, one that reads the prompts (prefill) and one that writes the answers (decode). Needs a GPU. | `standard` | 1.0.0 | 1.8.0 | Apache-2.0; its image, under the NVIDIA Software License Agreement |
| `grove` | Grove, which runs AI models made of several kinds of pods as one unit: it starts, scales and schedules them together. Needs a GPU. | `standard` | 1.0.0 | 0.2.1-beta1 | Apache-2.0 |
| `jupyterhub` | JupyterHub, notebook servers for many users: each signs in and gets a JupyterLab of their own, with a volume. | `standard` | 1.0.0 | 5.5.5 | BSD-3-Clause; MLflow Apache-2.0 |
| `kai-scheduler` | KAI Scheduler, NVIDIA's scheduler for AI work: queues that share a cluster's GPUs, and groups of pods that start together or not at all. Needs a GPU. | `standard` | 1.0.0 | 0.19.1 | Apache-2.0 |
| `kubeflow-trainer` | Kubeflow Trainer, the operator that runs distributed training jobs (TrainJob) of PyTorch and other frameworks, with JobSet, which it runs them on. | `standard` | 1.0.0 | 2.4.0 | Apache-2.0, BSD-3-Clause, NVIDIA CUDA EULA |
| `kuberay-operator` | KubeRay, the operator that runs Ray clusters, jobs and services (RayCluster, RayJob, RayService). | `standard` | 1.0.0 | 1.8.0 | Apache-2.0 |
| `kueue` | Kueue, a queue for jobs: it starts a job once the cluster has the quota for it, and holds it back until then. | `standard` | 1.0.0 | 0.21.2 | Apache-2.0 |
| `label-studio` | Label Studio, where people label images, text, audio, video and model answers for training and evaluation. | `standard` | 1.0.0 | 1.23.2 | Apache-2.0; PostgreSQL License |
| `langfuse` | Langfuse, which records and measures what LLM applications do: traces, costs, prompts and evaluations. | `standard` | 1.0.0 | 4.106.0 | MIT, but for the images' enterprise directories, under a license of their own; ClickHouse and SeaweedFS Apache-2.0, PostgreSQL License, Valkey BSD-3-Clause |
| `litellm` | LiteLLM, a gateway that puts language models behind one OpenAI-compatible API with keys, limits and usage records. | `minimal` | 1.0.0 | 1.115.1 | MIT, but for the image's enterprise directory, under a license of its own |
| `mlflow` | MLflow, a tracking server for machine learning and LLM work: runs, metrics, traces, models and their files. | `standard` | 1.0.0 | 3.19.0 | Apache-2.0 |
| `ollama` | Ollama, which runs language and embedding models inside the cluster, on processors alone or on GPUs. | `standard` | 1.0.0 | 0.40.26 | MIT; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |
| `open-webui` | Open WebUI, a chat page for language models behind an OpenAI-compatible API, with users, history and documents. | `minimal` | 1.0.0 | 0.14.3 | Open WebUI License: its name and logo may not be changed where more than 50 people use it in 30 days |
| `ray-cluster` | A Ray cluster, for distributed Python and AI work, with a head and a group of workers. | `standard` | 1.0.0 | 2.61.0 | Apache-2.0, NVIDIA CUDA EULA |
| `slurm` | Slurm, the workload manager of HPC clusters: a controller, a REST API, a login node and compute nodes, run by Slinky's operator. | `standard` | 1.0.0 | 26.05.6 | GPL-2.0-or-later, Apache-2.0 |
| `slurm-operator` | Slinky's operator, which runs Slurm clusters on Kubernetes. | `standard` | 1.0.0 | 1.3.1 | Apache-2.0 |
| `vllm` | vLLM serving one language model on GPUs, behind an OpenAI-compatible API inside the cluster. Needs a GPU. | `minimal` | 1.0.0 | 0.36.0 | Apache-2.0; the image holds NVIDIA's CUDA libraries, under NVIDIA's terms |

## Big Data

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `airflow` | Apache Airflow 3, a platform to write, schedule and watch workflows in Python, with a PostgreSQL of its own. | `standard` | 1.0.0 | 3.4.1 | Airflow Apache-2.0; PostgreSQL License |
| `argo-events` | Argo Events, which starts workflows and other things on Kubernetes when an event comes: a webhook, a message, a file in an S3 store, a time. | `standard` | 1.0.0 | 1.9.14 | Apache-2.0 |
| `argo-workflows` | Argo Workflows, which runs workflows of containers on Kubernetes, with its web UI and its CRDs. | `standard` | 1.0.0 | 4.1.8 | Apache-2.0 |
| `flink-operator` | The Apache Flink Kubernetes Operator, which runs Flink stream processing jobs and clusters as Kubernetes resources. | `standard` | 1.0.0 | 1.16.1 | Apache-2.0 |
| `metabase` | Metabase, a web page to ask questions of databases and to share the answers as charts and dashboards. | `standard` | 1.0.0 | 0.66.3 | Metabase AGPL-3.0; PostgreSQL PostgreSQL License |
| `polaris` | Apache Polaris, a catalog of Apache Iceberg tables with users and roles, which engines such as Trino and Spark share. | `standard` | 1.0.0 | 1.10.0 | Apache-2.0; PostgreSQL PostgreSQL License |
| `spark-operator` | Kubeflow Spark Operator, which runs Apache Spark jobs that you write as resources of the cluster (SparkApplication), once or on a schedule, in every project. | `standard` | 1.0.0 | 2.6.1 | Apache-2.0 |
| `trino` | Trino, an engine that runs SQL over many data sources, such as Iceberg tables, PostgreSQL and Kafka, with one coordinator and as many workers as you set. | `standard` | 1.0.0 | 484 | Apache-2.0 |

## CI/CD

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `coder` | Coder, a server that gives developers workspaces in the cluster, made from Terraform templates, with a PostgreSQL of its own or one you have. | `standard` | 1.0.0 | 2.40.4 | AGPL-3.0, but for the image's enterprise directory, under the Coder Enterprise License, and Terraform, under the Business Source License 1.1; PostgreSQL License |
| `gitea` | Gitea, a Git server with a web UI, with one replica and an external PostgreSQL. | `minimal` | 1.0.0 | 1.27.0 | MIT |
| `gitea-actions` | Gitea's Actions runner, which runs the workflows of a Gitea server's repositories, each job in a pod of its own. | `standard` | 1.0.0 | 6.2.1 | MIT |
| `jenkins` | Jenkins, an automation server that builds, tests and deploys software. | `standard` | 1.0.0 | 2.580.3 | MIT |
| `sonarqube` | SonarQube Community Build, a server that checks source code for bugs, weak spots and bad style, with a PostgreSQL of its own or one you have. | `standard` | 1.0.0 | 26.12.0.136340 | LGPL-3.0, but for the image's code analyzers, under the Sonar Source-Available License v1.0, and Elasticsearch, under the Elastic License 2.0; PostgreSQL License |

## CMS

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `wordpress` | WordPress, a content management system for websites and blogs, run by nginx and PHP-FPM on a MySQL or MariaDB database, such as the app mariadb. | `minimal` | 1.0.0 | 7.2.0 | WordPress GPL-2.0-or-later, PHP License; nginx BSD-2-Clause |

## Collaboration

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `collabora-online` | Collabora Online (CODE), an office suite in the browser for text documents, spreadsheets and presentations, which opens the files of a server such as the app nextcloud. | `standard` | 1.0.0 | 26.04.7.1.1 | MPL-2.0 |
| `mattermost` | Mattermost Team Edition, a team chat server with channels, threads and files, with its PostgreSQL. | `standard` | 1.0.0 | 12.2.1 | Mattermost Team Edition MIT (source AGPL-3.0), some plugins Mattermost Source Available License; PostgreSQL PostgreSQL License |
| `nextcloud` | Nextcloud, a place for a team's files, calendars and contacts, in the browser, on phones and as a folder of the desktop, run by nginx and PHP-FPM with a PostgreSQL and a Valkey of its own or others. | `standard` | 1.0.0 | 35.0.4 | Nextcloud and its app richdocuments AGPL-3.0-or-later, PHP License; nginx BSD-2-Clause; PostgreSQL License; Valkey BSD-3-Clause |
| `openproject` | OpenProject Community Edition, project management with work packages, Gantt charts and boards, with its PostgreSQL. | `standard` | 1.0.0 | 18.0.3 | OpenProject GPL-3.0; memcached BSD-3-Clause; PostgreSQL PostgreSQL License |
| `wikijs` | Wiki.js, a wiki with a visual and a Markdown editor, with its PostgreSQL. | `standard` | 1.0.0 | 3.13.0 | Wiki.js AGPL-3.0; PostgreSQL PostgreSQL License |

## Database & Cache

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `clickhouse` | ClickHouse, a column database for fast queries over many rows, with one replica, from the official image. | `standard` | 1.0.0 | 26.8.79.8 | Apache-2.0 |
| `clickhouse-operator` | Altinity's operator for ClickHouse clusters with shards and replicas, for the whole cluster: it makes them from ClickHouseInstallation resources. | `standard` | 1.0.0 | 0.28.1 | Apache-2.0 |
| `cloudnative-pg` | CloudNativePG, an operator that runs PostgreSQL clusters with replicas, automatic failover and backups to an S3 store. | `standard` | 1.0.0 | 1.31.0 | Apache-2.0 |
| `mariadb` | MariaDB, a database that speaks MySQL's protocol, with one replica, from the official image. | `minimal` | 1.1.0 | 11.8.10 | GPL-2.0 |
| `mariadb-cluster` | A MariaDB cluster of three nodes that hold the same data (Galera) with automatic failover, run by the operator mariadb-operator, which the app of that name installs first. | `standard` | 1.0.0 | 11.8.10 | GPL-2.0 |
| `mariadb-operator` | mariadb-operator, an operator that runs MariaDB clusters with automatic failover and recovery. | `standard` | 1.0.0 | 26.10.2 | MIT |
| `milvus-operator` | The operator of Milvus, a vector database for very large collections: it runs a Milvus for each Milvus resource, in any project. | `standard` | 1.0.0 | 1.3.15 | Apache-2.0 |
| `mongodb-cluster` | MongoDB, a document database, as a replica set of three members that takes over by itself when one fails: Percona Server for MongoDB, run by the app mongodb-operator, which has to be there first. | `standard` | 1.0.0 | 8.3.17 | SSPL-1.0, Apache-2.0 |
| `mongodb-operator` | Percona's operator for MongoDB, which runs MongoDB clusters, the app mongodb-cluster, in every project. | `standard` | 1.0.0 | 1.24.0 | Apache-2.0 |
| `mysql-cluster` | A MySQL InnoDB Cluster of three nodes with automatic failover behind MySQL Router, run by MySQL Operator, which the app mysql-operator installs first. | `standard` | 1.0.0 | 9.7.4.1 | GPL-2.0; the operator beside it UPL-1.0 |
| `mysql-operator` | MySQL Operator, Oracle's operator that runs MySQL clusters with automatic failover and recovery. | `standard` | 1.0.0 | 26.10.0-2.3.2 | UPL-1.0; MySQL Shell, which it runs in, GPL-2.0 |
| `opensearch-cluster` | OpenSearch, a search and analytics engine, as a cluster of three nodes with OpenSearch Dashboards, its web UI. | `standard` | 1.0.0 | 3.10.1 | Apache-2.0 |
| `opensearch-operator` | The OpenSearch project's operator, which runs OpenSearch clusters, the app opensearch-cluster, in every project. | `standard` | 1.0.0 | 3.0.0 | Apache-2.0 |
| `pgadmin` | pgAdmin, a web page to work with PostgreSQL databases: look at tables, run queries, make backups. | `standard` | 1.0.0 | 9.20 | PostgreSQL License |
| `postgresql` | PostgreSQL with one replica, from the official image. | `minimal` | 1.0.0 | 18 | PostgreSQL License |
| `postgresql-cluster` | A PostgreSQL cluster of three nodes with automatic failover, run by the operator CloudNativePG, which the app cloudnative-pg installs first. | `standard` | 1.0.0 | 18.7 | PostgreSQL License |
| `qdrant` | Qdrant, a vector database for semantic search and RAG, with one replica and an API key. | `standard` | 1.0.0 | 1.21.0 | Apache-2.0 |
| `valkey` | Valkey, a key-value store that speaks the Redis protocol, with one replica, from the official image. | `minimal` | 1.0.0 | 9.2.2 | BSD-3-Clause |

## Message Queueing

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `kafka-ui` | Kafbat UI, a web page to look into Apache Kafka clusters: their topics, messages, consumer groups and settings. | `standard` | 1.0.0 | 1.5.1 | Apache-2.0 |
| `rabbitmq-operator` | The RabbitMQ Cluster Operator, which runs RabbitMQ clusters, a message broker, in every project. | `standard` | 1.0.0 | 2.23.3 | MPL-2.0 |
| `strimzi-kafka-operator` | Strimzi, an operator that runs Apache Kafka clusters, with their topics and users as Kubernetes resources. | `standard` | 1.0.0 | 1.4.0 | Apache-2.0 |

## Monitoring & Logging

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `grafana` | Grafana, a web UI for dashboards and for exploring metrics, logs and traces, with one replica. | `standard` | 1.0.0 | 13.4.1 | AGPL-3.0-only |
| `opentelemetry-collector` | The OpenTelemetry Collector as a gateway: it takes traces, metrics and logs over OTLP and passes them on to where its values say, such as the app tempo. | `standard` | 1.0.0 | 0.167.0 | Apache-2.0 |
| `tempo` | Grafana Tempo, a store for traces that takes them over OTLP and that Grafana searches, as a single binary with one replica. | `standard` | 1.0.0 | 3.1.2 | AGPL-3.0-only |
| `uptime-kuma` | Uptime Kuma, a monitor that checks websites, ports and other services, tells when one is down, and shows status pages. | `standard` | 1.0.0 | 2.5.13 | MIT |

## Platform

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `keda` | KEDA, which scales workloads on Kubernetes by events, such as the length of a queue, a query's result or the time of day, down to no pod at all. | `standard` | 1.0.0 | 2.21.2 | Apache-2.0 |

## Security

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `external-secrets` | External Secrets Operator, which copies secrets from an outside store, such as OpenBao, Vault or a cloud's secret manager, into Kubernetes Secrets and keeps them up to date. | `standard` | 1.0.0 | 3.0.0 | Apache-2.0 |
| `kyverno` | Kyverno, a policy engine that checks, changes and makes Kubernetes resources by rules written as resources. | `standard` | 1.0.0 | 1.20.0 | Apache-2.0 |
| `kyverno-policies` | The Pod Security Standards as Kyverno policies, which report the pods that break the baseline level and refuse none. | `standard` | 1.0.0 | 1.20.0 | Apache-2.0 |
| `openbao` | OpenBao, a server that keeps secrets, with a web UI: the open source fork of HashiCorp Vault, with one replica. | `standard` | 1.0.0 | 2.7.4 | MPL-2.0 |
| `trivy-operator` | Trivy Operator, which scans the images that run in the cluster for known vulnerabilities and left secrets, and the settings of workloads and roles for risks, and writes a report beside each. | `standard` | 1.0.0 | 0.37.0 | Apache-2.0 |

## Storage

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `seaweedfs` | SeaweedFS, an object store that speaks the S3 protocol, on one node, from the official image. | `standard` | 1.0.0 | 4.59 | Apache-2.0 |

## Web Server

| App | What it is | Level | Chart | App version | License |
|---|---|---|---|---|---|
| `web-app` | A web application with a database and a cache: a Deployment and a Service that give the application's container how to reach PostgreSQL and Valkey as environment variables. | `minimal` | 1.0.0 | 1.5.0 | MIT; Bun links WebKit's JavaScriptCore, LGPL-2.0 |
