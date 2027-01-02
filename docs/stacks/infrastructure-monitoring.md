# Infrastructure Monitoring

The stack template `infrastructure-monitoring` records what a network consists of, and watches it, from one register:

- **NetBox** is the register: sites, racks, devices, virtual machines, cables and addresses.
- **Zabbix** watches, by ping, SNMP and its own agent, and warns when something is wrong. Every five minutes it takes its hosts from
  NetBox: a device with an address is watched soon after it is registered, and no longer when NetBox says that it is offline.
- **Grafana** shows all of it on one dashboard, **Infrastructure**: which hosts answer, which problems are open, and how the numbers went,
  with links to the host in Zabbix and to the device in NetBox. It reads Zabbix's database, as a user who may only read what was measured.

NetBox and Zabbix each have a PostgreSQL of their own, on three servers. All three pages are on one hostname, through the
cluster's shared gateway: Zabbix at `/`, NetBox at `/netbox/` and Grafana at `/grafana/`. A cluster takes one, in the project
`infrastructure-monitoring`.

This page is for the user who installs the stack, and for those who look after the network.

**It is for your network, not for this cluster.** The platform watches the cluster itself, its nodes and its applications.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 0.9 CPU and 3.2 GiB requested; the memory limits add up to 12.1 GiB |
| Storage | 86 GiB by default, from the default storage class: 20 for each of the three servers of Zabbix's database, 5 for each of NetBox's, 5 for NetBox's files, 5 for Grafana, and 1 for a cache |
| Disk of a node | 1.3 GB of images, compressed, and more once unpacked |
| Operator | The app `cloudnative-pg`, see below |
| Pod Security | The level `restricted` is enough |
| Network | The cluster's nodes reach your devices: by ping, at UDP 161 for SNMP, at TCP 10050 for agents |
| Internet | For nothing but the images |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `infrastructure-monitoring`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Infrastructure Monitoring**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `infrastructure-monitoring` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough for a start:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `infrastructure-monitoring.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. It must be what the browser uses, or NetBox refuses its own forms. |
   | `agentService` | Agent service type | `ClusterIP` by default. `LoadBalancer` is for [agents that report by themselves](#agents-that-report-by-themselves) from outside the cluster. |
   | `metricStorage` | Metrics volume capacity | `20Gi` by default, for each server of Zabbix's database. A larger value later grows the volumes, where their storage class allows it. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks are **Healthy**: `registerdb` and `monitordb` start together, then come `register`, `monitor`,
`grafana` and `route`. It takes some ten minutes, as NetBox and Zabbix each make their tables first.

The outputs:

| Output | What it is |
|---|---|
| `url`, `netboxURL`, `grafanaURL` | The addresses of Zabbix, NetBox and Grafana |
| `zabbixAdminSecret`, `netboxAdminSecret`, `grafanaAdminSecret` | The Secrets with the username and password of each administrator |
| `agentServer` | Where agents and proxies in the cluster report to Zabbix |
| `zabbixAPI`, `netboxAPI` | For programs in the cluster |

## Sign in

Each of the three has accounts of its own. The administrators are `Admin` in Zabbix, with a capital letter, and `admin` in NetBox and
Grafana. This prints the three passwords:

```sh
for app in zabbix netbox grafana; do
  echo "$app $(kubectl -n infrastructure-monitoring get secret $app-admin -o jsonpath='{.data.password}' | base64 -d)"
done
```

Each Secret holds the first password only: one changed on a page is not written back to it. The link between the apps goes on after you
change them, as it has users of its own.

## Register a device, and see it watched

Take an address that answers a ping from the cluster. To try it, a node of the cluster is enough: its address is under
`INTERNAL-IP` in `kubectl get nodes -o wide`.

A device in NetBox stands at a site, is of a type of some manufacturer, and has a role. This program registers all that, on any
computer with Python that opens NetBox's page. Write it to `register.py`, with your hostname:

```python
import json, os, sys, time, urllib.request

NETBOX = "https://infrastructure-monitoring.c1.example.org/netbox"    # your hostname

def ask(method, path, body=None, token=None):
    head = {"Content-Type": "application/json", "Accept": "application/json"}
    if token:
        head["Authorization"] = "Bearer " + token
    request = urllib.request.Request(NETBOX + "/api/" + path, json.dumps(body).encode() if body else None, head, method=method)
    with urllib.request.urlopen(request) as answer:
        return json.load(answer)

