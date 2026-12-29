# IoT Monitoring

The stack template `iot-monitoring` collects what sensors, machines and other devices measure, and shows it:

- **NATS** takes the messages of the devices over MQTT, the usual protocol for such devices, and keeps them for two days in a
  stream on its volume.
- **InfluxDB 3 Core**, a database for time series, holds the measurements. A small pod beside it takes the messages from the stream
  and writes each as a row. What comes while InfluxDB is away waits in the stream, and is written later.
- **Grafana** has InfluxDB as its data source and a first dashboard, **Sensors**, which shows every device and every number it
  sends, without any setup. It is on a route of the cluster's shared gateway.

Devices outside the cluster reach MQTT through the same hostname, encrypted, over WebSocket. A cluster takes one, in the project
`iot-monitoring`.

This page is for the user who installs the stack, and for those who program the devices.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 0.2 CPU and 0.9 GiB requested; the memory limits add up to 5.8 GiB |
| Storage | 35 GiB by default, from the default storage class: 20 for the measurements, 10 for the messages, 5 for Grafana |
| Disk of a node | 0.7 GB of images, compressed, and more once unpacked |
| Pod Security | The level `restricted` is enough |
| Load balancer | Only for devices outside the cluster that cannot use MQTT over WebSocket |
| Internet | For nothing but the images |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `iot-monitoring`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **IoT Monitoring**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `iot-monitoring` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough for a start:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `iot-monitoring.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `mqttService` | MQTT service type | `ClusterIP` by default. See [Devices that cannot use WebSocket](#devices-that-cannot-use-websocket). |
   | `retention` | Data retention period | `90d` by default. You can change it later. |
   | `dataStorage` | Data volume capacity | `20Gi` by default, for the measurements. It counts at the first install only: a later change does not resize the volume. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its five tasks, `broker`, `db`, `grafana`, `mqtt` and `route`, are **Healthy**. That takes a few minutes.

The outputs:

| Output | What it is |
|---|---|
| `url` | Grafana's address |
| `adminSecret` | The Secret with the username and password of Grafana's administrator |
| `mqttWebSocketURL` | Where devices everywhere send |
| `mqttClusterURL` | Where programs in the cluster send |
| `mqttSecret` | The Secret with the password of the devices, in the key `sensor-password` |
| `influxdbURL`, `influxdbSecret`, `natsURL` | For programs in the cluster, see [From programs](#from-programs) |

## Sign in

Open `url`, and sign in as `admin` with the password in the Secret of `adminSecret`:

```sh
kubectl -n iot-monitoring get secret grafana-admin -o jsonpath='{.data.password}' | base64 -d
```

Under **Administration > Users and access**, make accounts for other people, with the role **Viewer** for those who only look.

## Send the first measurements

A device signs in to MQTT as the user `sensor`. It may send, and read nothing. Get its password:

```sh
export SENSOR_PASSWORD=$(kubectl -n iot-monitoring get secret nats-auth -o jsonpath='{.data.sensor-password}' | base64 -d)
```

This program plays three machines of a plant. Write it to `sensor.py`, with your hostname, on any computer that opens Grafana's
page:

```python
import json, math, os, random, time
import paho.mqtt.client as mqtt

HOST = "iot-monitoring.c1.example.org"          # your hostname
PASSWORD = os.environ["SENSOR_PASSWORD"]

client = mqtt.Client(mqtt.CallbackAPIVersion.VERSION2, transport="websockets", protocol=mqtt.MQTTv311)
client.ws_set_options(path="/mqtt")
client.tls_set()                                # leave this out with http, and use port 80
client.username_pw_set("sensor", PASSWORD)
client.connect(HOST, 443)
client.loop_start()

while True:
    for device in "press-1", "press-2", "oven-1":
        warm = 180 if device.startswith("oven") else 40
        values = {"temperature": round(warm + 5 * math.sin(time.time() / 60) + random.random(), 2),
                  "vibration": round(random.random(), 3)}
        client.publish(f"sensors/plant1/{device}", json.dumps(values), qos=1)
    print("sent", values, flush=True)
    time.sleep(2)
