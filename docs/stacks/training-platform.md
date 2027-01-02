# Training Platform

The stack template `training-platform` runs model training jobs on the cluster's GPUs, in turn, and
keeps what comes out of them:

- **Kueue** is the queue. A job starts when its GPUs, CPU and memory fit in the quota; until then it
  waits.
- **Kubeflow Trainer** runs a job (a `TrainJob`) on one node or several, and connects its processes.
- **MLflow** keeps the metrics, models and files of each run, on a route of the cluster's shared
  gateway, behind a sign-in.
- **PostgreSQL** and **SeaweedFS**, an S3 object store, hold MLflow's data. The S3 storage also has
  a bucket for the jobs' own files, such as checkpoints.

A cluster takes one, in the project `training-platform`. Kueue has a project of its own,
`kueue-system`, because it does not queue jobs in the project it runs in.

This page is for the user who installs the stack and for those who train models with it.

## What the cluster needs

| What | How much |
|---|---|
| GPU | NVIDIA GPUs with driver 580 or later for the default image, which is built with CUDA 13.4. |
| CPU and memory | 0.6 CPUs and 2.2 GiB requested for the platform itself; its memory limits add up to 7.5 GiB. The jobs come on top. |
| Storage | 74 GiB by default, from the default storage class: 50 for the S3 storage and 8 for each of the three database servers. |
| Disk of the GPU nodes | The default PyTorch image is 3.3 GB compressed, and more once unpacked. It is for amd64 nodes. |
| Kueue and Kubeflow Trainer | A cluster takes one of each. If Kueue is there already, from the App Store or elsewhere, the task `kueue` fails. A Kubeflow Trainer that is there already, such as that of the platform's GPU validation, is used as it is. |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `training-platform`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Training Platform**.
2. Click **Install Stack**, and enter a name and a workspace. If the projects `training-platform` and
   `kueue-system` do not exist, the stack creates them in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `training-platform.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `gpuQuota` | GPU quota | `1` by default. Set it to the number of GPUs that training may use. |
   | `cpuQuota` | CPU quota | `16` cores by default. |
   | `memoryQuota` | Memory quota | `64Gi` by default. |
   | `artifactStorage` | Artifact volume capacity | `50Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

   You can change the quotas later. They are what the queue lets run at once, not a reservation: other
   applications may take the same GPUs.

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its seven tasks are **Healthy**: `kueue`, `trainer`, `db` and `storage` start
together, then come `mlflow`, `training` and `route`.

## Sign in to MLflow

Open the output `url`, and sign in as the administrator:

```sh
kubectl get secret mlflow-admin -n training-platform -o jsonpath='{.data.username}' | base64 -d; echo
kubectl get secret mlflow-admin -n training-platform -o jsonpath='{.data.password}' | base64 -d; echo
```

Give each person an account of their own there. The Secret `mlflow-client` has the account the training jobs use.

## Run a first job

This job trains a very small model on two nodes, with one GPU each, and writes its loss to MLflow.
With a GPU quota of `1`, set `numNodes` to `1`. To try it without a GPU, delete `nvidia.com/gpu: 1`.
Save it as `line-fit.yaml`:

