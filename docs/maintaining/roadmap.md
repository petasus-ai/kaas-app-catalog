# Catalog roadmap

What the catalog should hold next, as a stack template or as a Helm app, and at which level a
cluster gets it.

The entries marked "In the catalog" exist, which is all of `minimal` and `standard`, and nearly all of
`full`. The others are candidates, not a promise: their notes say what is in the way. What was looked at
and turned down is under [Not in the catalog](#not-in-the-catalog).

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

A cluster gets one level, chosen when it is created, up to the site's own. Without a choice it gets the
site's. Each level holds the ones before it.

| Level | For | Templates | Helm apps |
|---|---|---|---|
| `minimal` | Small or closed sites: the basics and one example of each kind | 4 | 9 |
| `standard` | Most clusters, and the default | 28 | 77 |
| `full` | Sites that want everything | 35 | 116 |

- **The templates make the level.** A chart that templates install is at the lowest level of those
  templates. A Helm app that no template installs is never `minimal`: it is `standard` when many
  clusters want it, else `full`.
- The counts are of what is in the catalog. They include the levels before, and the entries that need a GPU. An app is one row of the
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
| LLM gateway with tracing | `standard` | AI | `postgresql-cluster` (twice), `valkey-cluster`, `object-storage`, `clickhouse`, `langfuse`, `litellm` | PostgreSQL HA | Database, cache, S3 and ClickHouse addresses → Langfuse; Langfuse URL and key Secret → LiteLLM | In the catalog. `clickhouse` is one server and needs no operator |
| RAG app platform | `standard` | AI | `postgresql-cluster`, `valkey`, `qdrant`, `seaweedfs`, `dify` | PostgreSQL HA | Database, cache, vector store and S3 addresses → Dify | In the catalog. License |
| ML workbench | `standard` | AI | `postgresql-cluster`, `seaweedfs`, `mlflow`, `jupyterhub` | PostgreSQL HA | Database and S3 → MLflow; MLflow URL → every notebook | In the catalog |
| Training platform | `standard` | AI | `kueue`, `kubeflow-trainer`, `postgresql-cluster`, `seaweedfs`, `mlflow` | PostgreSQL HA | Queue name → training runtimes; MLflow URL and S3 → training jobs | In the catalog. GPU |
| Distributed inference | `standard` | AI | `kai-scheduler`, `grove`, `dynamo`, `dynamo-model`, `postgresql-cluster`, `litellm` | PostgreSQL HA | Queue and scheduler names → Dynamo and the model; model address → LiteLLM | In the catalog. GPU. KAI 0.19.1 and Grove 0.2.1-beta1, which Dynamo 1.8.0 names |
| Distributed inference base | `standard` | AI | `kai-scheduler`, `grove`, `dynamo` |  | Scheduler name → Grove; scheduler and Grove → Dynamo | In the catalog. GPU. The same three as above, without a model |
| Slurm cluster | `standard` | AI | `mariadb`, `slurm-operator`, `slurm` |  | Accounting database address and Secret name → Slurm | In the catalog. Slinky, the Slurm project for Kubernetes. Takes the single MariaDB, so it needs no operator first |
| Lakehouse | `standard` | Data | `postgresql-cluster` (twice), `seaweedfs`, `polaris`, `trino`, `metabase` | PostgreSQL HA | S3 → Polaris and Trino; catalog URL → Trino; Trino URL → Metabase | In the catalog |
| Streaming analytics | `standard` | Data | `kafka-ui`, `clickhouse` | Kafka, Flink | Kafka bootstrap servers → Kafka UI, Flink and ClickHouse; ClickHouse address → the job that makes its tables | In the catalog. The Kafka cluster and the Flink job are manifest tasks |
| CI/CD suite | `standard` | DevOps | `postgresql-cluster` (twice), `sonarqube`, `gitea`, `gitea-actions` | PostgreSQL HA | Database → Gitea and SonarQube; Gitea URL and runner token Secret → runner; SonarQube URL → pipelines | In the catalog. Holds the Git server: a cluster takes one of the two |
| Secret management | `standard` | Security | `openbao`, `external-secrets` |  | OpenBao address and role → the cluster secret store (manifest) | In the catalog. OpenBao initializes and unseals itself; the guide says how to move to a seal outside the cluster |
| Distributed tracing | `standard` | Observability | `seaweedfs`, `tempo`, `opentelemetry-collector`, `grafana` |  | S3 → Tempo; Tempo address → collector and Grafana | In the catalog |
| File sharing and office | `standard` | Collaboration | `postgresql-cluster`, `valkey`, `seaweedfs`, `collabora-online`, `nextcloud` | PostgreSQL HA | Database, cache and S3 → Nextcloud; Collabora URL → Nextcloud | In the catalog |
| Customer support | `standard` | Web | `postgresql-cluster` (twice), `zammad`, `metabase` | PostgreSQL HA | Ticket database → Zammad; its read-only user's name and password Secret → Metabase | In the catalog. Zammad AGPL-3.0; without Elasticsearch, so no search in the texts of messages |
| ERP with analytics | `standard` | Web | `mariadb`, `postgresql-cluster`, `erpnext`, `superset` | PostgreSQL HA | Database → ERPNext; the read-only user's name and password Secret of ERPNext's MariaDB → Superset | In the catalog. ERPNext GPL-3.0; its MariaDB is one server; Superset below a path is a beta of its makers |
| IoT monitoring | `standard` | Data | `nats`, `influxdb3-core`, `grafana` |  | NATS address and password Secret → the pod beside InfluxDB that writes the messages; InfluxDB URL and token Secret → Grafana | In the catalog. MQTT over WebSocket through the gateway |
| Infrastructure monitoring | `standard` | Platform | `postgresql-cluster` (twice), `netbox`, `zabbix`, `grafana` | PostgreSQL HA | NetBox's URL and read-only token Secret → Zabbix, which imports its hosts; the read-only user of Zabbix's database → Grafana | In the catalog. For the customer's network, not for the cluster |
| Voice assistant | `standard` | AI | `postgresql-cluster` (twice), `valkey`, `whisper`, `litellm`, `open-webui` | PostgreSQL HA | Whisper's address, model and key Secret → LiteLLM; LiteLLM's → Open WebUI, for speech and for chats | In the catalog. No language model included: a provider's, or the app `ollama` in the same project |
| Document Q&A | `standard` | AI | `vllm`, `tei`, `ragflow` | NVIDIA GPU | Address, model and key Secret of vLLM and of TEI → RAGFlow, which gives them to every account | In the catalog. Needs a GPU and the Pod Security level `baseline`. No reranking: TEI and RAGFlow speak different forms of it |
| Data analytics | `standard` | Data | `postgresql-cluster` (twice), `clickhouse`, `dagster`, `superset` | PostgreSQL HA | Databases → Dagster and Superset; ClickHouse address and Secret names → Dagster (writes) and Superset (reads) | In the catalog. Dagster has no sign-in, so no route. Superset gets its ClickHouse driver from PyPI or a mirror at each start |
| Event-driven app | `standard` | Platform | `postgresql-cluster`, `temporal`, `web-app` | Kafka, PostgreSQL HA | Kafka's and Temporal's addresses, the database's Secret name → web app and worker | In the catalog. The example to copy for apps that events drive |
| Team collaboration | `standard` | Web | `postgresql-cluster` (twice), `mattermost`, `openproject`, `jitsi-meet` | PostgreSQL HA | Slash commands of Mattermost → the program `chat-commands` → OpenProject's API with a user's key, and Jitsi Meet's rooms with a signed token; OpenProject's webhooks → Mattermost | In the catalog. HTTPS for the meetings; a UDP port from outside for three or more people. Mattermost's image is for amd64 only |
| Developer portal | `standard` | DevOps | `postgresql-cluster` (twice), `gitea`, `backstage` | PostgreSQL HA | Database addresses and Secret names → Gitea, Backstage; Gitea's address, repositories and accounts → Backstage | In the catalog. Backstage's demonstration image: a sign-in with Gitea in front, one user behind it. Needs HTTPS |
| Model serving | `standard` | AI | `postgresql-cluster`, `seaweedfs`, `mlflow` | PostgreSQL HA, KServe (`kserve-crd`, `kserve-resources`) | PostgreSQL and S3 addresses and Secrets → MLflow; MLflow's address and its programs' Secret → KServe's storage container, for `models:/<name>/<version>`; the model's Service → the gateway that asks for a key | In the catalog. No scaling to zero, which needs Knative |
| Vision training | `standard` | AI | `postgresql-cluster`, `mongodb-cluster`, `seaweedfs`, `label-studio`, `clearml` | PostgreSQL HA, MongoDB operator | Database and S3 addresses and Secret names → Label Studio, ClearML; the bucket of images and labels → the user's program → a ClearML dataset | In the catalog. Pod Security level `baseline`, for ClearML's image. A person connects the bucket in Label Studio, with the store's keys |
| Agent builder | `full` | AI | `postgresql-cluster` (twice), `valkey`, `qdrant`, `litellm`, `langflow-ide` | PostgreSQL HA | Database → LiteLLM and Langflow; LiteLLM URL and Qdrant address → Langflow | In the catalog |
| Experiment tracking | `full` | AI | `mongodb-cluster`, `seaweedfs`, `clearml` | MongoDB | Database and S3 addresses, Secret names → ClearML | In the catalog. SSPL: ClearML itself, and MongoDB. Needs the Pod Security level `baseline` |
| ML pipelines | `full` | AI | `postgresql-cluster`, `seaweedfs`, `mlflow`, `argo-workflows` | PostgreSQL HA | S3 → artifact store of Argo Workflows and MLflow; MLflow URL → workflows | In the catalog |
| Data pipelines | `full` | Data | `postgresql-cluster` (twice), `seaweedfs`, `polaris`, `airflow` | PostgreSQL HA, Spark | Database → Airflow and Polaris; S3 and catalog URL → Airflow and Spark jobs | In the catalog. Without Valkey: Airflow starts a pod for each task and needs no queue |
| Change data capture | `full` | Data | `clickhouse` | PostgreSQL HA, Kafka, Debezium | Source database → Debezium; Kafka bootstrap servers → Debezium and ClickHouse | In the catalog. ClickHouse is one server and needs no operator. The source is a sample until a parameter names another PostgreSQL |
| Data catalog | `full` | Data | `postgresql-cluster`, `datahub` | PostgreSQL HA | Database → DataHub | In the catalog. DataHub, as OpenMetadata's license forbids to offer it as a service. DataHub brings its search and its queue |
| Supply chain security | `full` | Security | `postgresql-cluster`, `dependency-track`, `trivy-operator` | PostgreSQL HA | Database → Dependency-Track; Dependency-Track URL and key Secret → a job that sends it Trivy's lists | In the catalog |

Most templates with a web page also end with a route on the shared gateway, as the Git server does.

## Helm apps

Notes:

- **Bitnami**: the chart depends on Bitnami charts, which the catalog does not carry. Take them out
  and use `postgresql` or `valkey`.
- For an app in the catalog, **Version** is that of the catalog's own chart. The version of the software
  is in [Helm apps](../apps.md), and that of the chart of others in it in `NOTICE`.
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
| vLLM | `minimal` | `vllm` | 1.6.0 | In the catalog. GPU |
| LiteLLM gateway | `minimal` | `litellm` | 1.4.4 | In the catalog. The official image without its enterprise code, and it follows no redirects of models and has no pass-throughs (`images/litellm`) |
| Open WebUI | `minimal` | `open-webui` | 1.0.0 | In the catalog. Its name and logo may not be changed |
| Ollama | `standard` | `ollama` | 1.0.1 | In the catalog. GPU, but runs without one |
| Ray | `standard` | `kuberay-operator`, `ray-cluster` | 1.0.0, 1.1.0 | In the catalog. Operator. GPU, but runs without one |
| KAI Scheduler | `standard` | `kai-scheduler` | 1.2.0 | In the catalog. GPU |
| Grove | `standard` | `grove` | 1.0.0 | In the catalog. GPU, Beta |
| NVIDIA Dynamo | `standard` | `dynamo`, `dynamo-model` | 1.0.1, 1.4.0 | In the catalog. GPU, Operator |
| KServe | `standard` | `kserve-crd`, `kserve-resources` | 1.0.0 | In the catalog. Operator. Makes its own certificate, so it needs no cert-manager |
| llm-d | `full` | `llm-d` | 1.1.0 | In the catalog. GPU. One chart: vLLM servers and llm-d's router. Two of the three charts of the project need Bitnami's, and the third is no longer kept up |
| KubeAI | `full` | `kubeai` | 1.1.0 | In the catalog. GPU, Operator. No sign-in |
| ComfyUI | `full` | `comfyui` | 1.0.0 | In the catalog. GPU, GPL. Chart of our own. No sign-in |
| Embeddings and reranking (TEI) | `standard` | `tei` | 1.0.0 | In the catalog. GPU, but runs without one. Chart of our own |
| Speech to text (Whisper) | `standard` | `whisper` | 1.0.1 | In the catalog. GPU, but runs without one. Chart of our own |

### RAG and agents

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Dify | `standard` | `dify` | 1.1.0 | In the catalog. License |
| Qdrant | `standard` | `qdrant` | 1.0.1 | In the catalog |
| Milvus | `standard` | `milvus-operator` | 1.0.1 | In the catalog. Operator |
| Langfuse | `standard` | `langfuse` | 1.2.0 | In the catalog. License: the images hold enterprise code, off without a key |
| Weaviate | `full` | `weaviate` | 1.0.0 | In the catalog. Chart of our own: the published one has fixed names and a privileged init container |
| Chroma | `full` | `chromadb` | 1.0.0 | In the catalog. Chart of our own, with nginx that asks for the key, as Chroma has no sign-in |
| RAGFlow | `standard` | `ragflow` | 1.1.0 | In the catalog. Chart of our own. Needs the Pod Security level `baseline` |
| Onyx | `full` | `onyx` | 1.1.0 | In the catalog. Chart of our own. License: the images hold code of the Enterprise Edition too; the server's is hidden, and the page uses a few helpers of it |
| Langflow | `full` | `langflow-ide` | 1.1.0 | In the catalog. Chart of our own |
| kagent | `full` | `kagent-crds`, `kagent` | 1.0.0, 1.1.0 | In the catalog. Operator. No sign-in. Version 0.10: from 1.0 on it needs feature gates of the API server |
| LibreChat | `full` | `librechat` | 1.0.0 | In the catalog. Chart of our own. SSPL: its MongoDB |

### Training and MLOps

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| JupyterHub | `standard` | `jupyterhub` | 1.0.1 | In the catalog |
| MLflow | `standard` | `mlflow` | 1.0.0 | In the catalog |
| Kubeflow Trainer | `standard` | `kubeflow-trainer` | 1.1.0 | In the catalog. Overlaps the GPU validation add-on |
| Kueue | `standard` | `kueue` | 1.1.0 | In the catalog |
| Slurm (Slinky) | `standard` | `slurm-operator`, `slurm` | 1.0.0, 1.1.0 | In the catalog. Operator |
| Label Studio | `standard` | `label-studio` | 1.1.0 | In the catalog |
| Volcano | `full` | `volcano` | 1.1.0 | In the catalog. Operator |
| Flyte | `full` | `flyte-binary` | 1.1.0 | In the catalog. Flyte 2 without its web console, whose license forbids to offer it as a service |
| ClearML | `standard` | `clearml` | 1.1.0 | In the catalog. SSPL: ClearML itself, and its MongoDB. Chart of our own, with OpenSearch in place of Elasticsearch. Needs the Pod Security level `baseline` |
| Feast | `full` | `feast-feature-server` | 1.1.0 | In the catalog. Chart of our own |
| SkyPilot | `full` | `skypilot` | 1.0.0 | In the catalog. License: the image holds command line tools of clouds under their own terms |
| Fluid | `full` | `fluid` | 1.0.8 | Its images are for amd64 alone, and there was no amd64 cluster to try it on |
| JuiceFS | `full` | `juicefs-csi-driver` | 1.0.0 | In the catalog. Needs the Pod Security level `privileged` |

### Databases

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| PostgreSQL | `minimal` | `postgresql` | 1.1.0 | In the catalog |
| Valkey (Redis-compatible) | `minimal` | `valkey` | 1.1.0 | In the catalog |
| Valkey HA | `standard` | `valkey-cluster` | 1.0.1 | In the catalog. Chart of our own, with Valkey's Sentinel and HAProxy. Without an operator |
| PostgreSQL HA | `standard` | `cloudnative-pg`, `postgresql-cluster` | 1.0.0, 1.1.2 | In the catalog. Operator |
| MySQL HA | `standard` | `mysql-operator`, `mysql-cluster` | 1.0.0, 1.1.0 | In the catalog. Operator |
| MariaDB | `minimal` | `mariadb` | 1.2.0 | In the catalog |
| MariaDB HA | `standard` | `mariadb-operator`, `mariadb-cluster` | 1.0.1, 1.1.0 | In the catalog. Operator |
| MongoDB | `standard` | `mongodb-operator`, `mongodb-cluster` | 1.0.1, 1.1.0 | In the catalog. Operator, License |
| ClickHouse | `standard` | `clickhouse` | 1.1.0 | In the catalog. One server, without the operator |
| ClickHouse HA | `standard` | `clickhouse-operator`, `clickhouse-cluster` | 1.0.1, 1.0.0 | In the catalog. Operator. Its Keepers run from the servers' image |
| OpenSearch | `standard` | `opensearch-operator`, `opensearch-cluster` | 1.0.1, 1.2.0 | In the catalog. Operator |
| pgAdmin | `standard` | `pgadmin` | 1.0.1 | In the catalog |
| Neo4j | `full` | `neo4j` | 1.0.0 | In the catalog. GPL. Chart of our own. License: the image holds parts that are not open source; the web page among them is off |
| Cassandra | `full` | `k8ssandra-operator` | 1.0.0 | In the catalog. Operator |
| YugabyteDB | `full` | `yugabyte` | 1.0.0 | In the catalog. Chart of our own, as the official one has no license |
| InfluxDB 3 | `standard` | `influxdb3-core` | 1.0.1 | In the catalog. The Core edition |
| QuestDB | `full` | `questdb` | 1.0.0 | In the catalog |
| Meilisearch | `full` | `meilisearch` | 1.0.0 | In the catalog. The Community Edition |

### Messaging and storage

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Kafka | `standard` | `strimzi-kafka-operator`, `kafka-cluster` | 1.0.0, 1.0.0 | In the catalog. Operator |
| Kafka UI | `standard` | `kafka-ui` | 1.1.0 | In the catalog |
| RabbitMQ | `standard` | `rabbitmq-operator`, `rabbitmq-cluster` | 1.0.1, 1.0.0 | In the catalog. Operator |
| SeaweedFS (S3) | `standard` | `seaweedfs` | 1.1.0 | In the catalog |
| NATS | `standard` | `nats` | 1.0.1 | In the catalog. One server or three, with JetStream |
| Pulsar | `full` | `pulsar` | 1.0.0 | In the catalog. Standalone by default |
| Debezium | `full` | `debezium-operator` | 1.0.0 | In the catalog. Operator. Without its web console, whose images are for amd64 alone and which has no sign-in by itself |
| Velero | `minimal` | `velero` | 1.0.0 | In the catalog, on every cluster: the console's page Backup installs it. Backs up to S3; the volumes too with its node agent, which is off by default |

### Data and analytics

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Airflow | `standard` | `airflow` | 1.1.0 | In the catalog |
| Argo Workflows | `standard` | `argo-workflows`, `argo-events` | 1.0.0, 1.0.1 | In the catalog |
| Spark | `standard` | `spark-operator` | 1.0.0 | In the catalog. Operator |
| Flink | `standard` | `flink-operator` | 1.0.0 | In the catalog. Operator. Its webhook, which needs cert-manager, is off |
| Trino | `standard` | `trino` | 1.0.1 | In the catalog |
| Polaris (Iceberg catalog) | `standard` | `polaris` | 1.1.0 | In the catalog |
| Metabase | `standard` | `metabase` | 1.1.0 | In the catalog. AGPL |
| StarRocks | `full` | `kube-starrocks` | 1.0.0 | In the catalog. Operator. Its clusters need the Pod Security level `baseline` |
| Superset | `standard` | `superset` | 1.1.0 | In the catalog. Chart of our own |
| Redash | `full` | `redash` | 1.1.0 | In the catalog. Chart of our own. License: the image holds database drivers of Microsoft and Databricks under their own terms |
| DataHub | `full` | `datahub` | 1.1.0 | In the catalog. Chart of our own, with a small OpenSearch and Kafka in it |
| Dagster | `standard` | `dagster` | 1.1.0 | In the catalog. No sign-in |
| Prefect | `full` | `prefect-server`, `prefect-worker` | 1.1.0, 1.0.0 | In the catalog. Charts of our own |
| Kestra | `full` | `kestra` | 1.1.0 | In the catalog. Chart of our own. Fetches plugins from the Internet |

### Development and CI/CD

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Gitea | `minimal` | `gitea` | 1.0.0 | In the catalog |
| Gitea Actions runner | `standard` | `gitea-actions` | 1.0.0 | In the catalog |
| Jenkins | `standard` | `jenkins` | 1.0.1 | In the catalog |
| SonarQube | `standard` | `sonarqube` | 1.1.0 | In the catalog. License: the image's code analyzers |
| Coder | `standard` | `coder` | 1.1.0 | In the catalog. AGPL, License: the image holds enterprise code |
| GitLab | `full` | `gitlab`, `gitlab-runner` | 1.1.0, 1.0.0 | In the catalog. Community Edition |
| GitHub Actions runners | `full` | `gha-runner-scale-set-controller`, `gha-runner-scale-set` | 1.0.0 | In the catalog. Operator |
| Backstage | `standard` | `backstage` | 1.1.0 | In the catalog. The official image, meant for trying it out; all who reach it are guests |
| Argo Rollouts | `full` | `argo-rollouts` | 1.0.0 | In the catalog. Operator |
| Selenium Grid | `full` | `selenium-grid` | 1.0.0 | In the catalog |
| k6 | `full` | `k6-operator` | 1.0.0 | In the catalog. Operator. AGPL: k6 itself, which the tests run |
| Chaos Mesh | `full` | `chaos-mesh` | 1.0.0 | In the catalog. Operator. Needs the Pod Security level `privileged` |
| Dependency-Track | `full` | `dependency-track` | 1.1.0 | In the catalog. Chart of our own |

### Platform, security and observability

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| Web app | `minimal` | `web-app` | 1.0.2 | In the catalog |
| KEDA | `standard` | `keda` | 1.0.0 | In the catalog. Operator |
| OpenBao | `standard` | `openbao` | 1.0.1 | In the catalog |
| External Secrets | `standard` | `external-secrets` | 1.0.0 | In the catalog. Operator |
| Kyverno | `standard` | `kyverno`, `kyverno-policies` | 1.0.0 | In the catalog. Operator |
| Trivy Operator | `standard` | `trivy-operator` | 1.0.0 | In the catalog. Operator |
| OpenTelemetry Collector | `standard` | `opentelemetry-collector` | 1.0.0 | In the catalog |
| Tempo | `standard` | `tempo` | 1.0.1 | In the catalog. AGPL |
| Grafana | `standard` | `grafana` | 1.0.1 | In the catalog. AGPL |
| Uptime Kuma | `standard` | `uptime-kuma` | 1.0.1 | In the catalog |
| Knative | `full` | `knative-operator`, `knative-serving` | 1.1.0, 1.1.0 | In the catalog. Operator. Serving needs Kubernetes 1.35 |
| Kong | `full` | `kong` | 1.0.0 | In the catalog. Without a database |
| Temporal | `standard` | `temporal` | 1.1.0 | In the catalog. Chart of our own |
| Falco | `full` | `falco` | 1.0.0 | In the catalog. Needs the Pod Security level `privileged` |
| SigNoz | `full` | `signoz` | 1.1.0 | In the catalog. Chart of our own, with the community image. The collector is AGPL |
| OpenCost | `full` | `opencost` | 1.0.0 | In the catalog. Without Prometheus. No sign-in |
| Zabbix | `standard` | `zabbix` | 1.1.0 | In the catalog. AGPL. Chart of our own |

### Collaboration and business

| App | Level | Charts | Version | Notes |
|---|---|---|---|---|
| WordPress | `minimal` | `wordpress` | 1.0.1 | In the catalog |
| Nextcloud | `standard` | `nextcloud` | 1.1.0 | In the catalog. AGPL |
| Collabora Online | `standard` | `collabora-online` | 1.0.1 | In the catalog. CODE, which its makers do not advise for production |
| Mattermost | `standard` | `mattermost` | 1.1.0 | In the catalog. AGPL. At most 250 users |
| Wiki.js | `standard` | `wikijs` | 1.1.0 | In the catalog. AGPL |
| OpenProject | `standard` | `openproject` | 1.1.0 | In the catalog. GPL |
| Zammad | `standard` | `zammad` | 1.1.0 | In the catalog. AGPL. Chart of our own |
| ERPNext | `standard` | `erpnext` | 1.1.0 | In the catalog. GPL. Chart of our own |
| Jitsi Meet | `standard` | `jitsi-meet` | 1.0.1 | In the catalog. Chart of our own. Needs a UDP port from outside |
| NetBox | `standard` | `netbox` | 1.1.0 | In the catalog. Chart of our own |

## Not in the catalog

| What | Why |
|---|---|
| Keycloak, Harbor, Argo CD, Prometheus, logging, cert-manager, GPU Operator | The platform has them as add-ons |
| Vault, Airbyte, CockroachDB, Dragonfly, Sentry, Outline | Their licenses limit offering them as a service |
| MinIO | Its charts have had no release since May 2025; use SeaweedFS |
| Elastic Stack | The Elastic License 2.0 forbids to offer it as a service, and the operator has no other edition; use OpenSearch |
| EMQX | The Business Source License from 5.9 on, which forbids to offer it as a service, and parts of 5.8 under it too; NATS has MQTT |
| OpenMetadata | Its web page and its connectors are under the Collate Community License, which forbids a service that competes; use DataHub |
| Katib | Deprecated by its makers; its successor is part of Kubeflow Trainer |
| NVIDIA NIM Operator | Its chart, its image and the NIMs it runs need a subscription to NVIDIA AI Enterprise |
| Nexus Repository | The license of the Community Edition forbids to host it for others, and its open part gets no updates any more |
| AWX | No release since July 2024 |
| n8n | The Sustainable Use License allows internal use alone, and forbids to provide it to others for money |
| Flowise | Its sign-in is under a commercial license that wants a subscription in production, and there is no edition without it |
| Phoenix | The Elastic License 2.0 forbids to offer it as a service; use Langfuse |

## What has to change first

**Long first starts.** The console calls a release failed when its resources are not ready in 15
minutes (ks-controller-manager's `readyTimeout`), whatever the task's `timeout` says. The task
recovers by itself, but a large model takes longer than that. A chart can now ask for more with the
annotation `catalog.petasus.io/ready-timeout`; `vllm` and the models made from it do. The other charts
that load models (`dynamo-model`, `ollama`, `comfyui`) should get it with their next version.

## Order of work

`minimal`, `standard` and `full` are done but for the entries above without "In the catalog".