# A token that is good for an hour.
until = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + 3600))
token = ask("POST", "users/tokens/provision/", {"username": "admin", "password": os.environ["NETBOX_PASSWORD"], "expires": until})
token = f"nbt_{token['key']}.{token['token']}"

def there(path, key, **fields):
    """The number of the object with that key, made if it is not there."""
    found = ask("GET", f"{path}/?{key}={fields[key]}", token=token)["results"]
    return (found or [ask("POST", path + "/", fields, token)])[0]["id"]

site = there("dcim/sites", "slug", name="Seoul", slug="seoul")
maker = there("dcim/manufacturers", "slug", name="Generic", slug="generic")
model = there("dcim/device-types", "slug", manufacturer=maker, model="Server", slug="server")
role = there("dcim/device-roles", "slug", name="Server", slug="server")

for name, address in zip(sys.argv[1::2], sys.argv[2::2]):
    device = there("dcim/devices", "name", name=name, site=site, device_type=model, role=role, status="active")
    port = there("dcim/interfaces", "device_id", device_id=device, device=device, name="eth0", type="1000base-t")
    ip = there("ipam/ip-addresses", "address", address=address, assigned_object_type="dcim.interface", assigned_object_id=port)
    ask("PATCH", f"dcim/devices/{device}/", {"primary_ip4": ip}, token)
    print("registered", name, address)
```

Run it with names and addresses, each address with the length of its network:

```sh
export NETBOX_PASSWORD=$(kubectl -n infrastructure-monitoring get secret netbox-admin -o jsonpath='{.data.password}' | base64 -d)
python register.py node-1 172.18.0.5/16
```

By hand on NetBox's page, it is the same: **Devices > Add**, then an interface on the device, then an address on the interface, with **Make this the
primary IP for the device/VM** chosen.

1. Wait for five minutes at most, or have Zabbix look now:

   ```sh
   kubectl -n infrastructure-monitoring create job --from=cronjob/zabbix-netbox-import look-now
   kubectl -n infrastructure-monitoring logs -f job/look-now
   ```

   It says `hosts: 1 made`. Delete the Job after: `kubectl -n infrastructure-monitoring delete job look-now`.

2. In **Zabbix**, open **Monitoring > Hosts**. The host is there, with its site and role as tags, and its first ping comes within a minute or two.
3. In **Grafana**, open **Dashboards > Infrastructure**. The host is **up**, with its response time. The link in the column **Registered in** leads to
   the device in NetBox, the one in **Watched in** to its newest data in Zabbix.
4. Register one that does not answer, such as `python register.py nowhere 192.0.2.1/24`. After a few minutes it is
   **no answer** on the dashboard, with the open problem **Unavailable by ICMP ping**.
5. In NetBox, edit the device `nowhere`, and set its **Status** to **Offline**. After the next look its host in Zabbix is disabled, and its problem is gone from
   the dashboard. Set it to **Active** again, and it is watched again.

## Watch more than the ping

How a device is watched is written in NetBox too, as a **config context**, under **Provisioning > Config Contexts**. Give it to a role, a
platform, a site or a tag, and every device there is watched that way. For the switches of one maker:

```json
{"zabbix": {"templates": ["Cisco IOS by SNMP"], "interface": "snmp"}}
```

For Linux servers with Zabbix's agent on them, which the server asks at port 10050:

```json
{"zabbix": {"templates": ["Linux by Zabbix agent"], "interface": "agent"}}
```

- The names of the templates are those of Zabbix, under **Data collection > Templates**.
- The templates named there take the place of `ICMP Ping`, which a device has without a config context, and the device's pings so far are deleted with it. Most
  templates ping by themselves. If one does not, name `ICMP Ping` in the list as well. **Two templates with the same measurement do not go together**:
  Zabbix refuses them, and the import's log says so.
- For SNMP, set the community in Zabbix, under **Administration > Macros**, as `{$SNMP_COMMUNITY}`. It is `public` at first. For SNMP 3, change the
  interface of the host in Zabbix: it stays as you set it.
- On a server, `Server=` in `zabbix_agent2.conf` names who may ask: the addresses of the cluster's nodes, by which pods reach your network.

What the import does, and what it leaves alone:

| In NetBox | In Zabbix |
|---|---|
| Active, with a name and a primary IP address | A host in the group **NetBox**, with the tags `netbox`, `netbox-status`, `site`, `role` and `platform` |
| The name, the site, the role or the platform changes | The same on the host |
| Another status, no address, or deleted | The host is disabled, and keeps its history. **It never deletes a host**: do that in Zabbix |
| A config context names another template | The template is added, in the place of `ICMP Ping`. One that it no longer names stays, with what it measured: unlink it in Zabbix |
| The address changes | It changes on all of the host's interfaces that had the old one |

Hosts that you make in Zabbix by hand are not touched, and neither are your own tags and templates on the others. A host that you
disable stays disabled. What it could not do is in its log:

```sh
kubectl -n infrastructure-monitoring logs -l app.kubernetes.io/component=netbox-import --tail=20
```

### Agents that report by themselves

An agent can also send to Zabbix, which helps where the cluster cannot reach a server but the server reaches the cluster. That is port 10051, no
web page, and so not on the gateway. With `agentService` set to `LoadBalancer`, the Service `zabbix` gets an address of its own:

```sh
kubectl -n infrastructure-monitoring get service zabbix
```

Put it into `ServerActive=` on the servers, with a `Hostname=` that is the host's name in Zabbix, and use a template whose name ends in **active**. **Zabbix takes what
comes there without a password**: give each host a key (PSK) under **Encryption** first. If the cluster has no load balancers, the task `monitor` never
gets Healthy: set the parameter back.

## Be told of problems

Zabbix sends mail and messages: set your mail server under **Alerts > Media types**, your address under your user's **Media**, and turn on an action under
**Alerts > Actions > Trigger actions**. We did not try it with a mail server.

## From programs

`register.py` above is an example for NetBox's API: `https://<hostname>/netbox/api/docs/` lists all it can do. For a program that runs for good, make a token
of its own in NetBox, under **Admin > API Tokens**. Zabbix's API is at `https://<hostname>/api_jsonrpc.php`.

