# kaas-catalog

The App Catalog of Petasus Kubernetes: example stack templates, and the Helm apps they install,
which a cluster's App Store has from the start. A user installs a template as it is, or copies
it and changes the copy: writing a stack template from nothing is hard, and an example that
works on the cluster is the place to start.

The catalog is an add-on of its own, apart from the console (the release `ks-core`): its own
repository, version and upgrades. petasus-resource-manager installs it on a Petasus Kubernetes
cluster when the site turns it on.

## What it holds

| Template | Apps | What it shows |
|---|---|---|
| `git-server-1.0.5` | `postgresql` 1.1.1, `gitea` 1.0.1 | Tasks in order, one task's outputs as the next one's values, a manifest task (a route). A Git server inside the cluster for Git-based apps and the Git tasks of stacks. |
| `three-tier-web-app-1.0.6` | `postgresql` 1.1.1, `valkey` 1.1.1, `web-app` 1.0.3 | Two tasks side by side, and a third that takes the outputs of both. The one to copy for your own application: it runs a small sample until the copy sets an image. |
| `llm-chat-1.0.25` | `postgresql` (twice) 1.1.1, `valkey` 1.1.1, `vllm` 1.9.3, `litellm` 1.4.10, `open-webui` 1.0.1 | A longer chain with a GPU: a model served by vLLM, LiteLLM as the gateway in front of it, and Open WebUI to chat with it. |
| `llm-chat-cpu-1.0.2` | `postgresql` (twice) 1.1.1, `valkey` 1.1.1, `llama-cpp` 1.0.1, `litellm` 1.4.10, `open-webui` 1.0.1 | The same chain without a GPU: llama.cpp runs a small model on processors, in one of two sizes that a parameter chooses, and Open WebUI asks it for nothing but the answer. |
| `wordpress-1.0.7` | `mariadb` 1.2.1, `wordpress` 1.0.2 | The one that needs nothing of the cluster but storage, and so the one to try a new cluster with. A WordPress site on nginx and PHP-FPM, at an IP address of its own where a Service Hub gives one, else at a port of the nodes. |
| `cicd-suite-1.0.8` | `postgresql-cluster` (twice) 1.1.3, `sonarqube` 1.1.1, `gitea` 1.0.1, `gitea-actions` 1.0.1 | A Secret that two apps share and nobody makes by hand, one hostname for two apps, and one app's token handed to another's jobs. A Git server that runs workflows and checks code. |
| `distributed-inference-1.0.24` | `kai-scheduler` 1.2.1, `grove` 1.0.1, `dynamo` 1.0.2, `dynamo-model` 1.6.2, `postgresql-cluster` 1.1.3, `litellm` 1.4.10 | Three operators for the whole cluster that work together, and a model on several GPUs: Dynamo splits it into prefill and decode workers, Grove runs them as one unit, KAI Scheduler gives them their GPUs together, and LiteLLM is the gateway in front. |
| `distributed-inference-base-1.0.3` | `kai-scheduler` 1.2.1, `grove` 1.0.1, `dynamo` 1.0.2 | A stack for the administrator, with nothing in it but operators: those three without a model. Each project then installs its models with the app `dynamo-model`. A cluster takes this one or `distributed-inference`. |
| `distributed-tracing-1.0.6` | `seaweedfs` 1.1.1, `tempo` 1.0.2, `opentelemetry-collector` 1.0.1, `grafana` 1.0.3 | S3 storage made for one app: Tempo keeps traces in SeaweedFS, the OpenTelemetry Collector takes them from applications over OTLP, and Grafana shows them, with Tempo as its data source from the start. |
| `file-sharing-1.0.8` | `postgresql-cluster` 1.1.3, `valkey` 1.1.1, `seaweedfs` 1.1.1, `collabora-online` 1.0.2, `nextcloud` 1.1.1 | Two web apps on one hostname, split by path, that call each other inside the cluster. Nextcloud for a team's files, kept in an S3 bucket, with office documents edited in the browser. |
| `lakehouse-1.0.8` | `postgresql-cluster` (twice) 1.1.3, `seaweedfs` 1.1.1, `polaris` 1.1.1, `trino` 1.0.2, `metabase` 1.1.1 | Data in open files: Iceberg tables on an S3 store, a catalog of them that other engines can share, SQL over them with Trino, and Metabase for questions and charts. |
| `llm-gateway-1.0.22` | `postgresql-cluster` (twice) 1.1.3, `valkey-cluster` 1.0.2, `object-storage` 1.0.1, `clickhouse` 1.1.1, `langfuse` 1.3.1, `litellm` 1.4.10 | Two apps that work together, on one hostname by path: LiteLLM in front of the models of any provider, and Langfuse with a trace of each request. What is public is a choice, and LiteLLM's admin page never is. Five databases and stores, side by side; the S3 store can be a bucket outside. |
| `ml-workbench-1.0.8` | `postgresql-cluster` 1.1.3, `seaweedfs` 1.1.1, `mlflow` 1.0.1, `jupyterhub` 1.0.2 | An app that gets another's address and its administrator's Secret by name. A JupyterLab for each person, whose notebooks log to MLflow without any setup. |
| `rag-platform-1.0.8` | `postgresql-cluster` 1.1.3, `valkey` 1.1.1, `qdrant` 1.0.2, `seaweedfs` 1.1.1, `dify` 1.1.1 | Four stores side by side, and an application that takes the outputs of all. Dify builds chatbots, agents and workflows that answer from your documents; the models come from elsewhere, such as `llm-chat`. |
| `secret-management-1.0.4` | `openbao` 1.0.2, `external-secrets` 1.0.1 | An operator and a custom resource of it in one stack: the store is healthy only once External Secrets has signed in to OpenBao. Secrets kept in one place and copied into the projects you allow. |
| `slurm-cluster-1.0.6` | `mariadb` 1.2.1, `slurm-operator` 1.0.1, `slurm` 1.1.1 | Slurm for batch jobs: a login node reached by SSH key or the pod's terminal, compute nodes that are pods, with GPUs if asked for, and the records of past jobs in MariaDB. |
| `streaming-analytics-1.0.7` | `clickhouse` 1.1.1, `kafka-ui` 1.1.1; the operators `strimzi-kafka-operator` and `flink-operator` have to be there first | Custom resources of operators in manifest tasks, and Jobs that wait for them. Events from Kafka, counted by Flink each minute, kept in ClickHouse. |
| `training-platform-1.0.8` | `kueue` 1.1.1, `kubeflow-trainer` 1.1.1, `postgresql-cluster` 1.1.3, `seaweedfs` 1.1.1, `mlflow` 1.0.1 | Two operators and the objects that make them one platform, in a manifest task: a queue with a quota, and a training runtime that knows MLflow and the S3 storage. Needs a GPU. |
| `customer-support-1.0.6` | `postgresql-cluster` (twice) 1.1.3, `zammad` 1.1.1, `metabase` 1.1.1 | A tool that reads another app's database as a user of its own, with rights for chosen tables only, which a Job gives once the app has made them. Zammad for tickets, and Metabase under a path of the same hostname for charts of them. |
| `data-analytics-1.0.6` | `postgresql-cluster` (twice) 1.1.3, `clickhouse` 1.1.1, `dagster` 1.1.1, `superset` 1.1.1 | An app that writes to a database and another that only reads it, each with a user of its own. Dagster collects and transforms data in Python, ClickHouse keeps it, and Superset draws it. The pipelines are an example, or a ConfigMap of yours. |
| `developer-portal-1.0.6` | `postgresql-cluster` (twice) 1.1.3, `gitea` 1.0.1, `backstage` 1.1.1 | One app as the other's sign-in: a proxy in Backstage's pod lets in only who has an account in Gitea. An app that makes its own account, organization and OAuth2 application in another. A portal of a team's software, read from its Git server, with templates that make new repositories. |
| `document-qa-1.0.11` | `vllm` 1.9.3, `tei` 1.1.1, `ragflow` 1.1.1 | Two model servers side by side, a language model on GPUs and an embedding model on processors, and an application that gives both to every account by itself. RAGFlow answers questions from documents, and nothing leaves the cluster. |
| `erp-analytics-1.0.6` | `mariadb` 1.2.1, `postgresql-cluster` 1.1.3, `erpnext` 1.1.1, `superset` 1.1.1 | A user of MariaDB who only reads, with rights for chosen tables only, which a Job gives once the app has made them, and a Superset that starts with that connection. ERPNext for the company, and Superset under a path of the same hostname for charts of it. |
| `event-driven-app-1.0.7` | `postgresql-cluster` 1.1.3, `temporal` 1.1.1, `web-app` 1.0.3; the operators `strimzi-kafka-operator` and `cloudnative-pg` have to be there first | An event in Kafka starts a workflow in Temporal, whose result goes back to Kafka and onto a page. The one to copy for an application that events drive: its sample is a ConfigMap of Python, mounted into an image of the catalog. |
| `infrastructure-monitoring-1.0.7` | `postgresql-cluster` (twice) 1.1.3, `netbox` 1.1.1, `zabbix` 1.1.1, `grafana` 1.0.3 | One register for what is there and what is watched: a device that NetBox has as active, with an address, is a host in Zabbix within five minutes, and no longer watched when it goes offline. Grafana shows hosts, problems and numbers from Zabbix's database, as a user who may read the measurements alone, with links to both. |
| `iot-monitoring-1.0.4` | `nats` 1.0.2, `influxdb3-core` 1.0.2, `grafana` 1.0.3 | Messages that wait in a stream until they are stored: sensors send over MQTT to NATS, also from outside through the shared gateway over WebSocket, a pod writes each message into InfluxDB 3 Core, and Grafana shows them on a ready dashboard. |
| `model-serving-1.0.6` | `postgresql-cluster` 1.1.3, `seaweedfs` 1.1.1, `mlflow` 1.0.1 | An operator that the cluster has once, taught to work with an app of the stack: KServe fetches a version of a model from MLflow's registry and serves it. A small gateway in a manifest task asks for keys that the user keeps in a Secret, and MLflow and the models share one hostname. |
| `team-collaboration-1.0.6` | `postgresql-cluster` (twice) 1.1.3, `mattermost` 1.1.1, `openproject` 1.1.1, `jitsi-meet` 1.0.2 | Three web apps on one hostname, two under paths and one that has the rest, and a small program between them that has no route. In Mattermost, `/task` makes a task in OpenProject and `/meet` opens a room in Jitsi Meet with a signed pass; OpenProject's webhooks tell a channel the news. |
| `vision-training-1.0.6` | `postgresql-cluster` 1.1.3, `mongodb-cluster` 1.1.1, `seaweedfs` 1.1.1, `label-studio` 1.1.1, `clearml` 1.1.1; the operators `cloudnative-pg` and `mongodb-operator` have to be there first | People, a store and programs that pass the same files on. Label Studio shows the images of an S3 bucket and writes the labels back, a program makes a ClearML dataset of them, and the training runs name the version they used. The browser gets each image by an address signed for it alone, through the app's own hostname. |
| `voice-assistant-1.0.16` | `postgresql-cluster` (twice) 1.1.3, `valkey` 1.1.1, `whisper` 1.1.1, `litellm` 1.4.10, `open-webui` 1.0.1 | One gateway for models of two kinds. Whisper writes down speech on processors, LiteLLM puts it behind the same address and key as the language models, and Open WebUI takes the microphone and recordings and sends them there. No GPU, and no language model included. |
| `agent-builder-1.0.20` | `postgresql-cluster` (twice) 1.1.3, `valkey` 1.1.1, `qdrant` 1.0.2, `litellm` 1.4.10, `langflow-ide` 1.1.1 | An app that finds the models and the vector store of its neighbors without any setup. People draw agents in Langflow; the keys of the models' providers stay in LiteLLM. |
| `change-data-capture-1.0.6` | `clickhouse` 1.1.1; the operators `cloudnative-pg`, `strimzi-kafka-operator` and `debezium-operator` have to be there first | A sample source that the parameters replace with your own database. Each change of a PostgreSQL goes through Debezium and Kafka into ClickHouse. |
| `data-catalog-1.0.7` | `postgresql-cluster` 1.1.3, `datahub` 1.1.1 | An app with stores of its own, whose one precious store is outside it, on three servers. DataHub shows which data there is, and where it comes from. |
| `data-pipelines-1.0.7` | `postgresql-cluster` (twice) 1.1.3, `seaweedfs` 1.1.1, `polaris` 1.1.1, `airflow` 1.1.1; the operator `spark-operator` has to be there first | An operator that another app's work starts: Airflow runs each large step as a Spark job, which writes Iceberg tables. Its DAGs come from the example, or from your Git repository. |
| `experiment-tracking-1.0.4` | `mongodb-cluster` 1.1.1, `seaweedfs` 1.1.1, `clearml` 1.1.1; the operator `mongodb-operator` has to be there first | The one with MongoDB, on three servers. ClearML keeps experiments, models and datasets, and its page and the S3 bucket beside it share one hostname. |
| `ml-pipelines-1.0.7` | `postgresql-cluster` 1.1.3, `seaweedfs` 1.1.1, `mlflow` 1.0.1, `argo-workflows` 1.0.1 | An operator and a template for its jobs in one stack. Argo Workflows trains, compares and registers models, with the files in S3 and the numbers in MLflow. |
| `supply-chain-security-1.0.7` | `postgresql-cluster` 1.1.3, `dependency-track` 1.1.1, `trivy-operator` 1.0.1 | Two apps that do not know each other, and a small job between them. It shows which known vulnerabilities the images in the cluster have. |

