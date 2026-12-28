# Distributed Tracing

The stack template `distributed-tracing` installs what an application's traces need: the
OpenTelemetry Collector to send them to, Tempo to keep them, in S3 storage of its own (SeaweedFS),
and Grafana to search and read them, with a route on the cluster's shared gateway.

A trace follows one request through all the services it passes: which called which, how long each
took, and where it failed.

A cluster takes one, in the project `distributed-tracing`. Applications in any project may use it.

This page is for the user who installs the stack.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `distributed-tracing`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Distributed Tracing**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `distributed-tracing`
   does not exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `distributed-tracing.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `retention` | Trace retention period | `168h` by default, 7 days. Tempo deletes older traces. You can change it later. |
   | `traceStorage` | Trace volume capacity | `20Gi` by default. It counts at the first install only: a later change does not resize the volume. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its five tasks, `storage`, `tempo`, `collector`, `grafana` and `route`, are
**Healthy**.

## Sign in

The stack's page shows these outputs:

| Output | What it is |
|---|---|
| `url` | Grafana's address |
| `adminSecret` | `distributed-tracing/grafana-admin`, the Secret with the administrator's username and password |
| `otlpHttpEndpoint` | `http://otel-collector.distributed-tracing.svc:4318`, where applications in the cluster send traces |
| `otlpGrpcEndpoint` | `http://otel-collector.distributed-tracing.svc:4317`, the same over gRPC |
| `tempoURL` | `http://tempo.distributed-tracing.svc:3200`, Tempo's address, for another Grafana's data source |

Read the administrator's password, and sign in at `url`:

```sh
kubectl get secret grafana-admin -n distributed-tracing -o jsonpath='{.data.username}' | base64 -d; echo
kubectl get secret grafana-admin -n distributed-tracing -o jsonpath='{.data.password}' | base64 -d; echo
```

The Secret holds the first password only: a password changed in Grafana is not written back to it.

## Send a first trace and see it

This sends one trace by hand, of a service `shop` that asks a service `shop-db`. In one terminal,
open the collector on your computer:

```sh
kubectl port-forward -n distributed-tracing svc/otel-collector 4318
```

In another (`bash` or `zsh`):

```sh
TRACE=$(openssl rand -hex 16); ROOT=$(openssl rand -hex 8); NOW=$(date +%s)
curl http://localhost:4318/v1/traces -H 'Content-Type: application/json' -d '{"resourceSpans":[
  {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"shop"}}]},
   "scopeSpans":[{"spans":[{"traceId":"'$TRACE'","spanId":"'$ROOT'","name":"GET /cart","kind":2,
     "startTimeUnixNano":"'$NOW'000000000","endTimeUnixNano":"'$NOW'300000000"}]}]},
  {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"shop-db"}}]},
   "scopeSpans":[{"spans":[{"traceId":"'$TRACE'","spanId":"'$(openssl rand -hex 8)'","parentSpanId":"'$ROOT'",
     "name":"SELECT cart","kind":3,
     "startTimeUnixNano":"'$NOW'050000000","endTimeUnixNano":"'$NOW'250000000"}]}]}]}'
echo; echo $TRACE
```

The answer `{"partialSuccess":{}}` means that the collector took it.

In Grafana, open **Explore**. The data source **Tempo** is chosen already.

- Choose the query type **Trace ID**, enter the ID that the last line printed, and press Enter. The
  trace opens: `GET /cart` of `shop`, and in it `SELECT cart` of `shop-db`.
- Choose **TraceQL**, enter `{ resource.service.name = "shop" }` and press Shift+Enter, to find every
  trace that `shop` is in. A new trace is in the search after about a minute.

For more traces, let OpenTelemetry's generator send some from inside the cluster. It needs its image
from the Internet or a mirror:

```sh
kubectl run telemetrygen -n default --rm -i --restart=Never \
  --image=ghcr.io/open-telemetry/opentelemetry-collector-contrib/telemetrygen:v0.167.0 -- \
  traces --otlp-endpoint otel-collector.distributed-tracing.svc:4317 --otlp-insecure \
  --traces 20 --service demo
```

What this shows of the parts: the collector took the traces and passed them to Tempo; Tempo answers
from its volume at first, and writes them to the bucket `tempo` of the S3 storage within minutes;
Grafana asks Tempo.

## Send your application's traces

Applications send traces with an OpenTelemetry SDK or agent, for which most languages have one that
needs no change of the code. Set these variables in the application's containers, in any project:

```yaml
env:
- {name: OTEL_SERVICE_NAME, value: shop}
- {name: OTEL_EXPORTER_OTLP_ENDPOINT, value: "http://otel-collector.distributed-tracing.svc:4318"}
- {name: OTEL_EXPORTER_OTLP_PROTOCOL, value: http/protobuf}
# Only traces are kept here.
- {name: OTEL_METRICS_EXPORTER, value: none}
- {name: OTEL_LOGS_EXPORTER, value: none}
```

For gRPC, use the port `4317` and the protocol `grpc`.

The collector takes metrics and logs too, counts them in its own log and drops them. To keep them,
or to send traces to a second place, copy the template and give the task `collector` more exporters,
under `alternateConfig`. The comments in the app's values show how.

## What stays after deletion

Deleting the stack leaves in the project `distributed-tracing`:

- the volumes: the traces (of the S3 storage and Tempo) and Grafana's data, such as dashboards and
  users
- the Secrets with Grafana's administrator and the S3 storage's keys

Installing the stack again picks them up. To free the space, delete the PVCs and the Secrets there,
all of them together.

## Limits

- **One replica of each part.** While one restarts, the page or the traces wait. The collector
  holds up to 1,000 batches in memory and tries for 5 minutes to deliver each; what is in its memory
  is lost when its pod stops.
- **No sign-in for sending and for Tempo.** Any pod in the cluster may send traces to the collector
  and read them from Tempo. Traces can hold addresses and query texts: do not put secrets in them. A
  NetworkPolicy of the project can limit who reaches them.
- **From inside the cluster only.** The route is Grafana's; the collector has none.
- **No metrics from traces.** Tempo can make request rates and a service graph from the traces, but
  needs a Prometheus to write them to. It is off, and Grafana's query type **Service Graph** shows
  nothing. The cluster's own monitoring is apart from this stack.
- **A full volume stops new traces.** Watch the volume of `tracing-s3`, and choose a shorter
  `retention` before it is full.
- **Nothing is fetched from the Internet.** Grafana has the data source plugins of its image only, and
  not its Drilldown apps.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| Grafana finds no traces | They are newer than a minute, or the time range at the top does not hold them | Wait and run the query again, with **Last 1 hour**. |
| Still none | The application does not reach the collector | Read the application's log for export errors. Check the address and that the port fits the protocol: `4318` for `http/protobuf`, `4317` for `grpc`. |
| The collector's log says `Exporting failed` | Tempo does not answer | See the pod `tempo-0` in the project, and its log. |
| Tempo does not become ready, and its log names the bucket | The S3 storage does not answer, or its volume is full | See the pods of `tracing-s3`, and the volume's use. |
| Grafana's sign-in is refused with the Secret's password | The password was changed in Grafana | Use the changed one. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
