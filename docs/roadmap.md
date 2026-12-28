# Catalog roadmap

What the catalog should hold next, as a stack template or as a Helm app, and at which level a
cluster gets it.

The entries marked "In the catalog" exist, which is all of `minimal` and `standard`. The others are
candidates, not a promise: their chart versions are the newest that the public repositories listed on
2026-12-28, none of them has been installed for this list, and the values that templates pass are the
design to build and test.

## Template or Helm app

The App Store installs a single Helm chart already, so a template around one chart adds nothing.
A template has to do what the App Store cannot: install several charts in order and connect them.

| Make it | When |
|---|---|
| A **stack template** | It installs two or more charts, and at least one passes a value the next one needs, such as an address or the name of a Secret. |
| A **Helm app** | It is one chart, or an app with a database that only it uses. Bundle that database in the chart, with a switch for an external one. |
| A **Helm app for an operator** | It is an operator that several templates or users share. A cluster has one: the chart says so with the annotation `catalog.petasus.io/single-instance`. An operator that only one template needs is also a task of that template. |

Helm apps also do what a template cannot. A template fixes its project and release names, so a
cluster takes one stack of it. A Helm app can go into any number of projects, which databases and
model servers need.

For an app that has an official operator or Kubernetes project, such as Slinky for Slurm, use that
rather than a chart of plain workloads when clustering, failover or upgrades matter. For a
single-instance app, a plain chart is enough.

## Levels

A cluster gets one level, chosen when it is created. Each level holds the ones before it.

| Level | For | Templates | Helm apps |
|---|---|---|---|
| `minimal` | Small or closed sites: the basics and one example of each kind | 4 | 9 |
| `standard` | Most clusters, and the default | 16 | 60 |
| `full` | Sites that want everything | 22 | 126 |

- **The templates make the level.** A chart that templates install is at the lowest level of those
  templates. A Helm app that no template installs is never `minimal`: it is `standard` when many
  clusters want it, else `full`.
- The counts include the levels before, and the entries that need a GPU. An app is one row of the
  tables below, and a row may have two charts, such as an operator and what it runs.
- GPU stays a switch of its own: a cluster without GPUs leaves out the entries marked GPU at every
  level.
- A level puts apps and templates in the App Store. It installs none of them.
- A template is never at a lower level than a chart it installs.
- Raising the level adds what is missing. Lowering it removes nothing, as stacks and apps may be
  running from what is there.
- A site mirrors only the images of the highest level it offers.

## Stack templates

**Install first** names the operators the cluster must have, from the Helm apps below.