How to use each template: [docs](docs/README.md). All the Helm apps: [docs/apps.md](docs/apps.md).

The first five are the `minimal` ones, the last seven are `full`, and those between `standard`. All but `wordpress`,
`slurm-cluster`, `change-data-capture` and `distributed-inference-base` put a route on the cluster's shared gateway, and a cluster without one does not get
them, but for `llm-gateway`, which then installs without a route. `llm-chat`, `training-platform`, `distributed-inference`, `distributed-inference-base` and `document-qa` need a GPU. `llm-chat-cpu` is the chat for a cluster without one. The templates with
`postgresql-cluster` need the operator CloudNativePG, the app `cloudnative-pg`, in the cluster first
([The database of a stack](docs/postgresql.md)). `experiment-tracking` and
`vision-training` need `mongodb-operator` in the same way, and `model-serving` needs `kserve-crd` and `kserve-resources`.

A cluster gets as much of the catalog as its level says, the add-on's value `level`:

| Level | For |
|---|---|
| `minimal` | Small or closed sites |
| `standard` | Most clusters; the default |
| `full` | Sites that want everything |

Each level holds the ones before it, and `catalog/levels.yaml` has the level of each chart and
template. A level puts apps and templates in the App Store, and
installs none of them. The GPU examples also need `gpu.enabled`, at every level.

