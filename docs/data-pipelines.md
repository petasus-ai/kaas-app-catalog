# Data Pipelines

The stack template `data-pipelines` runs data work on a schedule, or when you start it, and keeps the results as tables:

- **Airflow** starts the steps in their order, tries them again when they fail, and shows how each went. You write the
  pipelines, its DAGs, in Python and keep them in a Git repository.
- **Spark** does the large steps, each as a job of its own that takes CPU and memory only while it runs.
- **Apache Iceberg** is the form of the tables. Their files are in **SeaweedFS**, an S3 store in the cluster, and **Polaris** is their
  catalog, which other engines can read too.
- **PostgreSQL**, one for Airflow and one for Polaris, holds what the two know.

A cluster takes one, in the project `data-pipelines`.

This page is for the user who installs the stack, and for those who write pipelines.

To ask questions of tables rather than to make them, see the template [Lakehouse](lakehouse.md), with Trino and Metabase.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `data-pipelines`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has two operators, each a Helm app:

- `cloudnative-pg`, which runs the stack's PostgreSQL: see
  [The database of a stack](postgresql.md#before-the-first-of-these-stacks);
- `spark-operator`, which runs the Spark jobs. Install it the same way.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Data Pipelines**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `data-pipelines` does not
   exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `data-pipelines.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `dagRepository` | DAG repository | Empty at first: Airflow then has the example. Later, the URL of [your repository](#your-own-pipelines). |
   | `dagBranch` | DAG branch | `main` by default. |
   | `dagSecret` | DAG repository Secret | For [a private repository](#a-private-repository). |
   | `mavenURL` | Maven repository | Keep the default where the cluster reaches the Internet. |
   | `tableStorage` | Table volume capacity | `50Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its seven tasks, `airflowdb`, `catalogdb`, `storage`, `polaris`, `spark`, `airflow` and `route`, are
**Healthy**. The first install takes some minutes, most of them for Airflow's image and tables.

The outputs:

| Output | What it is |
|---|---|
| `url` | Airflow's address |
| `adminSecret` | The Secret with the username and password of Airflow's administrator |
| `airflowClusterURL` | Airflow's address inside the cluster, for its REST API |
| `catalogURL` | The address inside the cluster of the Iceberg REST catalog. Its catalog is `lakehouse` |
| `catalogSecret` | The Secret with the credential for the catalog |
| `s3Endpoint` | The S3 storage's address inside the cluster |
| `s3Secret` | The Secret with the S3 storage's keys |

## A first run

1. Get the password, and sign in at `url` as `admin`:

   ```sh
   kubectl -n data-pipelines get secret airflow-admin -o jsonpath='{.data.password}' | base64 -d
   ```

2. Open **Dags**, then `orders`, and click **Trigger**. Let the page turn the DAG on, if it asks.
3. Two tasks run. `land` writes a file with a thousand orders of today to the bucket `landing`. `load` starts a Spark job, which
   takes the file into the table `lakehouse.shop.orders`. The first time it takes a few minutes, as the node pulls Spark's image.
4. Open `load`, then its **Logs**. Near the end is what sold best:

   ```
   |       day|product|orders| amount|
   |2026-12-29|    tea|   348|5908.54|
   ```

Trigger it again on the same day, and the numbers stay the same: the job replaces a day that comes again. A pipeline of yours should
do so too, as Airflow repeats what failed.

## Your own pipelines

1. Make a Git repository with your DAGs at its top, one Python file or more. The cluster has to reach it. For one
   that asks for a sign-in, see [below](#a-private-repository).
2. Open the stack in the console, click **Upgrade**, and enter its URL in **DAG repository**.
3. Within some minutes the DAGs are on Airflow's page, turned off. Airflow looks for changes in the repository every minute.

A DAG of your own, `sales.py`, with a Spark script `jobs/sales.py` that is served somewhere the cluster reaches:

```python
from datetime import datetime

from airflow.sdk import dag

from lakehouse import spark_job


@dag(schedule="@daily", start_date=datetime(2026, 1, 1), catchup=False)
def sales():
    spark_job("load", "https://git.example.com/team/dags/raw/branch/main/jobs/sales.py", executors=2, memory="2g")


sales()
```

`spark_job` comes with the stack, in the module `lakehouse`:

| Argument | What |
|---|---|
| `task_id` | The task's name |
| `script` | The URL of a PySpark script, or its key in the ConfigMap that `scripts` names |
| `arguments` | A list, for the script's `sys.argv`. May have what another task returned |
| `scripts` | A ConfigMap of the project `data-pipelines` with scripts in it. `spark-jobs`, the example's, unless you say otherwise |
| `executors`, `memory` | How many executors, and the memory of each and of the driver. `1` and `1g` by default |
| `conf` | More settings of Spark, a dict |

The script begins as the example's does, with the one setting that is a secret:

```python
import os

from pyspark.sql import SparkSession

spark = SparkSession.builder.config(
    "spark.sql.catalog.lakehouse.credential", os.environ["CATALOG_CREDENTIAL"]
).getOrCreate()
spark.sql("SELECT * FROM lakehouse.shop.orders").show()
```

- **Other Python packages** in a DAG need an image of your own, built from Airflow's: see the values of the app `airflow`. Airflow's
  image has those for databases, HTTP, S3 and Kubernetes already.
- **Files of S3 in Spark**: Iceberg brings what its tables need, but not Spark's reader for `s3a://`. The example hands the one file on by
  an address that is valid for an hour. For many files, add `org.apache.hadoop:hadoop-aws` in Spark's Hadoop version, and what it
  needs, in `conf` as `spark.jars.packages`.
- **S3 in a DAG**: the connection `s3` is there, `S3Hook("s3")`. Use the bucket `landing`.

### A private repository

Make a Secret with a user of the Git server and an access token of theirs that may read the repository:

```sh
kubectl -n data-pipelines create secret generic dag-repository --from-literal=username=airflow --from-literal=password=<token>
```

Choose it as **DAG repository Secret** when you upgrade the stack. After you change the token in the Secret, start Airflow again:
`kubectl -n data-pipelines rollout restart deployment,statefulset -l tier=airflow`.

## A cluster without the Internet

- Every Spark job downloads two files of Iceberg, 120 MB in all, from Maven Central. Give the address of your mirror as
  **Maven repository**. Repository managers such as Nexus and Artifactory have one.
- The Git repository has to be in reach. The template [Git Server](git-server.md) is one.

## What stays when you delete the stack

The tables, the files, the logs, both databases and the passwords stay in the project. Installing the stack again picks them
up, with the history of the runs. Let running tasks end first.

To free the space, delete the PVCs and the Secrets in the project `data-pipelines`, and
[the databases](postgresql.md#after-you-delete-the-stack), which run on until then.

For a backup, the database `polaris-db` and the volume of `seaweedfs` belong together: a catalog that is older than the files points to
tables that have changed since.

## Limits

- **Everyone who can write a DAG can do what Airflow can**: start any job in the project, and read the store's keys.
- **One sign-in for administrators.** Make users under **Security > Users**.
- **One replica of each part but the databases, and no backup.**
- **A task takes some seconds to start**, for the pod it runs in. For many tiny steps, put them into one task.
- **Nothing cleans the tables up.** Each change leaves an old version of the table's files. Run Iceberg's `expire_snapshots` in a DAG
  now and then.
- **Old logs stay** in the bucket `airflow-logs`.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | An operator or the shared gateway is missing | Install `cloudnative-pg` and `spark-operator` |
| Your DAGs do not come | The repository is not readable, or a file has an error | See the red line on the page **Dags**, or the logs of the pod `airflow-dag-processor` |
| `load` fails with `ClassNotFoundException` or an address that does not answer | The job could not download Iceberg | Check **Maven repository** |
| `load` waits, and there is a pod `...-driver` that is Pending | No node has the CPU or memory it asks for | Ask for less in `spark_job`, or add a node |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