| Template | Level | Area | Charts | Install first | Values passed | Notes |
|---|---|---|---|---|---|---|
| Git server | `minimal` | DevOps | `postgresql`, `gitea` |  | Database address and Secret name → Gitea | In the catalog. By the rule above it could be a Helm app; it stays as the smallest example of a stack |
| Three-tier web app | `minimal` | Web | `postgresql`, `valkey`, `web-app` |  | Database and cache addresses, Secret names → web app | In the catalog. The example to copy for your own apps |
| Private LLM chat | `minimal` | AI | `vllm`, `postgresql`, `valkey`, `litellm`, `open-webui` |  | vLLM URL → LiteLLM; LiteLLM URL and key Secret → Open WebUI; database and cache → both | In the catalog. GPU |
| WordPress | `minimal` | Web | `mariadb`, `wordpress` |  | Database address and Secret name → WordPress | In the catalog. nginx and PHP-FPM. Needs no GPU, shared gateway or domain, so it is the one to try a new cluster with |
| LLM gateway with tracing | `standard` | AI | `postgresql-cluster` (twice), `valkey`, `seaweedfs`, `clickhouse`, `langfuse`, `litellm` | PostgreSQL HA | Database, cache, S3 and ClickHouse addresses → Langfuse; Langfuse URL and key Secret → LiteLLM | In the catalog. `clickhouse` is one server and needs no operator |
| RAG app platform | `standard` | AI | `postgresql-cluster`, `valkey`, `qdrant`, `seaweedfs`, `dify` | PostgreSQL HA | Database, cache, vector store and S3 addresses → Dify | In the catalog. License |
| ML workbench | `standard` | AI | `postgresql-cluster`, `seaweedfs`, `mlflow`, `jupyterhub` | PostgreSQL HA | Database and S3 → MLflow; MLflow URL → every notebook | In the catalog |
| Training platform | `standard` | AI | `kueue`, `kubeflow-trainer`, `postgresql-cluster`, `seaweedfs`, `mlflow` | PostgreSQL HA | Queue name → training runtimes; MLflow URL and S3 → training jobs | In the catalog. GPU |
| Distributed inference | `standard` | AI | `kai-scheduler`, `grove`, `dynamo`, `dynamo-model`, `postgresql-cluster`, `litellm` | PostgreSQL HA | Queue and scheduler names → Dynamo and the model; model address → LiteLLM | In the catalog. GPU. KAI 0.19.1 and Grove 0.2.1-beta1, which Dynamo 1.8.0 names |
| Slurm cluster | `standard` | AI | `mariadb`, `slurm-operator`, `slurm` |  | Accounting database address and Secret name → Slurm | In the catalog. Slinky, the Slurm project for Kubernetes. Takes the single MariaDB, so it needs no operator first |
| Lakehouse | `standard` | Data | `postgresql-cluster` (twice), `seaweedfs`, `polaris`, `trino`, `metabase` | PostgreSQL HA | S3 → Polaris and Trino; catalog URL → Trino; Trino URL → Metabase | In the catalog |
| Streaming analytics | `standard` | Data | `kafka-ui`, `clickhouse` | Kafka, Flink | Kafka bootstrap servers → Kafka UI, Flink and ClickHouse; ClickHouse address → the job that makes its tables | In the catalog. The Kafka cluster and the Flink job are manifest tasks |
| CI/CD suite | `standard` | DevOps | `postgresql-cluster` (twice), `sonarqube`, `gitea`, `gitea-actions` | PostgreSQL HA | Database → Gitea and SonarQube; Gitea URL and runner token Secret → runner; SonarQube URL → pipelines | In the catalog. Holds the Git server: a cluster takes one of the two |
| Secret management | `standard` | Security | `openbao`, `external-secrets` |  | OpenBao address and role → the cluster secret store (manifest) | In the catalog. OpenBao initializes and unseals itself; the guide says how to move to a seal outside the cluster |
| Distributed tracing | `standard` | Observability | `seaweedfs`, `tempo`, `opentelemetry-collector`, `grafana` |  | S3 → Tempo; Tempo address → collector and Grafana | In the catalog |
| File sharing and office | `standard` | Collaboration | `postgresql-cluster`, `valkey`, `seaweedfs`, `collabora-online`, `nextcloud` | PostgreSQL HA | Database, cache and S3 → Nextcloud; Collabora URL → Nextcloud | In the catalog |
| Agent builder | `full` | AI | `postgresql`, `valkey`, `qdrant`, `litellm`, `langflow-ide` |  | Database → LiteLLM and Langflow; LiteLLM URL and Qdrant address → Langflow |  |
| ML pipelines | `full` | AI | `postgresql`, `seaweedfs`, `mlflow`, `argo-workflows` |  | S3 → artifact store of Argo Workflows and MLflow; MLflow URL → workflows |  |
| Data pipelines | `full` | Data | `postgresql`, `valkey`, `seaweedfs`, `polaris`, `airflow` | Spark | Database and cache → Airflow; S3 and catalog URL → Airflow and Spark jobs |  |
| Change data capture | `full` | Data | `postgresql`, `clickhouse` | Kafka, Debezium, ClickHouse | Source database → Debezium; Kafka bootstrap servers → Debezium and ClickHouse |  |
| Data catalog | `full` | Data | `postgresql`, `opensearch-cluster`, `airflow`, `openmetadata` | OpenSearch | Database, search and Airflow URLs → OpenMetadata |  |
| Supply chain security | `full` | Security | `postgresql`, `dependency-track`, `trivy-operator` |  | Database → Dependency-Track; Dependency-Track URL and key Secret → report upload (new task) | Needs a small uploader of our own |

Most templates with a web page also end with a route on the shared gateway, as the Git server does.

## Helm apps

Notes:

- **Bitnami**: the chart depends on Bitnami charts, which the catalog does not carry. Take them out
  and use `postgresql` or `valkey`.
- For an app in the catalog, **Version** is that of the catalog's own chart. The version of the software
  is in [Helm apps](apps.md), and that of the chart of others in it in `NOTICE`.
- **License**: the license, or part of it, may limit offering the software as a service. Have it
  reviewed before adding it.
- **AGPL**, **GPL**: check the duty to offer the source.
- **New chart**: no usable published chart was found, so we write one.
- A published chart that gives an image as one string, with no `registry` of its own, cannot take a
  site's mirror. vLLM, LiteLLM and Open WebUI have small charts of ours for that reason.
