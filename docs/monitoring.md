# Monitoring the apps

The apps below give their metrics to the Prometheus of the cluster by themselves, and the platform has a dashboard
template for each. Install the app, then make a dashboard in its project: **Monitoring & Alerting** >
**Custom Monitoring** > **Create**, and choose the template. The first numbers come within one or two minutes, and those
that count over an hour or a day fill slowly.

An app makes a ServiceMonitor or a PodMonitor for that, which tells Prometheus where to ask, if the cluster knows these
kinds. If the monitoring was installed after the app, upgrade the app once. `metrics.enabled: false` in the values of an
app turns its metrics off.

## Databases and storage

| App | Template | To know |
|---|---|---|
| `postgresql` | PostgreSQL | |
| `postgresql-cluster` | PostgreSQL | One exporter for all the nodes, with a user `metrics` of its own that may read the statistics |
| `mariadb` | MySQL | |
| `mariadb-cluster` | MySQL | One exporter for all the nodes, with a user `metrics` of its own that may read, and change nothing |
| `mysql-cluster` | MySQL | |
| `mongodb-cluster` | MongoDB | |
| `valkey` | Redis | |
| `clickhouse` | ClickHouse | |
| `clickhouse-cluster` | ClickHouse | The servers and the Keepers |
| `seaweedfs` | SeaweedFS | |
| `opensearch-cluster` | OpenSearch | By a plugin that comes with the app: see below |

The apps that bring a database of their own, such as `airflow`, `gitlab` or `langfuse`, have the metrics of that database
too. Turn them off under the name of the database: `postgresql: {metrics: {enabled: false}}`.

**An upgrade from a version without metrics restarts the database once**, as the exporter is a container of its pod. A
cluster restarts its nodes one by one. `postgresql-cluster` and `mariadb-cluster` do not restart for it: their exporter
is a pod of its own.

**The queries that take the most time** are off. `metrics.queries: true` counts them, in the apps for PostgreSQL,
MariaDB and MySQL. The metrics then hold the texts of the queries, without their values, and whoever reaches the
exporter's port may read them.

**OpenSearch** gives its metrics by a plugin that its image lacks. The app `opensearch-cluster` brings it from version 1.2.0
on, and downloads nothing. The plugin is made for one version of OpenSearch: with another `image.tag` than the app's, there
are no metrics. Prometheus signs in as the user `<release>-metrics`, who cannot read any document. After an install, and
above all when the app is installed again, the operator may take some minutes to make this user, and the numbers start then.

## AI

| App | Template | To know |
|---|---|---|
| `litellm` | LiteLLM | A key that may read the metrics only, in the Secret `<release>-metrics-key` |
| `vllm` | vLLM | |
| `kubeai` | vLLM | The models that run on vLLM |
| `llm-d` | llm-d, vLLM | |
| `dynamo-model` | NVIDIA Dynamo | |
| `ray-cluster` | Ray | Ray gives its metrics without the token. A cluster that runs keeps its pods at an upgrade: delete them for the new ones to have the metrics, which loses the actors and jobs |

## Jobs

| App | Template | To know |
|---|---|---|
| `kueue` | Kueue | A dashboard of the cluster |
| `volcano` | Volcano | A dashboard of the cluster |
| `kai-scheduler` | KAI Scheduler | A dashboard of the cluster. The template is made for KAI Scheduler 0.22, and this app is 0.19: more than half of its charts stay empty |
| `kubeflow-trainer` | Kubeflow Trainer | Install it in the project `kubeflow-system`, where the charts about the controllers look for them |
| `slurm` | Slurm (Slinky) | |

`kafka-ui` gives the metrics of its Java and its web server, for the template Spring Boot.

## Messages

| App | Template | To know |
|---|---|---|
| `rabbitmq-cluster` | RabbitMQ | The numbers of each queue too. With very many queues, `metrics.queues: false` leaves them out |
| `kafka-cluster` | Kafka | The nodes, and how far behind each consumer group is |

### Kafka in the stacks

The stacks `change-data-capture`, `event-driven-app` and `streaming-analytics` have Kafka give its metrics. One step is
left, as a stack cannot ask whether the cluster knows the kind: make a PodMonitor in the project of the stack, for the
template Kafka.

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PodMonitor
metadata:
  name: kafka
  namespace: streaming-analytics
spec:
  selector:
    matchExpressions:
    - {key: strimzi.io/kind, operator: In, values: [Kafka]}
  podMetricsEndpoints:
  - port: tcp-prometheus
    path: /metrics
    interval: 30s
```

## Knative

`knative-serving` has the pods of each Knative Service count their requests, for the template HTTP Services. The pods are in
the projects of those who made the services, so each such project needs a PodMonitor of its own:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: PodMonitor
metadata:
  name: knative
  namespace: team-a
spec:
  selector:
    matchExpressions:
    - {key: serving.knative.dev/service, operator: Exists}
  podMetricsEndpoints:
  - port: http-usermetric
    path: /metrics
    interval: 30s
```

A service that is scaled down to no pod gives no numbers until its next request. **An upgrade from a version without
metrics, 1.0.0, replaces the pods of all services**, the new one first.

## Custom resources of an operator

The apps `rabbitmq-cluster`, `kafka-cluster` and `clickhouse-cluster` make a cluster with its monitor. What an operator makes
from a resource of your own is yours to monitor, with a monitor in the project of its pods: Prometheus
gives the metrics the project of the monitor.

| App | What to do |
|---|---|
| `milvus-operator` | The operator makes a PodMonitor for each Milvus by itself, for the template Milvus |
| `rabbitmq-operator` | A PodMonitor for the port `prometheus` of the pods with the label `app.kubernetes.io/component: rabbitmq`, for the template RabbitMQ. It needs two endpoints: `/metrics`, and `/metrics/detailed` with the parameter `family` (`queue_coarse_metrics` and `queue_metrics`), for the charts by queue |
| `strimzi-kafka-operator` | In the Kafka, `metricsConfig` with the rules in `charts/kafka-cluster/files/metrics.yml`, and `extraMetrics` for the consumer groups. Then the PodMonitor under Kafka in the stacks, above |
| `clickhouse-operator` | In the ClickHouseInstallation, a file in `config.d` with ClickHouse's `<prometheus>` endpoint, and a PodMonitor for its port; the same for the Keepers |

## When a dashboard stays empty

1. Look for the monitor: `kubectl get servicemonitors,podmonitors -n <project>`. If there is none, upgrade the app.
2. A NetworkPolicy of your own has to let in the pods of `monitoring-system` with the label
   `app.kubernetes.io/name: prometheus`. Those of the apps do. If your Prometheus is in another project, name it in
   `metrics.prometheusProject` of the apps that have this value.
3. Kueue and Kubeflow Trainer ask who reads their metrics: the service account of Prometheus needs the right to `get` the
   URL `/metrics`. The Prometheus of the platform has it.