The apps are in the App Store as built-in apps of the `system-workspace`
(`application.kubesphere.io/builtin-app: "true"`), each with its chart's name as the label
`catalog.petasus.io/chart`, the templates as released, built-in templates
(`stacks.petasus.io/builtin: "true"`, `catalog.petasus.io/version`).

An app has its chart's plain name, such as `postgresql`, and a user may release an app of the same
name to the App Store. The catalog leaves that one alone, and knows its own by the label. But a
stack's task finds an app by its name: with two of one name in the App Store, whatever their
versions, a task that has installed neither is blocked (`AppAmbiguous`) until one is renamed or
deleted.

## How it gets into a cluster

```
this repository ─build→ quay.io/edgestack/kaas-catalog   (charts, templates, the tool)
                └publish→ the chart petasus-kaas-catalog      (petasus-ai/edgestack-helm)
edgespray ─mirror→ the site Harbor
                     library/       the chart and the image above (an add-on)
                     kaas-catalog/  the apps' images, each under its own name (images.yaml of
                                    that chart), when the site asks for them
petasus-resource-manager ─HelmChartProxy→ the release kaas-catalog in petasus-system,
  │                                        with imageRegistry: <Harbor>/kaas-catalog/
  ├ the hook job kaas-catalog-import, after every install and upgrade
  │   import          waits for the App Store, imports the charts with imageRegistry before
  │                   their images (what is there stays)
  │   sync-templates  waits for the App Store to copy the apps into the store (<app ID>-store),
  │                   then makes the templates the cluster can take
  └ the CronJob kaas-catalog-templates, every 10 minutes
      sync-templates  makes the templates the cluster could not take before
```

