# Lakehouse

The stack template `lakehouse` keeps tables as open files in an object store, and gives you SQL and
charts over them:

| Part | What it does |
|---|---|
| SeaweedFS | The S3 store with the tables' files, in Apache Iceberg's format |
| Apache Polaris | The catalog: it knows which tables there are, and which files are theirs |
| Trino | Runs SQL over the tables |
| Metabase | The page for people: questions, charts and dashboards |

Polaris and Metabase each have a small PostgreSQL. Only Metabase is open to the outside, by a route on
the cluster's shared gateway. A cluster takes one lakehouse, in the project `lakehouse`.

This page is for the user who installs the stack.

## Install

You need the `cluster-admin` role in the cluster, and nodes with some 6.5 GiB of memory to spare. Under
load the parts take up to 16 GiB together, and 3 GiB more for each further worker. If the cluster has
no domain, the cluster administrator first assigns a hostname to the project `lakehouse`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Lakehouse**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `lakehouse` does not
   exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `lakehouse.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `adminEmail` | Administrator email | You sign in to Metabase with it. No mail is sent to it. The first install only: change it later in Metabase. |
   | `workers` | Trino workers | `1` by default, from 1 to 20. You can change it later. |
   | `tableStorage` | Table volume capacity | `50Gi` by default. The first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for each of the two databases. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its seven tasks, `catalogdb`, `metabasedb`, `storage`, `polaris`, `trino`,
`metabase` and `route`, are **Healthy**. That takes some minutes: Metabase makes its tables at the
first start.

## Sign in

Read the administrator's email and password, and sign in at the output `url`:

```sh
kubectl get secret metabase-admin -n lakehouse -o jsonpath='{.data.email}' | base64 -d; echo
kubectl get secret metabase-admin -n lakehouse -o jsonpath='{.data.password}' | base64 -d; echo
```

There is no setup page: the administrator and the connection to Trino, `Lakehouse`, are there already.
The Secret holds the first password only: a password changed in Metabase is not written back to it.

## Make a table and a chart

Trino has a sample source, `tpch`, whose data it computes. Copy some of it into a table of your own.

1. Read Trino's password, then open its command line, which asks for it:

   ```sh
   kubectl get secret trino-auth -n lakehouse -o jsonpath='{.data.password}' | base64 -d; echo
   kubectl exec -it -n lakehouse deployment/trino-coordinator -- \
     trino --server https://trino.lakehouse.svc:8443 --truststore-path /etc/trino-tls/ca.crt \
     --user trino --password --catalog lakehouse
   ```

2. Make a schema and a table, and change it:

   ```sql
   create schema shop;
   create table shop.orders as
     select orderkey, custkey, orderstatus, totalprice, orderdate from tpch.tiny.orders;
   insert into shop.orders values (999999, 1, 'O', 12.5, date '2026-12-28');
   select orderstatus, count(*) from shop.orders group by orderstatus;
   ```

3. See the table's files in the store, and its versions:

   ```sql
   select file_path, record_count from shop."orders$files";
   select snapshot_id, committed_at, operation from shop."orders$snapshots";
   ```

   Every change makes a version. This reads the table as it was, with a `snapshot_id` from above:

   ```sql
   select count(*) from shop.orders for version as of <snapshot_id>;
   ```

4. In Metabase, open **Admin settings > Databases > Lakehouse** and click **Sync database schema**.
   Metabase looks for new tables by itself once an hour.
5. Make a new question on the table `Orders`: count the rows, by `Orderstatus`. Show it as a bar chart
   and save it.

To query the tables in SQL from Metabase, make a new SQL query. A table's name there is `shop.orders`.

## Connect other programs

The stack's outputs hold what a program inside the cluster needs:

| Output | What it is |
|---|---|
| `trinoURL`, `trinoSecret`, `trinoCA` | Trino's address, the Secret with its username and password, and the ConfigMap with the certificate (`ca.crt`) to verify it with |
| `catalogURL`, `catalogSecret` | The Iceberg REST catalog, and the Secret with `clientId`, `clientSecret`, and both as `credential` |
| `s3Endpoint`, `s3Secret` | The S3 store, and the Secret with `accessKey` and `secretKey` |

- **Trino** takes signed-in clients over TLS only, on port 8443. Its web page is at the same address.
  Open it with `kubectl port-forward -n lakehouse service/trino 8443:8443`, at
  `https://localhost:8443/ui/`. The browser warns of the certificate, which an authority of the stack
  made.
