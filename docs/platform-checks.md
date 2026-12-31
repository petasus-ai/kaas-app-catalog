# Checks and Support Bundles

The console checks the platform and the model service by itself, says what is wrong and what to do, and makes a file for technical support.

## Where they are

| Page | What it has |
|---|---|
| **System Components** > **Checks** | 31 checks of the platform, on every cluster |
| **Model Services** > **Status** > **Checks** | 28 checks of the model service |
| **System Components** > **Support Bundles** | The files for technical support |

Who may see the components of a cluster sees the checks of the platform. To run them or to change their settings one has to be an administrator
of the cluster. The checks of the model service are for the platform's administrator.

## How the checks run

They run every day at 06:00 in the time zone of the cluster, and when you click **Run Checks**. **Automatic Checks** > **Edit** changes this to every six
hours, every week or never, and says which results raise an alert (**Failed** at first) and how long the history is kept (90 days at first, at most 366).

- **They only read.** They make no volume, send no test alert and call no model: a call would cost money at a provider outside. They go to
  no address outside the cluster. **External Access** tells how the last access of the platform went.
- One check has 20 seconds. One that takes longer is **Not checked**, and the others go on.
- Two runs at a time are not possible. A time that was missed, as when the controller was away, is made up for once.
- A check without anything to look at is **Not applicable**, and says why: no GPU, no monitoring, no model service.

The results are in the object `HealthCheck` (`kubectl get healthchecks`), `platform` and `model-service`. With monitoring on, the rule group
`health-checks` raises the alerts `HealthCheckWarning` and `HealthCheckFailed`.

**The limits are fixed.** To be told at another value, make an alert rule of your own under **Monitoring & Alerting**.

## The checks of the platform

### Components

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Replicas | Ready replicas of the platform's components | Some replicas are not ready | None is ready |
| Restarts | Containers that exited with an error in the last 24 hours | A container exited with an error, or for lack of memory | It starts again and again |
| Version Compatibility | Releases of the components, and use of APIs that Kubernetes removes | Different releases, or an API in use that a later Kubernetes no longer has | - |
| Image Downloads | Pods that wait for an image they cannot get | - | An image cannot be pulled |

### Control Plane

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| API Server Response | Readiness, and 99th percentile response time against 1 s | From 1 s | Not ready, or from 5 s |
| etcd Latency | 99th percentile write time to disk against 50 ms, or request time against 250 ms | Writes from 50 ms; where only requests are measured, from 250 ms | Writes from 500 ms, requests from 1 s |
| etcd Size | Database size against 75% of its quota | From 75% of the quota | From 90% |
| Pending Pods | Pods without a node for more than 10 minutes | A project's pod waits for more than 10 minutes | A pod of the platform does |

### Nodes and Devices

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Node Status | Readiness, pressure and scheduling of each node | Cordoned, or short of memory, disk or process IDs | Not ready |
| GPU Status | Health of each GPU as its driver reports it | - | A GPU is unhealthy, or a GPU node shows no GPU |
| Version Match | kubelet versions against the control plane's | Older than the control plane by up to three minor versions, or another patch | Newer than the control plane, or older by more than three |
| Clock Synchronization | Clock offset of each node against 50 ms | Off by 50 ms, or not synchronized | Off by 500 ms |
| Free Disk Space | Fullest file system of the nodes against 80% | From 80% | From 90% |

### Network

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| DNS Lookup | Lookup of a Service's name in the cluster against 0.5 s | From 0.5 s | Not found, or from 5 s |
| Network Between Nodes | Connection from the control plane to each node, and the network agents | - | A node is not reached, or its network agent is not ready |
| External Access | Last known state of the app repositories and object storage in use | The last access of the platform failed | - |
| Load Balancers | Services and gateways without an external address | No address | - |

### Storage

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Volume Mounts | Volumes that could not be attached or mounted | - | A volume could not be attached or mounted |
| CSI Drivers | Nodes on which each storage driver is registered | Not on all nodes | On no node |
| Persistent Volume Claims | Claims that wait for a volume or have lost it | Waits for a volume for more than 10 minutes | Has lost its volume |
| Free Space | Fullest volume in use | From 85% | From 95% |

### Certificates and Permissions

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Certificate Expiration | Certificates in use that expire within 30 days, or 7 days if they renew automatically | Ends within 30 days, or within 7 if cert-manager renews it | Has ended |
| Control Plane Certificates | Certificate of each API server against 30 days | Ends within 30 days | Has ended |
| Permission Settings | Who has all permissions in the cluster | A service account outside the platform has all permissions | Everybody has them |

### Monitoring and Logs

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Metric Collection | Targets that Prometheus reaches | Some targets are not reached | Half of them or more are not |
| Log Collection Delay | Time from the node to the log store against 60 s, and lost records | From 60 s, or records were lost | From 600 s, or nothing arrives |
| Alert Delivery | Notification receivers, and alerts not delivered in the last 24 hours | No receiver, or an alert was not delivered | - |
| Storage Space | Volumes of the metrics and the logs | From 80% | From 90% |