`sync-templates` looks at each template in this order, and skips it in that run, with a line
of the log saying why, at the first of these that holds:

1. the cluster has a StackTemplate of its name;
2. its level is above the cluster's (`catalog/levels.yaml`, the chart value `level`);
3. it requires a switch that is off (`catalog.petasus.io/requires: gpu`, the chart value
   `gpu.enabled`);
4. the App Store has no active store copy, of the catalog's own app, of an app version a Helm task
   installs;
5. it requires the cluster's shared Gateway (`catalog.petasus.io/requires: shared-gateway`),
   `kubelb/kubelb`, and the cluster has none yet;
6. it requires an operator, by a CustomResourceDefinition of its
   (`catalog.petasus.io/requires: crd:kafkas.kafka.strimzi.io`), and the cluster has none yet. The
   operator is an app of the catalog.

A template that is there keeps everything but its icon and area, which follow the catalog's.

A template it makes has its placeholders filled:

| Placeholder | Value | For |
|---|---|---|
| `${IMAGE_REGISTRY}` | the chart value `imageRegistry`; empty for the image's own registry | an image a manifest task names |
| `${ROUTE_DOMAIN}` | the shared Gateway's first domain (`routes.kubesphere.io/project-domain`) | a parameter's default and enum |
| `${ROUTE_SCHEME}` | `https` when the Gateway has the listener `cluster-https`, else `http` | a parameter's default and enum |

