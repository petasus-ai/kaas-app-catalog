# Data Analytics

The stack template `data-analytics` brings data together in one place, and makes charts and dashboards of it:

- **Dagster** collects the data and works it up, on a schedule, in Python. Each table it makes is an **asset**: its page shows
  what comes from what, when each was made, and what went wrong.
- **ClickHouse** keeps the data. It is a column database, and adds up many millions of rows while you wait.
- **Superset** draws the data: charts, dashboards, and a page for SQL. It is on a route of the cluster's shared gateway.
- **PostgreSQL**, one for Dagster and one for Superset, holds what the two know: runs, users, dashboards.

They are connected when the stack is ready: Dagster's code has ClickHouse's address and password, and Superset has a connection to
it, with a user who can read and nothing else. A small pipeline is there to start with.

A cluster takes one, in the project `data-analytics`.

This page is for the user who installs the stack, and for those who write pipelines and draw charts.

Other templates for data: [Data Pipelines](data-pipelines.md), with Airflow and Spark, for jobs too large for one pod;
[Streaming Analytics](streaming-analytics.md), for events as they come; and [Lakehouse](lakehouse.md), for SQL over files in an S3 store.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 1.1 CPU and 4.5 GiB requested; the memory limits add up to 17.5 GiB. Each run of a pipeline is one more pod, with 256 MiB requested and up to 1 GiB |
| Storage | 68 GiB by default, from the default storage class: 20 for ClickHouse, and 8 for each of the three servers of the two PostgreSQL |
| Disk of a node | 1.8 GB of images, compressed, and more once unpacked |
| Operator | The app `cloudnative-pg`, see below |
| Pod Security | Any level, `restricted` too |
| Internet | PyPI, or a mirror of it, at each start of Superset. See [A cluster without the Internet](#a-cluster-without-the-internet) |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `data-analytics`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

**First the operator that runs the stack's PostgreSQL**: install the app `cloudnative-pg`, once for the whole cluster. See
[The database of a stack](postgresql.md#before-the-first-of-these-stacks). The template appears under **Stacks** within 10 minutes after.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Data Analytics**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `data-analytics` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough for a start:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `data-analytics.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `pipelineCode` | Pipeline code | Empty at first: Dagster then has the example. Later, the ConfigMap with [your pipelines](#your-own-pipelines). |
   | `packageIndex` | Python package index | Keep the default where the cluster reaches the Internet. |
   | `clickhouseStorage` | ClickHouse volume capacity | `20Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks, `dagsterdb`, `supersetdb`, `warehouse`, `pipelines`, `dashboards` and `route`, are
**Healthy**. The first install takes some minutes, most of them for the images and Superset's tables.

The outputs:

| Output | What it is |
|---|---|
| `url` | Superset's address |
| `adminSecret` | The Secret with the username and password of Superset's administrator |
| `dagsterClusterURL` | Dagster's address inside the cluster, for the pods of the project |
| `clickhouseURL`, `clickhouseDatabase` | ClickHouse's address inside the cluster, and the database, `analytics` |
| `clickhouseSecret` | The Secret with the password of the user `analytics`, who may write |
| `clickhouseReader`, `clickhouseReaderSecret` | The user who may only read, and the Secret with their password |

## Open the two pages

**Superset** is at `url`. Sign in as `admin` with this password:

```sh
kubectl -n data-analytics get secret superset-admin -o jsonpath='{.data.password}' | base64 -d
```

**Dagster has no sign-in**, and whoever reaches its page can start its code. So it has no route, and lets in the pods of its own project alone.
Open it through your own access to the cluster, and leave this running:

```sh
kubectl -n data-analytics port-forward service/dagster-dagster-webserver 3000
```

Then open <http://localhost:3000>.

## A first chart

**1. Bring the data in.** On Dagster's page, close the greeting with **Skip**, open **Lineage**, and click **Materialize all**. A run
starts, in a pod of its own, and makes two tables in ClickHouse:

- `orders`: a shop's orders of the last 30 days, made up. This is where a pipeline of yours asks a database, an API or a file.
- `daily_sales`: the orders added up by day, product and country. ClickHouse does this itself, in SQL.

Within a minute both say **Materialized**. Run it again, and the numbers stay the same: a day that comes again replaces what
was there. A pipeline of yours should do so too.

**2. Tell Superset of the table.** On Superset's page, open **Datasets**, and click **+ Dataset**. Choose the database `ClickHouse`, the
schema `analytics` and the table `daily_sales`, and click **Create and explore dataset**.

**3. Draw it.** Choose **Bar Chart**, and click **Create new chart**. Then drag

- `day` to **X-axis**,
- `revenue` to **Metrics**, where a small window offers its sum: click **Save**,
- `product` to **Dimensions**,

and click **Create chart**. It shows what each day brought, by product.

**4. Keep it.** Click **Save**, give it a name, and enter a new name under **Add to dashboard**, such as `Shop`. **Save & go to
dashboard** opens it. More charts of the same table go to the same dashboard.

**5. Keep it fresh.** On Dagster's page, open **Automation**, and turn on the schedule `daily`. From then on it brings the data in every
morning at six, UTC. Superset asks ClickHouse again when its last answer is more than five minutes old.

For questions of the moment there is **SQL**, then **SQL Lab**, in Superset, with the same connection:

```sql
SELECT product, sum(revenue) AS revenue FROM daily_sales GROUP BY product ORDER BY revenue DESC
```

## Your own pipelines

The example is two files: `definitions.py`, which Dagster loads, and `warehouse.py`, with one function for ClickHouse. Take them as a
start, and keep yours in a ConfigMap.

1. Get the two files:

   ```sh
   mkdir pipelines
   for f in definitions.py warehouse.py; do
     kubectl -n data-analytics get configmap dagster-code -o go-template="{{index .data \"$f\"}}" > pipelines/$f
   done
   ```

2. Change them. For a first try, add a table to `definitions.py`, before the schedule, and its name `best_sellers` to the two lists
   behind it, `target` and `assets`:

   ```python
   @dg.asset(deps=[daily_sales], group_name="shop", kinds={"clickhouse"})
   def best_sellers():
       """What sells best, over all days."""
       query(
           """CREATE OR REPLACE TABLE best_sellers ENGINE = MergeTree ORDER BY product AS
           SELECT product, sum(pieces) AS pieces, sum(revenue) AS revenue FROM daily_sales GROUP BY product"""
       )
   ```

3. Make a ConfigMap of the folder:

   ```sh
   kubectl -n data-analytics create configmap pipelines --from-file=pipelines --dry-run=client -o yaml | kubectl apply --server-side -f -
   ```

4. Open the stack in the console, click **Upgrade**, and choose `pipelines` as **Pipeline code**.

**After each later change**, repeat step 3, and start the code again. Its page has the new code within a minute:

```sh
kubectl -n data-analytics rollout restart deployment dagster-dagster-user-deployments-code
```

What `query` in `warehouse.py` does:

| Call | What |
|---|---|
| `query("SELECT ...")` | Gives the rows, as a list of dicts |
| `query("INSERT INTO orders", rows)` | Writes a list of dicts, in one go. ClickHouse likes few large inserts better than many small ones |
| `query("... WHERE day = {day:Date}", day=day)` | Puts a value into the statement safely |

- **The code has** `CLICKHOUSE_URL`, `CLICKHOUSE_DATABASE`, `CLICKHOUSE_USERNAME` and `CLICKHOUSE_PASSWORD` in its environment. The user is `analytics`, who
  may do anything in ClickHouse.
- **Python packages**: the image has Dagster's, with those for S3, Azure and Google Cloud, and pandas and requests. For others, build an image
  on `quay.io/petasus-ai/catalog/dagster/dagster-k8s:1.13.35` with your packages and your code, and name it in a copy of the template: see the
  comments of `dagster-user-deployments` in the values of the app `dagster`.
- **Passwords of your sources**: not in the ConfigMap. Add them to `global.codeEnv` in a copy of the template, by the name of a Secret.
- **A ConfigMap holds 1 MiB**, and no folders in it. Code that outgrows this wants an image too.
- **Each run is a pod**, with up to 1 GiB of memory. Let ClickHouse do the large sums, as `daily_sales` does.

## More people in Superset

Under **Settings**, in **List Users**, give each person an account and a role: `Alpha` for those who make charts and `Gamma`
for those who look at them. Someone with `Gamma` sees the datasets that a role of yours names.

**Superset can only read.** Its connection signs in to ClickHouse as `reader`, who has `SELECT` on the database `analytics` and no other
right. So nobody changes or deletes the data from SQL Lab, not even Superset's administrator.

## From programs

Programs that read take the user `reader`. A first try, in ClickHouse's own pod:

```sh
PASSWORD=$(kubectl -n data-analytics get secret clickhouse-reader -o jsonpath='{.data.password}' | base64 -d)
kubectl -n data-analytics exec clickhouse-0 -- clickhouse client --user reader --password "$PASSWORD" -d analytics \
  -q "SELECT product, sum(revenue) FROM daily_sales GROUP BY product FORMAT PrettyCompact"
```

From any pod in the cluster, over HTTP, here in Python without a package:

```python
import base64, os, urllib.request

ask = urllib.request.Request(
    "http://clickhouse.data-analytics.svc:8123/?database=analytics",
    data=b"SELECT product, sum(revenue) AS revenue FROM daily_sales GROUP BY product FORMAT JSONEachRow",
    headers={"Authorization": "Basic " + base64.b64encode(f"reader:{os.environ['PASSWORD']}".encode()).decode()},
)
print(urllib.request.urlopen(ask).read().decode())
```

A pod in another project needs the password in a Secret of its own project.

## A cluster without the Internet

Superset's image has no driver for ClickHouse. Superset installs it at each start, the package `clickhouse-connect`, some 3 MB with what it
needs, from the address in **Python package index**. Where the cluster does not reach PyPI, enter your mirror of it. Repository
managers such as Nexus and Artifactory have one. The mirror needs the packages `clickhouse-connect`, `backports.zstd`, `lz4`, `certifi` and
`urllib3`, for the processors of your nodes and Python 3.10.

This is also so later: when the index is away at the moment that Superset's pod starts again, Superset waits for it. Dagster and ClickHouse
need nothing.

If you have no mirror, build an image on Superset's with the package in it, and name it in a copy of the template, with `drivers: []`.

## When you delete the stack

The data in ClickHouse, the dashboards, the history of the runs and the passwords stay in the project. Installing the stack again picks them
up. Let running pipelines end first.

To free the space, delete the PVC `data-clickhouse-0` and the Secrets in the project `data-analytics`, and
[the databases](postgresql.md#after-you-delete-the-stack), which run on until then. Your ConfigMap `pipelines` is not the stack's, and stays too.

For a backup, take the volume of ClickHouse, the database `superset-db`, and the Secret `superset-key` with it: without the key, Superset
cannot read the passwords of its connections. The stack makes no backup.

## Limits

- **Three servers protect the two PostgreSQL alone.** ClickHouse, Dagster and Superset have one replica each. When the
  node of one is lost, its part is away until the pod runs elsewhere, and the data in ClickHouse is lost if the volume was on that node.
- **Dagster asks nobody who they are.** Whoever may forward ports in the project can start and change runs, and any pod in the project can.
- **The connection `ClickHouse` belongs to the stack.** Each start of Superset puts its address, user and password right again, and makes it anew if it
  was deleted. Make another one for another user.
- **A query in Superset has little time**: half a minute in SQL Lab, a minute for a chart. Longer sums belong into a pipeline, which
  leaves a table to draw.
- **The logs of what your code prints are not kept.** What it says with `context.log` is, with the events of the run. The app's value
  `computeLogManager` can keep the rest in an S3 store.
- **Superset's image is the one for developers**, as the other has no drivers at all. It is large, and has no browser, so reports
  by mail hold no pictures.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not under **Stacks** | The app `cloudnative-pg` is not there, or was installed less than 10 minutes ago | Install it, and wait |
| The task `dashboards` waits, and the pod `superset-...` stays at `Init` or in `Init:CrashLoopBackOff` | It does not reach the Python package index | See `kubectl -n data-analytics logs deploy/superset -c setup`, and check **Python package index** |
| `daily_sales` is not in the list of tables in Superset | The pipeline has not run yet, or Superset remembers the list of before | Run it, and click the button to load the tables again beside the list |
| Dagster's page shows `SSL SYSCALL error: EOF detected` or `SSL connection has been closed unexpectedly` | Another server took over the database, and the page still had a connection to the old one | Load the page again. It takes a few tries |
| Your change does not come to Dagster's page, and the pod `dagster-dagster-user-deployments-code-...` is in `Error` or `CrashLoopBackOff` | The new code does not load. The code before it runs on | See `kubectl -n data-analytics logs -l deployment=code --tail=20`. After a repair, repeat step 3 and the restart |
| Superset has no ClickHouse connection with that name | Somebody gave it another name, which it keeps | Look for the backend `clickhousedb` under **Settings**, then **Database Connections** |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