- **Operator**: one per cluster. A chart after it in the same row makes an instance.

### AI inference

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| vLLM | `minimal` | `vllm` | 1.0.0 | In the catalog. GPU |
| LiteLLM gateway | `minimal` | `litellm` | 1.0.0 | In the catalog |
| Open WebUI | `minimal` | `open-webui` | 1.0.0 | In the catalog. Its name and logo may not be changed |
| Ollama | `standard` | `ollama` | 1.0.0 | In the catalog. GPU, but runs without one |
| Ray | `standard` | `kuberay-operator`, `ray-cluster` | 1.0.0, 1.0.1 | In the catalog. Operator. GPU, but runs without one |
| KAI Scheduler | `standard` | `kai-scheduler` | 1.0.0 | In the catalog. GPU |
| Grove | `standard` | `grove` | 1.0.0 | In the catalog. GPU, Beta |
| NVIDIA Dynamo | `standard` | `dynamo`, `dynamo-model` | 1.0.1, 1.0.0 | In the catalog. GPU, Operator |
| KServe | `full` | `kserve-crd`, `kserve-resources` | 0.21.0 | Needs cert-manager |
| NVIDIA NIM Operator | `full` | `k8s-nim-operator` | 3.1.4 | GPU, License |
| llm-d | `full` | `llm-d-infra`, `llm-d-modelservice`, `inferencepool` | 1.4.0, 0.5.10, 1.5.0 | GPU, Bitnami |
| KubeAI | `full` | `kubeai` | 0.25.1 | GPU |
| ComfyUI | `full` | `comfyui` |  | GPU, New chart |
| Embeddings and reranking (TEI) | `full` | `tei` |  | GPU, New chart |
| Speech to text (Whisper) | `full` | `whisper` |  | GPU, New chart |

### RAG and agents

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Dify | `standard` | `dify` | 1.0.1 | In the catalog. License |
| Qdrant | `standard` | `qdrant` | 1.0.1 | In the catalog |
| Milvus | `standard` | `milvus-operator` | 1.0.1 | In the catalog. Operator |
| Langfuse | `standard` | `langfuse` | 1.0.1 | In the catalog. License: the images hold enterprise code, off without a key |
| Weaviate | `full` | `weaviate` | 17.9.1 | License |
| Chroma | `full` | `chromadb` | 0.2.2 |  |
| RAGFlow | `full` | `ragflow` |  | New chart |
| Onyx | `full` | `onyx` | 6.0.0 | License |
| Langflow | `full` | `langflow-ide` | 0.1.2 | Bitnami |
| Flowise | `full` | `flowise` | 6.0.0 | License |
| kagent | `full` | `kagent-crds`, `kagent` | 1.1.1 |  |
| LibreChat | `full` | `librechat` | 2.0.14 | Bitnami |
| Phoenix | `full` | `phoenix-helm` | 15.0.2 | License |

### Training and MLOps

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| JupyterHub | `standard` | `jupyterhub` | 1.0.1 | In the catalog |
| MLflow | `standard` | `mlflow` | 1.0.0 | In the catalog |
| Kubeflow Trainer | `standard` | `kubeflow-trainer` | 1.0.0 | In the catalog. Overlaps the GPU validation add-on |
| Kueue | `standard` | `kueue` | 1.0.0 | In the catalog |
| Slurm (Slinky) | `standard` | `slurm-operator`, `slurm` | 1.0.0 | In the catalog. Operator |
| Label Studio | `standard` | `label-studio` | 1.0.1 | In the catalog |
| Volcano | `full` | `volcano` | 1.16.1 |  |
| Flyte | `full` | `flyte-binary` | 2.0.60 |  |
| Katib | `full` | `katib` |  | New chart |
| Feast | `full` | `feast-feature-server` | 0.69.0 |  |
| ClearML | `full` | `clearml` | 7.15.0 | Bitnami, License |
| SkyPilot | `full` | `skypilot` | 0.15.0 |  |
| Fluid | `full` | `fluid` | 1.0.8 |  |
| JuiceFS | `full` | `juicefs-csi-driver` | 0.34.0 |  |

