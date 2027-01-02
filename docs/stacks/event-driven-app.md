# Event-Driven App

The stack template `event-driven-app` installs what an application needs that events drive, with a small sample that uses all of it:

- **Kafka** takes the events and keeps them for 7 days, on three brokers. Whoever is interested in them reads them, at its own pace.
- **Temporal** runs workflows: code of several steps that goes on where it stopped after a crash, and tries again the steps that
  fail. Its data is in **PostgreSQL**, on three servers.
- **The sample**, a shop that sells nothing, is a web app and a worker. The web app is on a route of the cluster's shared gateway.

```
web app ──→ Kafka topic orders ──→ worker ──→ Temporal: a workflow for each order
   ↑                                                        │ reserve, pay, pack, publish
   └───────────── Kafka topic order-results ←───────────────┘
```

The template is there to copy: set your own images in the copy, and your application gets the same Kafka and Temporal. A cluster
takes one, in the project `event-driven-app`. A copy has a project of its own.

This page is for the user who installs the stack, and for those who write the application.

If you want to count events rather than act on each, see [Streaming Analytics](streaming-analytics.md).

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 1.1 CPU and 4.6 GiB requested; the memory limits add up to 11.1 GiB. With one broker and one database server, 0.5 CPU and 2.1 GiB requested |
| Storage | 60 GiB by default, from the default storage class: 10 for each of the three brokers of Kafka, and 10 for each of the three servers of the database |
| Operators | The apps `strimzi-kafka-operator` and `cloudnative-pg`, see below |
| Pod Security | Any level, `restricted` too |
| Internet | The sample's two pods get Python packages from PyPI each time a new one starts: 24 MB in all. See [A cluster without the Internet](#a-cluster-without-the-internet) |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `event-driven-app`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

**First the two operators**: install these apps from the App Store, once for the whole cluster, each with its default values, in
projects of their own, such as `strimzi` and `cloudnative-pg`. The template appears under **Stacks** within 10 minutes after.

| App | What it does |
|---|---|
| `strimzi-kafka-operator` | Runs the Kafka clusters of every project |
| `cloudnative-pg` | Runs the PostgreSQL of every project, see [The database of a stack](postgresql.md) |

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Event-Driven App (Kafka, Temporal)**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `event-driven-app` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain and the Internet, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `event-driven-app.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `kafkaReplicas` | Kafka replicas | `3` by default, or `1`, for a trial. It cannot be changed later. |
   | `kafkaStorage` | Kafka volume capacity | `10Gi` by default, for each broker. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for a trial. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |
   | `dbStorage` | Database volume capacity | `10Gi` by default, for each server. It holds the workflows: those that run, and those that ended in the last 3 days. |
   | `packageIndex` | Python package index | `https://pypi.org/simple` by default, for the sample alone. |

   The capacities count at the first install. A larger one later grows the volumes only where their storage class allows that.

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its eight tasks, `kafka`, `db`, `topics`, `temporal`, `sample`, `web`, `worker` and `route`, are **Healthy**.
That takes a few minutes, most of them for the images.

The outputs:

| Output | What it is |
|---|---|
| `url` | The sample's address |
| `bootstrapServers` | Kafka's address inside the cluster |
| `temporalAddress`, `temporalNamespace` | Temporal's address inside the cluster, and the namespace there that holds the workflows |
| `temporalURL` | Temporal's web page, see [Look into the workflow](#look-into-the-workflow) |
| `databaseSecret` | The Secret with the username and password of Temporal's database |

**There is nothing to sign in to.** The sample is open to everybody who reaches the gateway. So it shows nothing but pretended orders,
takes no text from its visitors, and takes 20 orders at once at most, then one a second. Kafka and Temporal have no sign-in either, and so no
route: they let in the pods of the project `event-driven-app` alone, where the cluster's network enforces network policies.

## Follow an order

Open `url`, and order 2 × tea. The order says **waiting**, and after some 13 seconds **shipped**, `paid at try 2, then packed`. Order 12
of something: that is **rejected** at once, `only 10 in stock`. The page loads itself again while an order waits.

What happened to the first one:

1. The web app wrote an event to the topic `orders`, and was done with it.
2. The worker read the event, and started a workflow in Temporal, `order-` with the order's number.
3. The workflow reserved the goods and paid. The payment failed, as the sample's always does the first time, and Temporal tried it
   again 2 seconds later.
