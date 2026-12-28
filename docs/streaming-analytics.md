# Streaming Analytics

The stack template `streaming-analytics` installs a chain that takes in events, counts them while they
arrive, and keeps them for queries:

```
applications ─→ Kafka topic events ─┬───────────────────────────────────→ ClickHouse table events
                                    └→ Flink, counts each minute
                                          └→ Kafka topic events-per-minute → ClickHouse table events_per_minute
```

Kafka UI, on the cluster's shared gateway, shows the topics and their messages. A small generator sends
sample events, so that there is something to see from the start.

A cluster takes one, in the project `streaming-analytics`.

This page is for the user who installs the stack.

## Before you install

The template is in the App Store once the cluster has a shared gateway and the operators of Kafka and
Flink. The operators are two apps of the App Store: install each once, in any project, with its
default values.

| App | What it does |
|---|---|
| `strimzi-kafka-operator` | Runs the Kafka clusters of every project |
| `flink-operator` | Runs the Flink jobs of every project |

Install them in a project of their own, such as `streaming-operators`. The template appears within
10 minutes after. You need the `cluster-admin` role in the cluster, for the operators and for the
stack.

With the default values the stack asks for about 5 GiB of memory, and its volumes for 31 GiB. With
three Kafka replicas it asks for 2 GiB of memory and 20 GiB of volumes more.

If the cluster has no domain, the cluster administrator first assigns a hostname to the project
`streaming-analytics`, as [the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for
`git-server`.

## Install

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Streaming Analytics**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `streaming-analytics` does
   not exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `streaming-analytics.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `kafkaReplicas` | Kafka replicas | `1` by default. Choose `3` for a Kafka that keeps working without one of its brokers. It cannot be changed later. |
   | `kafkaStorage` | Kafka volume capacity | `10Gi` by default, for each broker. Kafka keeps messages for 7 days. |
   | `clickhouseStorage` | ClickHouse volume capacity | `20Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `sampleGenerators` | Sample event generators | `1` by default. `0` stops the sample events. You can change it later. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its eight tasks are **Healthy**.

## See the events in Kafka

Open the output `url` and sign in. The username is `admin`, and the password is in the Secret of the output
`kafkaUISecret`: open it in the project's **Secrets**, or run

```sh
kubectl get secret kafka-ui-admin -n streaming-analytics -o jsonpath='{.data.password}' | base64 -d
```

Under **Topics**, open `events` and then **Messages**. Each sample is an event of a web shop:

```json
{"event_time":"2026-12-28T13:51:01.000Z","type":"purchase","product":"laptop","user_id":7,"amount":10.5}
```

The topic `events-per-minute` holds what Flink makes of them, one message for each minute and type:
how many events, from how many users, and the sum of the amounts.

To send an event of your own, open `events` and click **Produce Message**. Paste the line above as the value,
with the current time in UTC and another type, such as `refund`.

## Query them in ClickHouse

Open a ClickHouse client in its pod. It signs in by itself:

```sh
kubectl exec -it clickhouse-0 -n streaming-analytics -- clickhouse client --database analytics
```

The counts of the last minutes, as Flink made them:

```sql
SELECT * FROM events_per_minute FINAL ORDER BY minute DESC, type LIMIT 12;
```

The best sellers of the last hour, from the events themselves:

```sql
SELECT product, count() AS sold, round(sum(amount), 2) AS revenue
FROM events
WHERE type = 'purchase' AND event_time > now() - INTERVAL 1 HOUR
GROUP BY product ORDER BY revenue DESC;
```

An event is in the table `events` a few seconds after it is sent. A minute is in `events_per_minute` about 15
seconds after it ends: Flink waits 5 seconds for late events, and ClickHouse reads in batches.

Always write `FINAL` with `events_per_minute`. After a restart Flink may send a minute's counts again, and `FINAL`
takes the last ones.

Other applications of the cluster use the outputs `clickhouseURL`, `clickhouseDatabase` (the database and the username) and
`clickhouseSecret`, and Metabase or Grafana can draw charts from it.

## Send your own events

1. Set the parameter `sampleGenerators` to `0`.
2. Send JSON to the topic `events` at the address of the output `bootstrapServers`, with the fields of the
   sample. `event_time` is in UTC, as above. A message that is not such JSON is left out by both ClickHouse and
   Flink, without an error.

Kafka has no sign-in and no encryption here. So it lets in the pods of the project `streaming-analytics` only, where
the cluster's network enforces network policies. Run your application in that project, or make a copy of the
template and add your project to `networkPolicyPeers` of the listener, in the task `kafka`.

For other fields or another calculation, export the template, as
[the three-tier web app's guide](three-tier-web-app.md#run-your-own-application) says, and change three places together: the
SQL of the task `flink`, the SQL of the task `tables`, and the generator in the task `sample`. The SQL in the task `tables` makes
tables that are missing, and changes none that exist.

## See the Flink job

Flink's web page has no sign-in, so it has no route. Open it through your own computer:

```sh
kubectl port-forward service/events-per-minute-rest 8081 -n streaming-analytics
```

and go to `http://localhost:8081`. The page shows the job, its load and its checkpoints, and changes
nothing.

Flink saves where it is every 30 seconds, on a volume of its own. After a restart, or a change of the job, it goes on
from there, and no event is lost from the counts.

## What stays after deletion

| Stays in the project | Goes |
|---|---|
| ClickHouse's volume, with every event and count | The Kafka cluster, with its topics, messages and volumes |
| The passwords, in the Secrets `clickhouse` and `kafka-ui-admin` | Flink's job and its state |

Installing the stack again picks up ClickHouse's data and the passwords, with a new and empty Kafka. Delete the PVC
`data-clickhouse-0` and the two Secrets to free the space.

Delete the stack before the two operator apps. Without its operator, a topic or a Flink job cannot be deleted, and
the stack's deletion waits for it.

## Limits

- ClickHouse and Flink have one replica each. While one restarts, events wait in Kafka and none are lost.
- An event more than 5 seconds late is in the table `events`, but not in the counts of its minute.
- The state of the job goes through Flink's JobManager, which takes up to 5 MB for each part of the job. A job
  with a larger state needs S3 for its checkpoints.
- Flink's image has no Kafka connector. A step before Flink starts copies it from an image of the
  [StreamsHub](https://github.com/streamshub/flink-sql) project. It downloads nothing from the Internet.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | The cluster has no shared gateway, or one of the two operators is missing | Install both apps, and wait 10 minutes. |
| The task `topics` does not become healthy | Kafka does not start | See the pod `stream-node-0`, and the status of the Kafka resource: `kubectl describe kafka stream -n streaming-analytics`. |
| The task `flink` does not become healthy | The job does not start | `kubectl describe flinkdeployment events-per-minute -n streaming-analytics` shows the error. |
| Your events are not in ClickHouse | They are not JSON with the fields above | Look at them in Kafka UI. |
| Events come in, but no new minute is counted | The time in `event_time` is not the current time in UTC, or no newer event has come | A minute ends for Flink when an event of a later one arrives. |
| An application cannot reach Kafka | It runs in another project | See [Send your own events](#send-your-own-events). |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting).