### Databases

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| PostgreSQL | `minimal` | `postgresql` | 1.0.0 | In the catalog |
| Valkey (Redis-compatible) | `minimal` | `valkey` | 1.0.1 | In the catalog |
| PostgreSQL HA | `standard` | `cloudnative-pg`, `postgresql-cluster` | 1.0.0 | In the catalog. Operator |
| MySQL HA | `standard` | `mysql-operator`, `mysql-cluster` | 1.0.0 | In the catalog. Operator |
| MariaDB | `minimal` | `mariadb` | 1.1.1 | In the catalog |
| MariaDB HA | `standard` | `mariadb-operator`, `mariadb-cluster` | 1.0.1 | In the catalog. Operator |
| MongoDB | `standard` | `mongodb-operator`, `mongodb-cluster` | 1.0.1 | In the catalog. Operator, License |
| ClickHouse | `standard` | `clickhouse`, `clickhouse-operator` | 1.0.1 | In the catalog. `clickhouse` is one server, without the operator |
| OpenSearch | `standard` | `opensearch-operator`, `opensearch-cluster` | 1.0.1 | In the catalog. Operator |
| pgAdmin | `standard` | `pgadmin` | 1.0.1 | In the catalog |
| Elastic Stack | `full` | `eck-operator`, `eck-stack` | 3.6.0, 0.21.0 | Operator, License |
| Neo4j | `full` | `neo4j` | 2026.11.0 | AGPL |
| Cassandra | `full` | `k8ssandra-operator` | 1.35.0 | Operator, Bitnami |
| YugabyteDB | `full` | `yugabyte` | 2026.1.3 | License |
| InfluxDB 3 | `full` | `influxdb3-core` | 0.2.0 | License |
| QuestDB | `full` | `questdb` | 1.0.29 |  |
| Meilisearch | `full` | `meilisearch` | 0.42.0 | License |

### Messaging and storage

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Kafka | `standard` | `strimzi-kafka-operator` | 1.0.0 | In the catalog. Operator |
| Kafka UI | `standard` | `kafka-ui` | 1.0.0 | In the catalog |
| RabbitMQ | `standard` | `rabbitmq-operator` | 1.0.1 | In the catalog. Operator |
| SeaweedFS (S3) | `standard` | `seaweedfs` | 1.0.1 | In the catalog |
| NATS | `full` | `nats` | 2.15.4 |  |
| Pulsar | `full` | `pulsar` | 4.8.0 |  |
| Debezium | `full` | `debezium-operator`, `debezium-platform` | 3.8.0 | Operator |
| EMQX (MQTT) | `full` | `emqx` | 5.8.9 | License |
| Velero | `full` | `velero` | 12.2.6 |  |

### Data and analytics

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Airflow | `standard` | `airflow` | 1.0.1 | In the catalog |
| Argo Workflows | `standard` | `argo-workflows`, `argo-events` | 1.0.0, 1.0.1 | In the catalog |
| Spark | `standard` | `spark-operator` | 1.0.0 | In the catalog. Operator |
| Flink | `standard` | `flink-operator` | 1.0.0 | In the catalog. Operator. Its webhook, which needs cert-manager, is off |
| Trino | `standard` | `trino` | 1.0.1 | In the catalog |
| Polaris (Iceberg catalog) | `standard` | `polaris` | 1.0.1 | In the catalog |
| Metabase | `standard` | `metabase` | 1.0.1 | In the catalog. AGPL |
| StarRocks | `full` | `kube-starrocks` | 1.11.8 | Operator |
| Superset | `full` | `superset` |  | New chart, The upstream chart is deprecated |
| Redash | `full` | `redash` | 5.0.0 |  |
| OpenMetadata | `full` | `openmetadata` | 2.1.2 |  |
| DataHub | `full` | `datahub` | 1.1.16 |  |
| Dagster | `full` | `dagster` | 1.13.35 | Bitnami |
| Prefect | `full` | `prefect-server`, `prefect-worker` | 2026.12.22183443 | Bitnami |
| Kestra | `full` | `kestra` | 2.1.0 |  |