```yaml
apiVersion: trainer.kubeflow.org/v1alpha1
kind: TrainJob
metadata:
  name: line-fit
  namespace: training-platform
spec:
  runtimeRef: {kind: TrainingRuntime, name: pytorch-mlflow}
  trainer:
    numNodes: 2
    resourcesPerNode:
      limits: {cpu: "1", memory: 2Gi, nvidia.com/gpu: 1}
    command:
    - bash
    - -c
    - |
      cat > /tmp/train.py <<'PY'
      import base64, json, os, time, urllib.request
      import torch, torch.distributed as dist

      def mlflow(path, **body):
          user = os.environ["MLFLOW_TRACKING_USERNAME"] + ":" + os.environ["MLFLOW_TRACKING_PASSWORD"]
          headers = {"Content-Type": "application/json",
                     "Authorization": "Basic " + base64.b64encode(user.encode()).decode()}
          url = os.environ["MLFLOW_TRACKING_URI"] + "/api/2.0/mlflow/" + path
          return json.load(urllib.request.urlopen(urllib.request.Request(url, json.dumps(body).encode(), headers)))

      gpu = torch.cuda.is_available()
      dist.init_process_group("nccl" if gpu else "gloo")
      device = torch.device("cuda", int(os.environ["LOCAL_RANK"])) if gpu else torch.device("cpu")
      if dist.get_rank() == 0:
          found = mlflow("experiments/search", filter="name = 'line-fit'", max_results=1).get("experiments")
          experiment = found[0]["experiment_id"] if found else mlflow("experiments/create", name="line-fit")["experiment_id"]
          run = mlflow("runs/create", experiment_id=experiment, run_name=f"{dist.get_world_size()} processes",
                       start_time=int(time.time() * 1000))["run"]["info"]["run_id"]

      # Each process learns y = 3x from points of its own, and they share what they learn.
      model = torch.nn.parallel.DistributedDataParallel(torch.nn.Linear(1, 1).to(device))
      optimizer = torch.optim.SGD(model.parameters(), lr=0.1)
      for step in range(100):
          x = torch.rand(64, 1, device=device)
          loss = ((model(x) - 3 * x) ** 2).mean()
          optimizer.zero_grad(); loss.backward(); optimizer.step()
          if dist.get_rank() == 0 and step % 10 == 0:
              mlflow("runs/log-metric", run_id=run, key="loss", value=loss.item(), step=step,
                     timestamp=int(time.time() * 1000))
      print("rank", dist.get_rank(), "of", dist.get_world_size(), "on", device, "loss", loss.item())
      if dist.get_rank() == 0:
          mlflow("runs/update", run_id=run, status="FINISHED", end_time=int(time.time() * 1000))
      dist.destroy_process_group()
      PY
      torchrun /tmp/train.py
```

```sh
kubectl apply -f line-fit.yaml
kubectl get trainjobs,workloads -n training-platform
kubectl logs -n training-platform -l jobset.sigs.k8s.io/jobset-name=line-fit -f
```

- **Kueue takes the job into the queue.** The workload shows `ADMITTED` when it may run. The job named no
  queue: the project's queue is called `default`, and takes every job that names none.
- **Trainer starts the pods**, and `torchrun` in them finds the others by itself.
- **MLflow shows the run.** Open the experiment **line-fit** and look at the chart of `loss`.

To see the queue at work, run several jobs under other names that do not fit in the quota together.
The ones that do not fit wait, and start when the others end:

```sh
kubectl get clusterqueue training-platform
kubectl describe workload -n training-platform    # why a job waits
```

## Write your own job

A job names the training runtime `pytorch-mlflow` in `runtimeRef`. It sets the job's image, user and
queue, and these variables:

| Variable | Value |
|---|---|
| `MLFLOW_TRACKING_URI`, `MLFLOW_TRACKING_USERNAME`, `MLFLOW_TRACKING_PASSWORD` | MLflow's address in the cluster and the jobs' account. The `mlflow` package reads them by itself. |
| `AWS_ENDPOINT_URL`, `AWS_DEFAULT_REGION`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | The S3 storage. The AWS SDKs, such as `boto3`, read them by themselves. |
| `S3_BUCKET` | `training`, the bucket for the jobs' own files. |

- **Use an image of your own.** The default image is PyTorch's official one. It has no `mlflow` or
  `boto3` package, which is why the example above calls MLflow's REST API. Build an image with what you
  need, and set it in `spec.trainer.image`:

  ```dockerfile
  FROM quay.io/petasus-ai/catalog/pytorch/pytorch:2.15.0-cuda13.4-cudnn9-runtime
  RUN pip install --no-cache-dir mlflow-skinny boto3
  ```

  Then `mlflow.log_metric(...)` and `mlflow.log_artifact(...)` work without any setting. The files go
  through MLflow to the bucket `mlflow`.