```

```sh
pip install paho-mqtt
python sensor.py
```

In Grafana, open **Dashboards > Sensors**. Within seconds it shows three devices, a chart for `temperature` and one for
`vibration`, and the newest messages. Stop the program with Ctrl+C when you have seen enough.

### Your own devices

| What | How |
|---|---|
| Address | `mqttWebSocketURL`: port 443, the path `/mqtt`, with TLS. In the cluster `mqtt.iot-monitoring.svc`, port 1883, without. |
| Protocol | MQTT 3.1.1. NATS refuses MQTT 5. |
| Topic | `sensors/<site>/<device>`, three parts, without spaces and dots. Topics with more or fewer parts are not stored. NATS closes the connection of a device that sends to a topic with a space, or outside `sensors/`. |
| Message | JSON, such as `{"temperature": 21.5, "door": {"open": true}}`, which fills the columns `temperature` and `door_open`. A number alone goes into the column `value`. |
| Time | When NATS got the message. Or the device says it, as `"time"` in the message: `"2026-01-31T14:00:00Z"`, or a number since 1970, in seconds, milliseconds, microseconds or nanoseconds. |
| Quality of service | 1 or 2: NATS confirms each message, and the device sends it again if it does not. With 0 it may get lost on the way. |

**A column keeps its type.** The first message with `temperature` as a number makes it a column of numbers, and a later text in it is
left out. Messages that cannot be stored are in the log of the pod that writes:

```sh
kubectl -n iot-monitoring logs deploy/influxdb3-core-nats-import
```

A new kind of number gets a chart by itself, when the dashboard is loaded again. The dashboard comes with the stack, and Grafana does not
save changes to it: under **Edit**, choose **Save as copy**, and change the copy.

### Devices that cannot use WebSocket

Set `mqttService` to `LoadBalancer`, if your cluster has load balancers. The Service `mqtt` then gets an address of its own, for port
1883:

```sh
kubectl -n iot-monitoring get service mqtt
```

**There is no TLS on that port.** The password and the measurements travel in the clear, so use it only within a network that you
trust, or between a gateway of your own and the cluster. Without a load balancer in the cluster the task `mqtt` never gets Healthy: set the
parameter back.

## From programs

**Read the measurements**, with SQL. They are in the table `readings` of the database `sensors`, with the columns `time`, `site`,
`device` and one for each value:

```sh
TOKEN=$(kubectl -n iot-monitoring get secret influxdb3-core-token -o jsonpath='{.data.token}' | base64 -d)
kubectl -n iot-monitoring exec influxdb3-core-0 -- influxdb3 query --database sensors --token "$TOKEN" \
  "SELECT device, avg(temperature) FROM readings WHERE time > now() - INTERVAL '1 hour' GROUP BY device"
```

Programs in the cluster send the same to `influxdbURL`, `/api/v3/query_sql`, with the header `Authorization: Bearer <token>`. InfluxDB
3 Core has only tokens that may do everything, deleting included, so give it to no one whom you would not give the database.

**Get the messages as they come**, for an alarm or a control: NATS's clients connect to `natsURL` as the user `app`, with the key
`password` of the Secret `nats-auth`, and subscribe to `sensors.>`. The topic `sensors/plant1/press-1` is the subject
`sensors.plant1.press-1` there. This user may do everything in NATS.

## When you delete the stack

The measurements, the messages, the dashboards and the passwords stay in the project. Installing the stack again picks them up, and
devices go on with the same password. While the stack is away nothing takes their messages, and what they do not keep themselves is lost.

To delete the data for good, delete the PVCs and Secrets in the project `iot-monitoring`.

The stack makes no backups. For one of the measurements, copy the volume `data-influxdb3-core-0`, together with the Secret
`influxdb3-core-token`.

## Limits

- **One replica of each part.** When the node of one is lost, it is away until the pod runs elsewhere, and its data is lost if the volume
  was on that node.
- **One password for all devices.** Whoever has it can send as any device. To change it, give the devices the new one after:

  ```sh
  kubectl -n iot-monitoring patch secret nats-auth -p "{\"stringData\":{\"sensor-password\":\"s$(openssl rand -hex 16)\"}}"
  kubectl -n iot-monitoring rollout restart statefulset nats
  ```

  It begins with a letter, as NATS takes one that begins with a digit for a number.
- **Long periods.** InfluxDB 3 Core keeps a file for every ten minutes and does not merge them; InfluxDB's paid edition does. The stack lets one
  query read 15,000 of them, some 100 days. A chart over two months of a million rows took less than a second here; with much more
  data, look at shorter periods, or raise InfluxDB's memory in a copy of the template.
- **5,000 messages a second** is about what the pod that writes gets through, as InfluxDB stores once a second. More than that waits in the stream.
- **Two days or 4 GiB of messages** wait for InfluxDB at most. After that the oldest are lost.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| `Not authorized`, or the connection closes at once | A wrong password, or a user other than `sensor` | Read the password again |
| `Unsupported protocol version` | The device speaks MQTT 5 | Set it to 3.1.1 |
| `WebSocket handshake error` | The path is not `/mqtt`, or the stack is not ready | Check both |
| The device sends, and the dashboard shows nothing | The topic does not have three parts, or the message is no JSON | Look at the log of `influxdb3-core-nats-import` |
| `Query would scan ... Parquet files, exceeding the file limit` | The time shown is longer than 100 days | Choose a shorter one |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