### Development and CI/CD

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Gitea | `minimal` | `gitea` | 1.0.0 | In the catalog |
| Gitea Actions runner | `standard` | `gitea-actions` | 1.0.0 | In the catalog |
| Jenkins | `standard` | `jenkins` | 1.0.1 | In the catalog |
| SonarQube | `standard` | `sonarqube` | 1.0.0 | In the catalog. License: the image's code analyzers |
| Coder | `standard` | `coder` | 1.0.0 | In the catalog. AGPL, License: the image holds enterprise code |
| GitLab | `full` | `gitlab`, `gitlab-runner` | 10.7.0, 0.96.0 |  |
| GitHub Actions runners | `full` | `gha-runner-scale-set-controller`, `gha-runner-scale-set` | 0.15.1 |  |
| Nexus Repository | `full` | `nexus` |  | New chart |
| Backstage | `full` | `backstage` | 2.13.0 | Bitnami |
| Argo Rollouts | `full` | `argo-rollouts` | 2.44.2 |  |
| Selenium Grid | `full` | `selenium-grid` | 0.66.0 |  |
| k6 | `full` | `k6-operator` | 4.8.0 | Operator |
| Chaos Mesh | `full` | `chaos-mesh` | 2.8.10 |  |
| AWX | `full` | `awx-operator` | 3.2.1 | Operator |
| Dependency-Track | `full` | `dependency-track` | 2.12.0 |  |

### Platform, security and observability

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Web app | `minimal` | `web-app` | 1.0.1 | In the catalog |
| KEDA | `standard` | `keda` | 1.0.0 | In the catalog. Operator |
| OpenBao | `standard` | `openbao` | 1.0.1 | In the catalog |
| External Secrets | `standard` | `external-secrets` | 1.0.0 | In the catalog. Operator |
| Kyverno | `standard` | `kyverno`, `kyverno-policies` | 1.0.0 | In the catalog. Operator |
| Trivy Operator | `standard` | `trivy-operator` | 1.0.0 | In the catalog. Operator |
| OpenTelemetry Collector | `standard` | `opentelemetry-collector` | 1.0.0 | In the catalog |
| Tempo | `standard` | `tempo` | 1.0.1 | In the catalog. AGPL |
| Grafana | `standard` | `grafana` | 1.0.1 | In the catalog. AGPL |
| Uptime Kuma | `standard` | `uptime-kuma` | 1.0.1 | In the catalog |
| Knative | `full` | `knative-operator` | 1.24.2 | Operator |
| Kong | `full` | `kong` | 3.4.2 | Bitnami |
| Temporal | `full` | `temporal` | 1.10.0 |  |
| n8n | `full` | `n8n` | 2.1.0 | License |
| Falco | `full` | `falco` | 9.2.2 |  |
| SigNoz | `full` | `signoz` | 1.1.3 | License |
| OpenCost | `full` | `opencost` | 2.5.37 |  |
| Zabbix | `full` | `zabbix` | 8.0.2 | AGPL |

### Collaboration and business

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| WordPress | `minimal` | `wordpress` | 1.0.1 | In the catalog |
| Nextcloud | `standard` | `nextcloud` | 1.0.1 | In the catalog. AGPL |
| Collabora Online | `standard` | `collabora-online` | 1.0.1 | In the catalog. CODE, which its makers do not advise for production |
| Mattermost | `standard` | `mattermost` | 1.0.0 | In the catalog. AGPL. At most 250 users |
| Wiki.js | `standard` | `wikijs` | 1.0.0 | In the catalog. AGPL |
| OpenProject | `standard` | `openproject` | 1.0.1 | In the catalog. GPL |
| Zammad | `full` | `zammad` | 20.0.2 | AGPL |
| ERPNext | `full` | `erpnext` | 8.0.98 | GPL, Bitnami |
| Jitsi Meet | `full` | `jitsi-meet` | 3.17.0 | Needs UDP exposure |
| NetBox | `full` | `netbox` | 8.5.1 | Bitnami |

## Not in the catalog

| What | Why |
|---|---|
| Keycloak, Harbor, Argo CD, Prometheus, logging, cert-manager, GPU Operator | The platform has them as add-ons |
| Vault, Airbyte, CockroachDB, Dragonfly, Sentry, Outline | Their licenses limit offering them as a service |
| MinIO | Its charts have had no release since May 2025; use SeaweedFS |

## What has to change first

1. **Levels, when a cluster is created.** This repository has the levels: `catalog/levels.yaml` and
   the add-on's value `level`. The console's create form has to offer them, and
   petasus-resource-manager to give the value to the add-on, with `imageRegistry` and
   `gpu.enabled`. Its code did not install the add-on yet when this was written.
2. **Long first starts.** The console calls a release failed when its resources are not ready in 15
   minutes (ks-controller-manager's `readyTimeout`), whatever the task's `timeout` says. The task
   recovers by itself, but a large model takes longer than that. The release should take its limit
   from the task.

## Order of work

`minimal` and `standard` are done. `full` comes one area at a time, as users ask for it: first the
Helm apps that templates install, then the templates.