- **The image runs as the user 1000**, not as root. Its home is `/tmp`.
- **Say what the job needs** in `resourcesPerNode.limits`: CPU, memory and `nvidia.com/gpu`. The queue counts it for
  each node. A job that sets nothing counts as 1 CPU and 2 GiB of memory a node, and gets no GPU.
- **Keep checkpoints in S3.** A pod's own disk goes with the pod.
- **Record the files of a model that is to be served.** At the end of the job, before or after the upload, run

  ```sh
  python /opt/petasus/record_model.py <the folder with the safetensors files>
  ```

  It leaves the number, the size and one SHA-256 of all safetensors files in the state of the pod. Whoever asks for an
  approval of the model in the console names the job under **Training Job**, and the platform then tells the administrator
  whether the model has the same files, others, or no record. Details:
  - Ask for the approval while the pods of the job are still there: a deleted TrainJob takes the record with it.
  - The job has to be in the project that asks. An administrator who registers a model through the API may name any job
    as `<project>/<job>`.
  - The folder of the model has to have the same files under the same names as the recorded one. Files other than
    safetensors are not compared.
  - The record tells that nobody changed the files after the job. It does not prove how the model was trained, as
    everybody who can run a pod in the project can write one.
  - A job without this runtime, also a plain Kubernetes Job, records by writing the same line to `/dev/termination-log`:
    the script is in the ConfigMap `record-model`.

## Delete the stack

First delete the TrainJobs that wait or run: the stack's deletion waits for them.

```sh
kubectl delete trainjobs --all -n training-platform
```

These stay in the project `training-platform`, and a new install picks them up: the
[database](postgresql.md#after-you-delete-the-stack), which runs on, the volume of the S3 storage, and the
Secrets with the passwords and keys. Delete the database, the PVCs and the Secrets there to free the space. The CustomResourceDefinitions of Kueue, JobSet and Trainer, and the
cluster's training runtime `torch-distributed`, stay in the cluster.

## Limits

- **The queue is for the project `training-platform`.** Jobs in other projects run without it. The
  runtime `pytorch-mlflow` is for this project too, as the Secrets it names are there.
- **It takes every Job of the project**, also one that has nothing to do with training.
- **It counts CPU, memory and `nvidia.com/gpu`.** A job that asks for anything else, such as an
  InfiniBand device, waits forever. Add the resource to the ClusterQueue in a copy of the template.
- **All jobs share one account of MLflow and one key of the S3 storage**, which opens MLflow's bucket
  too. Whoever may make pods or read Secrets in the project can use them.
- **One replica each**, but for the database. While MLflow or the S3 storage restarts, a job cannot log. Running jobs go
  on while Kueue or Trainer restarts.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| A TrainJob stays **Suspended**, and its workload is not admitted | It waits for quota, or asks for more than the whole quota | `kubectl describe workload -n training-platform` says which. Wait, ask for less, or raise the quota in the stack's parameters. |
| The workload is admitted, but a pod is `Pending` | The quota is larger than what the nodes have free | Lower the quota, or free the GPUs that others use. |
| `requests must not exceed its limits` in the workload | The job sets a request above its limit | Set `limits` alone. |
| `ModuleNotFoundError: No module named 'mlflow'` | The default image has no such package | Use an image of your own, as above. |
| The task `trainer` fails and names CustomResourceDefinitions | A Kubeflow Trainer that was in the cluster left them behind | Run the commands that the message gives, then try again. |
| The task `kueue` fails and names a resource that exists | Kueue is in the cluster already | Delete that Kueue first, or use it: copy the template without the task `kueue` and its name in `dependsOn`. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
