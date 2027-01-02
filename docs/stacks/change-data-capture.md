# Change Data Capture

The stack template `change-data-capture` copies each change of a PostgreSQL database into a database for analytics, seconds after it is
made. The applications that write to the database need no change, and reports no longer slow them down:

- **Debezium** reads the database's log, in which PostgreSQL writes every change before it makes it.
- **Apache Kafka** carries the changes, and keeps them for seven days.
- **ClickHouse** takes them into one table, `changes`, which has the rows as they are now and as they were.

It starts with a sample database, a shop with one table, so that you can see it work. Then you name your own.

The stack has no web page. A cluster takes one, in the project `change-data-capture`.

This page is for the user who installs the stack, and for those who ask ClickHouse.

## Install

You need the `cluster-admin` role in the cluster. The template is in the App Store once the cluster has three operators, each a Helm
app:

- `cloudnative-pg`, which runs the sample database: see
  [The database of a stack](postgresql.md#before-the-first-of-these-stacks);
- `strimzi-kafka-operator`, which runs Kafka, and `debezium-operator`, which runs Debezium. Install them the same way.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Change Data Capture**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `change-data-capture` does not
   exist, the stack creates it in that workspace.
3. Keep the parameters as they are for the sample database, but check these:

   | Parameter | Label | Value |
   |---|---|---|
   | `kafkaReplicas` | Kafka replicas | `1` by default, or `3`, which works on without one of them. It cannot be changed later. |
   | `kafkaStorage` | Kafka volume capacity | `10Gi` by default, for each broker. It has to hold the changes of seven days. |
   | `clickhouseStorage` | ClickHouse volume capacity | `20Gi` by default. It counts at the first install only. |

   The parameters that begin with **Source** are for [your own database](#your-own-database).

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks, `sample`, `kafka`, `clickhouse`, `topic`, `tables` and `debezium`, are **Healthy**. The first
install takes some minutes.

The outputs:

| Output | What it is |
|---|---|
| `clickhouseURL` | The address inside the cluster of ClickHouse's HTTP interface |
| `clickhouseDatabase` | The database in ClickHouse, `analytics` |
| `clickhouseUsername` | The user of ClickHouse |
| `clickhouseSecret` | The Secret with the password for it |
| `bootstrapServers` | Kafka's address, for programs of the project that read the topic `changes` too |

## See it work

1. Ask ClickHouse for the orders. It has the three that the sample began with:

   ```sh
   PASSWORD=$(kubectl -n change-data-capture get secret clickhouse -o jsonpath='{.data.password}' | base64 -d)
   kubectl -n change-data-capture exec clickhouse-0 -- clickhouse client --user analytics --password "$PASSWORD" \
     --database analytics -q "SELECT * FROM orders"
   ```

2. Change the sample database:

   ```sh
   kubectl -n change-data-capture exec shop-1 -c postgres -- psql -d shop \
     -c "UPDATE orders SET status = 'shipped' WHERE id = 1" \
     -c "DELETE FROM orders WHERE id = 2" \
     -c "INSERT INTO orders (customer, product, amount) VALUES ('Dan', 'tea', 9.99)"
   ```

3. Ask again some seconds later. The first order is `shipped`, the second is gone, and there is a new one. The table `changes` still knows
   the second, and what the first was before:

   ```sql
   SELECT time, op, before, after FROM changes ORDER BY time, position
   ```

## The table changes

| Column | What |
|---|---|
| `time` | When the source made the change, in UTC |
| `position` | Its place in the source's log. Of two changes of a row, the later has the larger one |
| `schema`, `table` | The table in the source |
| `key` | The row's primary key, as JSON |
| `op` | `c` made, `u` changed, `d` deleted, `r` was there when the copy began |
| `before`, `after` | The row before and after the change, as JSON. `null` where there is none |

`before` has only the primary key, or nothing, unless the source's table has the setting
`ALTER TABLE <table> REPLICA IDENTITY FULL`, as the sample's has.

A view makes the rows of one table of it. This one is for a table `items` with an `id` and a `name`:

```sql
CREATE VIEW items AS
SELECT JSONExtractUInt(row, 'id') AS id, JSONExtractString(row, 'name') AS name
FROM
(
    SELECT argMax(after, (time, position)) AS row, argMax(op, (time, position)) AS last
    FROM changes
    WHERE `schema` = 'public' AND `table` = 'items'
    GROUP BY key
)
WHERE last != 'd'
```

A number with decimals comes as text, so that it stays exact: `toDecimal64OrZero(JSONExtractString(row, 'amount'), 2)`. Times come as
microseconds since 1970, or as text where the column has a time zone.

- A new table in the source needs nothing here, if it is in the publication and **Source tables** matches it.
- A change can come twice, as after a restart. ClickHouse drops the second in its own time. To count changes exactly, write
  `FROM changes FINAL`.

To look at the data in the browser, use the template [Streaming Analytics](streaming-analytics.md) or a Grafana with ClickHouse's
data source, with the address and the user of the outputs.

## Your own database

It has to be PostgreSQL 14 or later, and the cluster has to reach it.

1. The database has to write what Debezium needs into its log. `SHOW wal_level` has to say `logical`. If it does not, a
   superuser sets it, and the server has to start again:

   ```sql
   ALTER SYSTEM SET wal_level = 'logical'
   ```

   Databases of the app `postgresql-cluster` have it already. In a cloud's database it is a setting of the provider.

2. Limit how much of its log the database keeps for Debezium. Without a limit it keeps all of it while Debezium is away, until its disk is
   full. Choose what your disk can spare:

   ```sql
   ALTER SYSTEM SET max_slot_wal_keep_size = '10GB';
   SELECT pg_reload_conf();
   ```

   For the app `postgresql-cluster`, which does not allow `ALTER SYSTEM`, set its value `parameters` instead:
   `{max_slot_wal_keep_size: 10GB}`.

3. Make a user for Debezium, and a publication, which names the tables. Do it in the database itself, as a superuser. For the app
   `postgresql-cluster` that is `kubectl -n <project> exec -it <release>-1 -c postgres -- psql -d <database>`, if the first
   server is the main one:

   ```sql
   CREATE ROLE debezium LOGIN REPLICATION PASSWORD '<password>';
   GRANT CONNECT ON DATABASE <database> TO debezium;
   GRANT pg_read_all_data TO debezium;
   CREATE PUBLICATION change_data_capture FOR ALL TABLES;
   ```

   For some tables only, write `FOR TABLE orders, customers`, and give the user `SELECT` on those, and `USAGE` on their schema,
   instead of `pg_read_all_data`.

   A table without a primary key takes no `UPDATE` and no `DELETE` any more once it is in a publication. Give it one, or
   `ALTER TABLE <table> REPLICA IDENTITY FULL`.

4. Put the password into the project:

   ```sh
   kubectl -n change-data-capture create secret generic source-password --from-literal=password=<password>
   ```

5. Open the stack in the console, click **Upgrade**, and enter the **Source** parameters: the host, the port, the database, the username
   `debezium`, the Secret, and the tables. `public\..*` is every table of the schema `public`; `public\.orders,public\.customers`
   is two.

Debezium first copies the tables as they are, and then the changes. Both go into the same table `changes`. If the sample's rows are in your
way, delete them: `ALTER TABLE changes DELETE WHERE 1`, before you upgrade.

The sample database runs on, at a small size. Nothing needs it any more.

### When you no longer copy from a database

A database keeps its log for Debezium until you say that nobody will come for it. After you deleted the stack, or named another source,
do this in the old one:

```sql
SELECT pg_drop_replication_slot('change_data_capture');
DROP PUBLICATION change_data_capture;
```

## What stays when you delete the stack

ClickHouse's volume, with all changes, and its password stay in the project. The sample database, the messages in Kafka, and how far
Debezium had read go.

Installing the stack again picks ClickHouse's data up, and Debezium copies the tables anew. **A row that was deleted in the source while there was no stack stays in ClickHouse**, as nobody saw it go.
To begin clean, run `TRUNCATE TABLE changes` first.

To free the space, delete the PVC of `clickhouse` and the Secret `clickhouse` in the project `change-data-capture`.

## Limits

- **One source at a time**, and PostgreSQL only. Debezium reads others, such as MySQL and MongoDB. For them, write a `DebeziumServer` of
  your own that sends to the topic `changes`.
- **Changes of the tables' form do not come**, only those of the rows. A new column is in `after` from the next change of a row on.
- **Kafka has no sign-in.** Where the cluster's network enforces NetworkPolicies, only the project's pods reach it.
- **The password travels to ClickHouse unencrypted**, inside the cluster.
- **One ClickHouse server, and no backup.** The source still has the rows as they are now, but not as they were.
- **A source with several servers can lose Debezium's place** when another of them takes over: the slot is only on the one that failed. The
  changes made around that time may be missing. To be sure, delete the stack and install it again, which copies the tables anew.
- **It is for reading.** What you change in ClickHouse does not go back.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | An operator is missing | Install `cloudnative-pg`, `strimzi-kafka-operator` and `debezium-operator` |
| The task `debezium` does not become Healthy | Debezium does not get into the source | See the log of the pod that begins with `debezium`: `kubectl -n change-data-capture logs deployment/debezium` |
| Its log says `permission denied for database`, `Publication ... does not exist`, `must be superuser or replication role` or `logical decoding requires wal_level` | A step of [Your own database](#your-own-database) is missing | Do it. Debezium tries again by itself |
| Its log says that the slot is lost, or cannot be read any more | Debezium was away for longer than the database keeps its log | Drop the slot in the source, delete the stack and install it again |
| A table does not come | It is not in the publication, or **Source tables** does not match it | `SELECT * FROM pg_publication_tables` in the source |
| The source's disk fills up | A slot that nobody reads | See [When you no longer copy from a database](#when-you-no-longer-copy-from-a-database) |