4. It waited 10 seconds for the packing, and wrote the result to the topic `order-results`, which the web app reads.

See both events in Kafka. The command ends by itself after 10 seconds without a new one, with a `TimeoutException`:

```sh
kubectl -n event-driven-app exec events-node-0 -c kafka -- bin/kafka-console-consumer.sh --bootstrap-server localhost:9092 \
  --include 'orders|order-results' --from-beginning --timeout-ms 10000 --formatter-property print.key=true
```

### Look into the workflow

Temporal's page has no sign-in, so open it through your own computer:

```sh
kubectl -n event-driven-app port-forward service/temporal-ui 8080:80
```

Go to `http://localhost:8080`, and open the workflow `order-...`. Its history shows each step with what went in and came out. `pay` has the
attempt 2, and the failure of the first.

### Stop the worker in the middle

This is what the two are for. Order something, and take the worker away while the order waits:

```sh
kubectl -n event-driven-app scale deployment/worker --replicas=0
```

Order two more. The page takes them, as it needs only Kafka. All three wait. Then bring the worker back:

```sh
kubectl -n event-driven-app scale deployment/worker --replicas=1
```

It gets its packages again, and within a minute or so all three are **shipped**: the first workflow went on from the step where it was,
without paying twice, and the other two events were still in Kafka.

### Send an order from another program

Any program in the project may write to the topic. Here Kafka's own tool does, in a broker's pod:

```sh
echo "{\"id\": \"my-order-1\", \"item\": \"coffee\", \"quantity\": 3, \"time\": \"$(date -u +%FT%T)\"}" |
  kubectl -n event-driven-app exec -i events-node-0 -c kafka -- bin/kafka-console-producer.sh \
  --bootstrap-server localhost:9092 --topic orders
```

The order is on the page. Send it again, and nothing is shipped twice: the workflow `order-my-order-1` is there already, and the
worker's log says so.

```sh
kubectl -n event-driven-app logs deployment/worker --tail=5
```

## Run your own application

The sample's source is in the task `sample` of the template, about 350 lines of Python. `worker.py` is the one to read: how an
event becomes a workflow exactly once, and what is a step.

Your images must run as a user other than root, and take their settings from environment variables.