A parameter's default whose placeholder has no value on the cluster is left out, and the user
fills the parameter in. A value of a parameter's enum goes the same way, and the enum with its
last value. So a parameter whose enum is its default alone is locked on a cluster that gives the
value, and open on one that does not, as the Git server's `host` is. A released template never
changes, so the values stay those of the run that made it.

## Where the images come from

The charts name each image at its own registry, such as `quay.io/edgestack/postgres` and
`docker.gitea.com/gitea`: nothing in this repository names a site. A site that keeps the images
itself mirrors each under one prefix, as `<prefix><image>`, and gives the prefix to the add-on
once, as its value `imageRegistry`. On a site that sets `kaas_catalog_images_mirrored`,
edgespray mirrors them into the site Harbor's project `kaas-catalog` (`cluster.yml`, the tags
`download-kaas-catalog-images` and `upload-kaas-catalog-images`), and petasus-resource-manager
gives `<Harbor>/kaas-catalog/`.

The add-on's chart carries the list, `deploy/petasus-kaas-catalog/images.yaml`: each image with the
lowest level that needs it, and whether only `gpu.enabled` does. So the list a site mirrors is that
of the catalog it installs.

- The import puts the prefix before the `registry` of each image in a chart's `values.yaml`, in
  the package the App Store keeps: `registry: quay.io` becomes
  `registry: <Harbor>/kaas-catalog/quay.io`. The app pulls from the mirror whether a user
  installs it from the App Store or a stack does, and the values the console shows say so.
- `sync-templates` gives it to `${IMAGE_REGISTRY}`, for an image a manifest task names.
- Empty, each image comes from its own registry, as on a cluster that reaches the Internet.

So a chart gives each image as a map of `registry`, `repository` and `tag` in its own
`values.yaml`, a subchart's image included (the chart `gitea` sets the official one's there). Where a
chart of others takes an image in another form, the annotation `catalog.petasus.io/image-paths` of
ours lists the value's place, one path a line, such as `trino/image/repository`. The import
changes nothing else in the file, and `test/catalog` fails when an image would not get the
prefix. A version keeps the prefix it was imported with: the App Store's versions never change.

**Images of Docker Hub.** It limits the pulls of an address, 100 in 6 hours without an account, and the
clusters of a site often share one address. So the charts name a copy, `docker.io/valkey/valkey` as
`quay.io/petasus-ai/catalog/valkey/valkey`, with the same tag, for linux/amd64 and linux/arm64.
`release/docker-hub-images.yaml` lists each image with its license, where its source is, and whether the
license lets the catalog keep a public copy. Where it does not, the image
stays at `docker.io`, as Mattermost's does, and gets no prefix: it is under `kept` in `images.yaml`,
and edgespray does not mirror it. A site that uses those apps much gives its nodes an account of
Docker Hub.

**LiteLLM's image** is one of our own, `quay.io/petasus-ai/litellm`: the official one without its enterprise
code, whose license lets nobody mirror it, or run it in production without a subscription, and with two changes:
it follows no redirect of a model's server, but for the calls that `images/litellm/changes.py` names, and it has no
pass-throughs, such as `/vllm/`, which let every key send any path to a model's server. All else in it is unchanged.
`images/litellm/Dockerfile` makes it, `images/litellm/compare.sh` checks it against the official one,
`images/litellm/redirects.py` and `images/litellm/passthroughs.py` test the changes, and the workflow
`litellm.yml` publishes it when the chart names a tag that is not there yet.

**Digests.** A tag can be moved to another image, so `release/image-digests.yaml` holds the digest of each image,
and `images.yaml` gives it to the sites (`digest`). `make images` looks up the digest of an image that is new and
never changes one it has; CI fails for an image without one. The workflow `digests.yml` asks the registries
each day, and `image.yml` before a release, whether each tag still has its digest (`make verify-digests`). When one was
moved, find out why, test the new image, delete its line and run `make images`. An image that a push of
this repository publishes, `quay.io/petasus-ai/litellm`, gets its digest from a second `make images` after that push. A copy
of an image of Docker Hub gets the digest it will have at once.
Some makers build a released tag again every night and remove the image it had, as Debezium does, and GitLab with its registry. `release/rebuilt-images.yaml`
lists those: they have no digest, the check only asks whether the tag is there, and a site copies them by their tag.

**Patches.** [docs/patches.md](docs/patches.md) has the deadlines for a vulnerability, and how a site without the Internet
gets a release: `hack/patch-bundle` puts the images it does not have yet into one directory, by their digests.