### Backup

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Latest Backup | Whether the last backup of each policy was made in time | The last backup failed or is not complete | None for more than a day after it was due, or the policy cannot work |
| Backup Location | Last known connection to the backup location | - | The last access failed |
| Restore Test | A successful restore within the last 90 days | No restore yet, or none for 90 days | The last restore failed |

## The checks of the model service

### Model Gateway

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Response | Ready replicas, and an answer to the list of models | Some replicas are not ready | None is ready, or it refuses its own key |
| Version | Installed stack version against the newest available one | A newer version is available | - |
| Routing Rules | Models in the gateway against the models that run | The gateway still has a model that is gone | It does not have a model that runs, or a route is refused |
| Added Latency | 95th percentile time that the gateway adds to a call against 30 ms | From 30 ms | From 300 ms |
| Error Rate | Failed calls against 1% | From 1% | From 5% |
| Autoscaling | State of the gateway's autoscaler and its replica limit | At the most replicas it may have | It cannot scale |

### Inference Engine

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Readiness | Models that are ready of those that should run | A model takes long to start | A model failed or does not answer |
| Engine Version | Whether the version of each model's app is still offered | The version is no longer offered | - |
| Memory Settings | GPU memory in use against 98% | From 98% | - |
| Abnormal Exits | Model containers that exited with an error in the last 24 hours | A container exited with an error, or for lack of memory | It starts again and again |
| KV Cache | Cache in use against 95%, and calls stopped for lack of it | From 95% over an hour, or ten calls stopped in an hour | - |

### Model Files and Connections

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Model Files | Whether the code that models bring is approved | - | A model runs code that nobody approved |
| Model Storage | Volumes with model files, and their use against 90% | From 90% | From 97%, or a volume is missing |
| External Providers | Failures of real calls to providers outside | Some calls fail | All of them fail |
| Direct Calls | Models that can be called from outside without the gateway | A model has an address outside the cluster | - |

### Records and Keys Database

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Replication Status | Ready servers of the database | Some servers are not ready | None is ready |
| Replication Lag | How far the standby is behind against 10 s | From 10 s | From 60 s |
| Connections | Connections in use against 80% of the limit | From 80% | From 95% |
| Free Space | Fullest volume of the database against 80% | From 80% | From 90% |
| Slow Queries | Longest transaction against 30 s | From 30 s | From 600 s |

### Limit Counting

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Response Time | Time of a command of Valkey against 3 ms | From 3 ms | From 50 ms |
| Replication Status | Ready servers of Valkey, and whether they copy | Some servers are not ready, or one does not copy | None is ready |
| Counting Differences | Whether all replicas of the gateway count limits together | A replica counted on its own in the last 24 hours | A replica counts on its own now |
| Memory | Memory of Valkey in use against 80% of its limit | From 80% | From 95% |

### AI Storage

| Check | What it looks at | Warning | Failed |
|---|---|---|---|
| Volume Connection | Ready replicas of the cache storage | Some replicas are not ready | None is ready |
| Read Speed | Speed of reads from the cache storage | - | - |
| Response Time | Response time of the cache storage | - | - |
| Free Space | Fullest volume of the cache storage against 85% | From 85% | From 95% |

**Error Rate** needs at least 20 calls in the hour to say anything. The checks of **AI Storage** are for a cache of the engines in a storage of their own. No app of the
catalog makes one yet, so they are **Not applicable**.

## Support bundles

**System Components** > **Support Bundles** > **Create** asks for the scope (the whole cluster, or up to 20 projects, components or nodes), the period
(up to seven days) and the contents. The file is made in the background, and is deleted after seven days, or after what you choose, up to
30. It is a ZIP file of at most 50 MB in the object storage of the App Store: a cluster without the App Store cannot make one. **Nothing is
sent anywhere**: you download the file, look at it, and pass it on.

Only an administrator of the cluster may make, download or delete one. The object `SupportBundle` keeps who asked for it, and the last 20
downloads with user and time. It goes when the bundle is deleted. With auditing on, the audit log has each of these requests, and keeps them.

| In the file | What it is |
|---|---|
| `contents.json` | Each file with its size and SHA-256, and what was left out and why |
| `versions.json` | The versions of the platform and Kubernetes, and the images in use |
| `checks/` | The last results of the checks, and their history |
| `objects/` | The state of workloads, nodes, volumes, networks, and the objects of the platform |
| `events.json` | The events of Kubernetes in the period |
| `logs/` | The logs of the platform's own components in the period |

**What is never in it:** Secrets, ConfigMaps, the values of charts and environment variables, annotations, questions to models and their answers, files on
volumes, and the logs of what users run in their projects.

- Of an object the file has chosen fields only. A field that nobody chose is not in it, also when a later version adds one.
- The logs go through a second filter. It looks for the values of the Secrets of the cluster, and for what looks like a key, a token, a
  certificate's key or a password in a URL, and writes `[masked]` in its place.
- Users, e-mail addresses, IP addresses and domains get names such as `user-1` and `ip-2`, the same in the whole file.

The filter is made with care, but it cannot know every form of a secret. **Look at the logs before you give the file to somebody outside.**