1. Export the template, and give the copy its name, project and hostname, as
   [the three-tier web app's guide](three-tier-web-app.md#run-your-own-application) says. Change `event-driven-app` everywhere: in the
   tasks, in the outputs, and in Kafka's address in the task `kafka`.
2. In the task `topics`, set your own topics, and their names in the Job there.
3. In the values of the task `web`, set your image and its port in place of the sample's, and keep `KAFKA_BOOTSTRAP_SERVERS`:

   ```yaml
   sample: {enabled: false}
   image: {registry: registry.example.com, repository: team/shop, tag: "1.0.0"}
   port: 3000
   env:
   - {name: KAFKA_BOOTSTRAP_SERVERS, value: "{{ .Outputs.kafka.bootstrapServers }}"}
   ```

   [The values to change](three-tier-web-app.md#the-values-to-change) has the others, such as the health checks and the Secret of a
   private registry.
4. In the task `worker`, set your `image`, and take out `command`, `readinessProbe`, `volumeMounts`, `volumes` and `PIP_INDEX_URL`. If
   your image writes to `/tmp`, keep the volume `tmp`: its file system is read-only. It runs as the user 1000.
5. Delete the task `sample`, its name in `dependsOn` of the other two, and the parameter `packageIndex`.
6. Import the file, click **Check**, then **Release**, and install a stack from it.

If people have to sign in to your web app, it has to do that itself.

**What your programs get**, and nothing of it is a secret:

| Variable | Value | In |
|---|---|---|
| `KAFKA_BOOTSTRAP_SERVERS` | `events-kafka-bootstrap.event-driven-app.svc:9092` | `web`, `worker` |
| `TEMPORAL_ADDRESS` | `temporal.event-driven-app.svc:7233` | `worker` |
| `TEMPORAL_NAMESPACE` | `default` | `worker` |
| `PORT` | The value `port` | `web` |

Kafka is without encryption and sign-in (`security.protocol=PLAINTEXT`), and so is Temporal.

**A database for your application** is one more task with `postgresql-cluster`, as `db` is, and the values `database` of `web`. Do not put
your tables into Temporal's: `databaseSecret` is for looking into it, and for backups.

**A small image to begin with** is the sample's own. With `web.py`, `worker.py`, `web.txt` and `worker.txt` in a directory, from

```sh
for f in web.py worker.py web.txt worker.txt; do
  kubectl -n event-driven-app get configmap sample-1.0.0 -o go-template="{{index .data \"$f\"}}" > $f
done
```

this `Dockerfile` makes one image for both:

```dockerfile
FROM python:3.12-slim
WORKDIR /app
COPY web.txt worker.txt ./
RUN pip install --no-cache-dir --require-hashes --only-binary :all: -r worker.txt
COPY web.py worker.py ./
USER 1000
CMD ["python", "-u", "web.py"]
```

In the values of `web`, its port is `8080`. In the task `worker`, give it `command: [python, -u, worker.py]`, and keep
`readinessProbe` and the volume `tmp`.

**When you change a workflow** that has runs which are not over, the new code has to go through their old steps in the same order, or they stop with
a nondeterminism error. Temporal's documentation says how, under *Versioning*. Activities can change at any time.

## Programs in other projects

Kafka and Temporal refuse them. In a copy of the template:

- **Kafka**: add to `networkPolicyPeers` of the listener, in the task `kafka`:
  `- namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: my-project}}`.
- **Temporal**: add `allowedProjects: [my-project]` to the values of the task `temporal`.

Everybody in that project can then read and write all events, and start and end all workflows.

## A cluster without the Internet

Kafka, Temporal and the database need nothing but their images. The sample needs six Python packages, as no image of the catalog has them.
Either

- set `packageIndex` to a mirror of PyPI, such as `https://nexus.example.com/repository/pypi/simple`, that has the files of PyPI
  unchanged, answers without a sign-in, and has a certificate of a public authority; or
- build the image above where there is the Internet, and use it in a copy of the template.

Your own images bring their packages with them, and need neither.

The packages are fixed to their versions, and `pip` refuses a file whose hash is not the one in the template.

## When you delete the stack

| Stays in the project | Goes |
|---|---|
| Temporal's database, which runs on, with every workflow | Kafka, with its topics, events and volumes |
| The database's password, in the Secret `temporal-db` | Temporal itself, the web app and the worker |

Installing the stack again picks up the database. **Workflows that were running go on**, and write their results to the new Kafka. An order
whose workflow had not started is lost with the old one, and the page begins empty. So let the worker read all events before you delete the
stack.

Delete the stack before the operators. Without its operator a topic cannot be deleted, and the stack's deletion waits for it.

To delete the rest for good, see [the database's page](postgresql.md#after-you-delete-the-stack), with `temporal-db` as the name.

**A backup** of the database holds the workflows. The stack makes none, and none of Kafka: the page above says how to turn them on for the
database.

## Limits

- **The web app and the worker have one replica each.** Nothing is lost while one is away: orders wait in Kafka, workflows in Temporal.
  Several work side by side: set `replicas` in a copy. More than three workers need more partitions of `orders`.
- **Temporal has one replica** too. While it restarts, workflows stand still, and go on after.
- **An event may come twice**, after a crash, and a step of a workflow may run twice. The sample is made for it: an order's number is its
  workflow's, and the page keeps one result for each order. An event that comes again more than 3 days after its workflow ended starts a
  new one.
- **An event that is no order** is left out, with a line in the log. An application of value writes such events to a topic of their own.
- **No sign-in for Kafka and Temporal**, see above. Every pod of the project is trusted with everything.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not under **Stacks** | One of the two operators is not there, or was installed less than 10 minutes ago | Install it, and wait |
| The tasks `web` and `worker` wait, and their pods restart | They do not get the packages. The log ends with an error of `pip`, such as `No matching distribution found` | See [A cluster without the Internet](#a-cluster-without-the-internet) |
| The task `topics` does not become healthy | Kafka does not start | See the pod `events-node-0`, and `kubectl -n event-driven-app describe kafka events` |
| Orders stay at **waiting** | The worker is not there, or does not reach Temporal | See its log, as above |
| An order answers `Too many orders` | More than 20 at once, or one a second | Wait a moment |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