- **Another engine**, such as Spark, takes the catalog's address, the warehouse `lakehouse`, the
  credential and the scope `PRINCIPAL_ROLE:ALL`. It also needs the S3 store's keys: the catalog gives
  out none.
- **Your databases** can be sources of Trino, to join them with the lakehouse's tables in one query. That
  takes a template of your own: export this one, as
  [the web app's guide](three-tier-web-app.md#run-your-own-application) shows, and add a catalog
  beside `lakehouse` in the task `trino`.

## Know before you use it

- **Everyone who may use Trino may read and change every table.** There is one user, `trino`, and
  Metabase signs in as it too. So a Metabase user who may write SQL may do the same: in
  **Admin settings > Permissions**, choose who may.
- **Old versions take space.** Trino deletes them only when told to. From time to time, run:

  ```sql
  alter table shop.orders execute optimize;
  alter table shop.orders execute expire_snapshots(retention_threshold => '7d');
  ```

- **`drop table` deletes the table's files too**, with all its versions.
- **There is one copy of the files.** The store and Trino's coordinator run as one pod each, and the
  stack makes no backup. Back up the store's volume and [the databases](postgresql.md#backups), or keep
  the source of the data.
- **A query that needs more memory than the workers have fails.** It does not slow down instead. Add
  workers for larger queries.
- **Metabase sends no mail** until you give it a mail server in its settings, so a forgotten password
  cannot be reset by mail.
- **The backgrounds of Metabase's maps** come from openstreetmap.org to the browser. Everything else
  stays in the cluster.

## Delete

Deleting the stack leaves the tables, the databases and the passwords in the project `lakehouse`, and
installing the template again picks them up. To free the space, delete these there:

| What | Names |
|---|---|
| Databases, which run on until then ([how](postgresql.md#after-you-delete-the-stack)) | `polaris-db`, `metabase-db` |
| PVCs | `data-seaweedfs-0` |
| Secrets | `seaweedfs`, `polaris-db`, `polaris-root`, `polaris-token`, `polaris-catalog-lakehouse`, `metabase-db`, `metabase-admin`, `metabase-key`, `trino-auth`, `trino-tls`, `trino-internal` |

Delete all of them or none. The files in the store are of no use without the catalog, whose database
knows which file belongs to which table, and a database without its password does not open.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| A new table is not in Metabase | Metabase has not looked since | Sync the schema, as in [Make a table and a chart](#make-a-table-and-a-chart). |
| Metabase has no database `Lakehouse` | Trino did not answer yet, or the administrator's password was changed before the connection was made | Wait some minutes. Read the lines `setup:` in the log of the pod `metabase-...`: they say why. |
| Trino answers `401` or `Authentication failed` | The password is wrong, or missing | Read it again from the Secret `trino-auth`. |
| A client does not trust Trino's certificate | It does not have the stack's authority | Give it `ca.crt` of the ConfigMap `trino-ca`, and use the name `trino.lakehouse.svc`. |
| A query fails with `Query exceeded per-node memory limit` or `Query exceeded distributed user memory limit` | It needs more memory than it may have | Read fewer rows or columns, or add workers. |
| Pods stay `Pending` | The nodes have no memory to spare | Add a node, or free memory. |
| Writes to tables fail, and the store's volume is full | The tables and their old versions fill it | Expire old versions, drop tables, or have the PVC `data-seaweedfs-0` made larger, if its storage class allows it. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
