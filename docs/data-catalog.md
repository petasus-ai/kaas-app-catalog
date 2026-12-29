# Data Catalog

The stack template `data-catalog` shows which data your organization has, where it comes from, and who looks after it:

- **DataHub** connects to your databases, warehouses, BI tools and pipelines, and reads which tables, dashboards and jobs there
  are. It does not copy the data in them. People search all of it on one web page, on a route of the cluster's shared gateway.
- **PostgreSQL**, on three servers, holds what DataHub knows.
- **OpenSearch** and **Kafka** are parts of DataHub here: the search, and the queue of changes. DataHub can make both anew from the
  database.

A cluster takes one, in the project `data-catalog`.

This page is for the user who installs the stack, and for those who describe data in it.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 1 CPU and 5.3 GiB requested; the memory limits add up to 11.5 GiB |
| Storage | 54 GiB by default, from the default storage class: 20 for the search, 10 for the queue, and 8 for each of the three servers of the database |
| Disk of a node | 4 GB of images, compressed, and more once unpacked |
| Internet | For the sources: see [A cluster without the Internet](#a-cluster-without-the-internet) |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `data-catalog`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the operator that runs the stack's PostgreSQL, the
Helm app `cloudnative-pg`: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Data Catalog**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `data-catalog` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `data-catalog.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its three tasks, `db`, `datahub` and `route`, are **Healthy**. The first install takes some minutes: the images
are large, and DataHub makes its tables and its search first.

The outputs:

| Output | What it is |
|---|---|
| `url` | DataHub's address |
| `adminSecret` | The Secret with the username and password of the administrator |
| `apiURL` | The address inside the cluster where programs send metadata |

Get the password, and sign in at `url` as `datahub`:

```sh
kubectl -n data-catalog get secret datahub-admin -o jsonpath='{.data.password}' | base64 -d
```

## Connect a first source

A source is a system that DataHub reads. This is for a PostgreSQL database; the others, among them MySQL, Trino, ClickHouse, Kafka,
Metabase, Superset, Snowflake and BigQuery, ask for much the same.

1. Make a user who may read the database, in the database itself:

   ```sql
   CREATE ROLE datahub_reader LOGIN PASSWORD '<password>';
   GRANT CONNECT ON DATABASE <database> TO datahub_reader;
   GRANT pg_read_all_data TO datahub_reader;
   ```

2. In DataHub, open **Data Sources**, then the tab **Secrets**, and click **Create secret** with the password. DataHub keeps it encrypted.
3. On the tab **Sources**, click **Create Source**, and choose **Postgres**.
4. Enter the address, such as `shop-db-rw.shop.svc:5432`, the database, the user, and choose the secret as the password. Click **Test
   Connection**.
5. Choose when it runs, for example each night, and finish. The first time, it takes a minute or two longer, as DataHub downloads what it needs for
   this kind of source.

Then search for a table on the first page. You see its columns, and can add what no database says: a description, an owner, a
domain such as *Sales*, terms from a glossary. What people write stays when the source is read again.

The others of the catalog as sources:

| App or template | Kind of source | Address |
|---|---|---|
| [Streaming Analytics](streaming-analytics.md), [Change Data Capture](change-data-capture.md) | ClickHouse | `clickhouse.<project>.svc:8123` |
| `postgresql-cluster` | Postgres | `<release>-rw.<project>.svc:5432` |

## Send metadata from a program

Pipelines and scripts can tell DataHub about tables, and which came from which. Make a token under **Settings > Access Tokens**. From a pod in the
cluster, with DataHub's Python package:

```python
from datahub.emitter.mce_builder import make_dataset_urn
from datahub.emitter.mcp import MetadataChangeProposalWrapper
from datahub.emitter.rest_emitter import DatahubRestEmitter
from datahub.metadata.schema_classes import DatasetPropertiesClass

emitter = DatahubRestEmitter("http://datahub-gms.data-catalog.svc:8080", token="<token>")
emitter.emit(MetadataChangeProposalWrapper(
    entityUrn=make_dataset_urn("s3", "landing/orders", "PROD"),
    aspect=DatasetPropertiesClass(description="Each day's orders, as the shop sends them"),
))
```

For Airflow there is the package `acryl-datahub-airflow-plugin`, which sends each run and its tables by itself. It has to be in Airflow's image.

## Add people

Under **Settings > Users & Groups**, click **Invite Users**, and send the link. Whoever opens it makes an account of their own. Roles there say
who may only read, who may edit, and who is an administrator.

## A cluster without the Internet

- DataHub runs without it, but downloads the package of a source from `pypi.org` when the source first runs. The stack has no
  parameter for a mirror. Read the source from elsewhere instead, with the command `datahub ingest` and a token, and send the result
  to `apiURL`.
- Its pages take the logos of some sources from the Internet. Without it they are missing.

## What stays when you delete the stack

All that DataHub knows, what people wrote, the users, the sources with their passwords, and the administrator's password stay in the
project. Installing the stack again picks them up.

To free the space, delete the PVCs and the Secrets in the project `data-catalog`, and
[the database](postgresql.md#after-you-delete-the-stack), which runs on until then.

For a backup, the database is enough, with the Secret `datahub-keys`: the passwords of the sources are encrypted with a key in it.

## Limits

- **DataHub knows what a source said last.** A table made since then comes with the next run.
- **It says who may see the metadata, not who may see the data.** The rights in the databases stay as they are.
- **Whoever may manage sources can reach what DataHub's pod reaches** in the cluster, and can run programs in it. Give that right to
  few.
- **One replica of each part but the database, and no backup.**
- **A password that you change on the page** is not written back to the Secret.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | The operator or the shared gateway is missing | Install `cloudnative-pg` |
| The task `datahub` takes long | Images of 4 GB, then the search and the tables | `kubectl -n data-catalog get pods` |
| A source fails | See **Run History** of the source, and there the log | Most often the address, the password, or no way to `pypi.org` |
| A source ran, and the search finds nothing | The search is some seconds behind, or the source's filters leave all out | Wait, then look at the log's last lines: they count what was read |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