The charts name the tag alone, on purpose. A mirror may take fewer platforms of an image than it has, and
the index in the mirror then has another digest: a pod that asked for the first one would find no image. So a cluster
that pulls from the images' own registries takes what the tag is that day, and the daily check is what tells.

The images of `vllm` and of Dynamo's workers are over 10 GB each: only a site with `gpu.enabled`
needs to mirror them. PyTorch's, over 3 GB, comes with `kubeflow-trainer`, which every `standard`
cluster has in its App Store, with or without GPUs.

Some apps fetch more than images, such as plugins, a vulnerability database or the images of the
jobs a user runs. On a closed site these need a mirror of their own; the guides, and the comments of
each chart's `values.yaml`, say which.

## What the catalog expects

These belong to other components. When they change, the catalog changes with them.

| What | Whose |
|---|---|
| The CRDs `helmapplications`, `helmapplicationversions`, `helmcategories` (`application.kubesphere.io/v1alpha1`) | the console (`ks-core`) |
| The CRD `stacktemplates.stacks.petasus.io`; without it `sync-templates` makes nothing and succeeds | the console |
| The ConfigMap `petasus-system/kubesphere-config`, `kubesphere.yaml`, `openpitrix.s3` (the App Store's S3 address and bucket) | the console |
| The Secret `petasus-system/kubesphere-secret-config`, its item `openpitrix.yaml` alone (the S3 keys); its `kubesphere.yaml`, with the JWT secret, is never mounted | the console |
| The workspace `system-workspace` | the console |
| The S3 store's pods, `app: seaweedfs` and `tier: storage`, on port 8333 (`appStore.s3`), behind the console's NetworkPolicy `seaweedfs-all-in-one`, which lets in the console's own pods alone; the chart's NetworkPolicy `kaas-catalog-import-app-store` lets the import in too | the console |
| A store copy, `<app ID>-store`, of each active app | the console |
| The Gateway `kubelb/kubelb`, which is there while the cluster is bound to a Service Hub (`wordpress` asks for a LoadBalancer then), its annotation `routes.kubesphere.io/project-domain` and its listener `cluster-https`, which a cluster without a Service Hub does not have | petasus-resource-manager |
| The images of `deploy/petasus-kaas-catalog/images.yaml`, each as `<prefix><image>` in the site Harbor's public project `kaas-catalog` | edgespray |
| The values `imageRegistry`, that prefix (`<Harbor>/kaas-catalog/`), `level` and `gpu.enabled` | petasus-resource-manager |

The release must be in `petasus-system`, the namespace of the App Store's ConfigMap and Secret.

## What stays

- **Removing the add-on** takes the CronJob, and nothing the catalog put in: the apps, their
  versions and the templates stay, as stacks may run them. Delete them in the console when
  nothing uses them.
- **A lower level** takes nothing away either: what a higher one put in stays. A higher level adds
  what is missing when the add-on is upgraded with it.
- **An app or template the catalog drops or renames** stays too, beside the new one: version 0.1.0's
  `petasus-postgresql`, `petasus-gitea` and `petasus-git-server` are now `postgresql`, `gitea` and
  `git-server` ([how to move](docs/git-server.md#move-from-petasus-git-server)).
- **A cluster released from its Service Hub** loses its shared Gateway; a template made before
  stays, and installing it fails at its route. Suspend it in the console.
- **Deleting a Git server stack** leaves its data: the database's and Gitea's volumes and their
  password Secrets stay in the project `git-server`, and installing the template again picks
  them up. Delete the PVCs and Secrets there to free the space. The other templates do the same in
  their projects, but for `streaming-analytics` and `event-driven-app`, whose Kafka cluster goes with its messages. A
  database of `postgresql-cluster` even runs on. Each guide says what stays.

## Licenses

This repository is Apache-2.0 (`LICENSE`), with code from openpitrix-jobs (`NOTICE`). The apps have
licenses of their own: [docs/apps.md](docs/apps.md) names each, and `NOTICE` the charts of others
that the catalog holds. The logos in `catalog/icons/apps` are their owners' trademarks, there to
tell the apps apart. llama.cpp's is from [ggml-org/llama-brand](https://github.com/ggml-org/llama-brand), under its
`BRAND-USAGE.md`, which asks to be named.

The catalog carries no Bitnami chart: Broadcom's 2026 terms forbid their free use outside
one's organization. Published charts that bundle some, as Gitea's does, are vendored without them
(`drop` in `hack/vendor/charts`), and the build and the tests refuse a chart that holds one.

## Changing the catalog

How to make an app or a stack template, step by step and with an example to copy:
[Making apps and stacks](docs/authoring.md). In short:

- **A chart or an image** is a new chart version (the catalog's own SemVer; the upstream
  version is `appVersion`), and a new version of every template that installs it. A chart gives
  each image as `registry`, `repository` and `tag` in its `values.yaml` (see "Where the images
  come from").
- **An image of Docker Hub** needs its line in `release/docker-hub-images.yaml`, once its license is read.
  With `copy: true`, name it at `quay.io/petasus-ai/catalog/<repository>`. The workflow `mirror.yml`
  copies it there when the branch is pushed. A copy is public at once.
- **A template** is a new file, `catalog/templates/<name>-<version>.yaml`; the file of the
  version before goes, as its app versions leave `charts/`. Clusters keep the versions they
  have. Write the display name in English, and the description, the outputs' descriptions and
  the summaries, each parameter's label and description in the five languages of the console, in the terms of
  the glossaries ([The languages of the catalog](docs/localization/README.md)). A new template gets a guide in `docs/`, listed in `docs/README.md`.
- **A chart's description** is in English in its `Chart.yaml`, and in the console's five languages in
  `catalog/descriptions/<chart>.yaml`, with a summary of one line for the app's card. A better text in any of them needs no new version: the next import
  gives it to the apps that a cluster has.
- **A level** is one line of `catalog/levels.yaml` for each chart and template, by name: a new one
  needs its line, and moving one needs no new version. A template is never below a chart it
  installs.
- **A chart of others** is a subchart of one of ours, unpacked in `charts/<chart>/charts`, so that a
  build downloads nothing. `hack/vendor/charts/<chart>.yaml` lists its version, address and digest
  (`go run ./hack/vendor -digest <url>`), what to take out, and patches. Change the list, then
  `go run ./hack/vendor <chart>`. `local: postgresql` copies a chart of our own instead.
- **An icon** is a file in `catalog/icons`: an app's logo, `apps/<chart>`, or a template's
  drawing, `templates/<spec.name>.svg`, black lines, 24 by 24. The console draws the frame around it, in
  the color of the app's category or of the template's `catalog.petasus.io/area`. `make icons` puts
  the files into the charts and templates. Apps that share a logo have a
  `catalog.petasus.io/badge`, up to four letters.
- **An app a cluster takes once**, such as an operator with its custom resource definitions, has
  `catalog.petasus.io/single-instance: "true"` in its `Chart.yaml`. The App Store then refuses a second
  release, and says where the first one is. Its managers can change that for each app.
- Then `make images` (`release/catalog-images.yaml`, `release/image-digests.yaml`, and the add-on chart's
  `images.yaml`, which a site mirrors), `make apps`
  (`docs/apps.md`) and `make check`.

To try a template on a test cluster:
`KUBECONFIG=<file> go run ./hack/try-template catalog/templates/<file>` installs its tasks in order.
`KUBECONFIG=<file> go run ./hack/try-upgrade <app>` tries the upgrade of an app from `main`'s version ([how](test/upgrade/README.md)).

## New versions of others

Two workflows look each day for what is new, and tell it on GitHub. They change nothing in the catalog by themselves.

| Workflow | Looks for | Tells it as |
|---|---|---|
| `renovate.yml`, 05:23 in Korea | New versions of the charts of others, of the apps' images, of the Actions, the base images and the Go modules | A pull request for each app, five at a time, and the issue **Dependency Dashboard** with all of them |
| `model-news.yml`, 08:41 in Korea | New models of the makers whose models the catalog has, and changed files of those models | An issue with the label `model-news`, only when there is something new |

**What a pull request has.** Renovate moves the version, and runs `hack/bump` before it commits. That sets the digest
of a chart and vendors it, gives the catalog's chart and those with a copy of it their next versions, does the same for each
stack template that installs them, with the README, the guides and the tests that name it, and makes the lists of apps and
images again. What it cannot do, such as a patch that no longer fits, stands in a comment of the pull request, and the
checks fail until somebody does it on that branch. Renovate leaves a branch alone once somebody else has pushed to it. It makes one
again only when it conflicts with `main`, or after a tick at rebase/retry in the pull request.

**What a person decides.** No chart and no image merges itself but those that are tried on a cluster, below, as the checks see no
database that migrates and no GPU. A
new major version is only a line in the Dependency Dashboard: tick it there, and the next run opens the pull request. Read the
license again with it. The small programs beside an app, such as `registry.k8s.io`'s, wait there too, as they come with the next version of
the app's own chart. The Actions, the base images and the Go modules merge by themselves after the checks, as in the other
repositories.

**What moves only together.** An image of a chart below that of others, such as kagent's controller `kmcp`, comes with that chart's
rights and CustomResourceDefinitions: Renovate leaves it alone, and `hack/bump` moves it with the chart. Knative Serving is of the versions
that its operator has in it, so it moves by hand with a new operator, whose pull request says how. `test/catalog` fails for a chart
whose setting of a version, such as `rayVersion`, is not that of its images.

**What is held back**, in `.github/renovate.json`, each with its reason: LiteLLM stays at 1.115 until 1.120. A new vLLM needs
`make check-engine`, `make check-apis` and `make check-lmcache` where Docker is, which its pull request says.

An image of `quay.io/petasus-ai/catalog` is a copy, so Renovate looks at Docker Hub for its new versions. Renovate finds an
image by the way it is written, and `test/catalog` fails for one that it would not find.

**What is tried on a cluster.** The private repository kaas-catalog-try takes each pull request of an app to a KaaS cluster of its own: it installs the app as `main` has
it, puts something in, upgrades it, and looks whether the app works and still has it. [test/upgrade](test/upgrade/README.md) says how,
and has the apps that can be tried so far; of another, the run says that it was not. `renovate.yml` reads the
result each morning, and writes it in the pull request as the statuses **Try** and **Who merges**. An app that can be tried merges itself with a patch, and Grafana with a minor version too, when the try
passed, every chart of the pull request was tried, and the license files at the top of the app's source are the same as
before. Where one of these is not so, the status **Who merges** stays pending, and says why. LiteLLM does not merge itself, as its
image is ours. A merge changes the image `:dev` alone: a cluster gets it with the next release.

By hand: change the version in `hack/vendor/charts/<chart>.yaml`, in `charts/<chart>/values.yaml` or in a template, then
`make bump`. It compares the files with the last commit.

**To set it up**, once: the secret `RENOVATE_TOKEN`, a fine-grained token for this repository alone, with read and write
access to Commit statuses, Contents, Issues, Pull requests and Workflows, and read access to Dependabot alerts. Such a
token cannot read checks, so `renovate.yml` writes how CI and Image ended as a commit status, which Renovate reads
before it merges. Renew it before it ends, or `renovate.yml` fails. Issues have to be on in the repository's settings.
The secret `TRY_RESULTS_KEY` is a deploy key that reads
the results of the tries; the README of kaas-catalog-try says how to renew it.

**Never give this repository a runner of our own.** Anybody can open a pull request in a public repository, and with it give such a
runner work. What needs one goes into a private repository.

Do not give this repository to the Renovate app of Mend that runs for the others: it may not run `hack/bump`, and the
two would work on the same branches. To hear of it all, watch the repository on GitHub, or subscribe a Slack channel to
it with GitHub's app for Slack.

## Development

```sh
make check             # all that CI checks: before every commit (CLAUDE.md)
make test              # unit tests and the catalog's checks
make test-integration  # the commands against a real API server (envtest)
make images            # release/catalog-images.yaml, the images' digests, and the add-on chart's images.yaml
make verify-digests    # whether each image's tag still has its digest
make mirror            # the copies of Docker Hub's images that are missing at quay.io
make apps              # docs/apps.md
make icons             # catalog/icons, into the charts and templates
make vendor            # the charts of others, into charts/
make bump              # what a new version of another's chart or image brings with it
make model-news        # what is new on Hugging Face for the catalog's models
make build             # bin/kaas-catalog
make image check-image # the catalog's image, and a run of it against a real API server (Docker on Linux)
```

`test/catalog` lints and packages each chart, refuses Bitnami's, installs each template on
paper (each Helm task's chart rendered with the values the task passes, each output read from
the object the task makes, each route's Service), checks the levels, the image list and the digests, and
checks that the import's prefix reaches every image and that each image of Docker Hub is named where
`release/docker-hub-images.yaml` says. `test/integration` runs the hook job's and
the CronJob's commands against kube-apiserver with the console's CRDs and the chart's RBAC, as the
two service accounts.

Publishing needs, in this repository: the secret `QUAY_CI_BOT_SECRET` (quay.io's `edgestack`
account, with write access to `edgestack/kaas-catalog` and to new repositories under
`petasus-ai/catalog/`) for the image and the copies, `QUAY_API_TOKEN` (an OAuth token of the same
account with the scope `repo:admin`) to make the repository of a new copy public, which a push leaves
private, and `MY_TOKEN` (push to `petasus-ai/edgestack-helm`) for the chart.