## A cluster without the Internet

The stack works, as it downloads nothing but its images. Zabbix's templates are in its image. In Zabbix, your browser asks OpenStreetMap for the map on
the first dashboard, and zabbix.com for a banner: without the Internet the map is empty, and the rest works.

## When you delete the stack

The databases, the files, the dashboards and the passwords stay in the project. Installing the stack again picks them up. The two databases run
on until you delete them, see [The database of a stack](postgresql.md#after-you-delete-the-stack).

To delete the data for good, delete the two databases, and then the PVCs and Secrets in the project `infrastructure-monitoring`.

The stack makes no backups. A backup is the two databases, the volume `netbox-files`, and the Secrets: the Secret `netbox` has the key by which NetBox
checks the tokens of its API.

## Limits

- **Three servers protect the databases alone.** Zabbix, NetBox and Grafana have one replica each. When the node of one is lost, it is away until
  the pod runs elsewhere, and nothing is measured while Zabbix is away.
- **Accounts are not shared** between the three.
- **Whoever signs in to Grafana can read all that is measured**, of all hosts, whatever their rights in Zabbix. Grafana's user of the database sees no
  accounts, sessions, keys or passwords of Zabbix, and no measurements that are text.
- **The register does not fill itself.** NetBox knows what people and programs tell it. Zabbix's network discovery makes hosts in Zabbix, not in NetBox.
- **How long numbers are kept** is in Zabbix's templates: 31 days in full by default, and a year as one value an hour. The dashboard shows the latter for
  periods over a week.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not under **Stacks** | The app `cloudnative-pg` is not there, or was installed less than 10 minutes ago | Install it, and wait |
| A device is not in Zabbix | It has no primary IP address, no name, or is not active | Look at the device in NetBox. The import's log says how many it left out |
| `already exists` in the import's log | A host of that name is in Zabbix, made by hand | Rename one of them, or delete the host in Zabbix |
| `Cannot inherit item` in the import's log | Two templates of the device have the same measurement, such as the ping | Name one of them only, or unlink the other in Zabbix |
| `Zabbix has no template` in the import's log | The config context names a template that Zabbix does not have | Correct the name |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
