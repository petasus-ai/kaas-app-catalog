# Experiment Tracking

The stack template `experiment-tracking` keeps the experiments of machine learning in one place, so that a team can compare them
and find again how a model was made:

- **ClearML** takes the settings, metrics, console, images, models and datasets of each run from its Python package, two lines in a
  program, and shows them on a web page. It is on a route of the cluster's shared gateway.
- **MongoDB**, on three servers, holds the experiments. ClearML brings the rest itself: **OpenSearch** for the metrics and logs, a
  cache, and a file server.
- **SeaweedFS**, an S3 store, holds large models and datasets, in the bucket `clearml`.

It needs no GPU. Your programs run where they run now, on a laptop, on a server or in the cluster: the stack runs none of
them. A cluster takes one, in the project `experiment-tracking`.

This page is for the user who installs the stack, and for those who write the programs.

Two other templates keep experiments too, in MLflow: [ML Pipelines](ml-pipelines.md) runs the steps as well, and
[ML Workbench](ml-workbench.md) gives people notebooks.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 0.7 CPU and 4 GiB requested; the memory limits add up to 12.5 GiB |
| Storage | 161 GiB by default, from the default storage class: 50 for the S3 store, 50 for the file server, 30 for the metrics, 10 for each of the three servers of the database, and 1 for the cache |
| Disk of a node | 2 GB of images, compressed, and more once unpacked |
| Operator | The app `mongodb-operator`, see below |
| Pod Security | The level `baseline` or `privileged` in the project, if it has one. ClearML's image runs as the root user, here without any of its rights. |
| Internet | For nothing but the images |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `experiment-tracking`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

**First the operator that runs the stack's MongoDB**: install the app `mongodb-operator` from the App Store, once for the whole cluster,
in a project of its own, such as `mongodb-operator`, with its default values. The template appears under **Stacks** within 10
minutes after. Leave the app there while the database is.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Experiment Tracking**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `experiment-tracking` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough for a start:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `experiment-tracking.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `artifactStorage` | S3 volume capacity | `50Gi` by default, for the models and datasets. |
   | `fileStorage` | File volume capacity | `50Gi` by default, for images, plots, and files whose program names no other place. |
   | `metricStorage` | Metrics volume capacity | `30Gi` by default, for the metrics and the console's text. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for a trial. You can change `1` to `3` later, but not back: the task `db` then fails, and the database runs on as it was. |

   The three capacities count at the first install only: a later change does not resize the volumes.

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its four tasks, `db`, `storage`, `clearml` and `route`, are **Healthy**. That takes a few minutes, most of
them for the images.

If your administrator set the Pod Security level `restricted` on projects, ClearML cannot start:

```sh
kubectl label namespace experiment-tracking pod-security.kubernetes.io/enforce=baseline --overwrite
```

The outputs:

| Output | What it is |
|---|---|
| `url` | ClearML's address |
| `adminSecret` | The Secret with the username and password of the administrator |
| `s3URL` | The bucket for models and datasets, for programs everywhere |
| `s3Secret` | The Secret with the bucket's `accessKey` and `secretKey` |
| `apiServer`, `filesServer`, `s3ClusterURL` | The addresses inside the cluster, see [Programs in the cluster](#programs-in-the-cluster) |

## Sign in

Open `url`, and sign in as `admin` with the password in the Secret of `adminSecret`:

```sh
kubectl -n experiment-tracking get secret clearml-admin -o jsonpath='{.data.password}' | base64 -d
```

More people get usernames of their own in a copy of the template: the value `users` of the app `clearml`, such as
`users: [{username: jane, name: Jane}]`. Their passwords are in the Secret `clearml-users`.

## A first experiment

1. On ClearML's page, open **Settings**, then **Workspace**, and make new credentials. Keep the page open: it shows the secret
   once.
2. Get the keys of the bucket:

   ```sh
   kubectl -n experiment-tracking get secret seaweedfs -o go-template='{{.data.accessKey | base64decode}} {{.data.secretKey | base64decode}}{{"\n"}}'
   ```

3. Where your programs run, write the file `~/clearml.conf`, with your address and the four keys. It is for you alone:
   `chmod 600 ~/clearml.conf`.

   ```
   api {
     web_server: "https://experiment-tracking.c1.example.org"
     api_server: "https://experiment-tracking.c1.example.org/api"
     files_server: "https://experiment-tracking.c1.example.org/files"
     credentials { "access_key": "...", "secret_key": "..." }
   }
   sdk {
     # Models, datasets and other files go to the S3 bucket. The number is the port, and has to be there.
     development.default_output_uri: "s3://experiment-tracking.c1.example.org:443/clearml"
     aws.s3.credentials: [
       { host: "experiment-tracking.c1.example.org:443", key: "...", secret: "...", secure: true, multipart: true }
     ]
   }
   ```

   With `http`, the port is `80` and `secure` is `false`.

4. Run `pip install clearml scikit-learn`, and this program:

   ```python
   import joblib
   from clearml import Task
   from sklearn.datasets import load_digits
   from sklearn.linear_model import SGDClassifier
   from sklearn.model_selection import train_test_split

   task = Task.init(project_name="digits", task_name="first try")
   settings = task.connect({"alpha": 0.001, "epochs": 20})   # shown on the page, under Configuration

   X, y = load_digits(return_X_y=True)
   X_train, X_test, y_train, y_test = train_test_split(X / 16, y, random_state=0)
   model = SGDClassifier(alpha=settings["alpha"], random_state=0)
   for epoch in range(settings["epochs"]):
       model.partial_fit(X_train, y_train, classes=range(10))
       task.get_logger().report_scalar("accuracy", "test", model.score(X_test, y_test), epoch)

   joblib.dump(model, "digits.joblib")                       # ClearML sees it, and uploads the file
   print("accuracy", model.score(X_test, y_test))
   ```

It prints the address of its page. There, under **Scalars**, the accuracy grows with each epoch; under **Configuration** are the
settings, and under **Artifacts** the model. Change `alpha`, run it again, select both in the list, and click **Compare**.

**To download the model** on the page, click the arrow beside its name under **Artifacts**. The first time, the page asks for the
bucket's keys: enter `accessKey` and `secretKey`, and leave the rest as it is.

ClearML finds the metrics and models of the usual packages, such as PyTorch, TensorFlow, XGBoost and scikit-learn with
joblib, by itself. `Task.init` is all that such a program needs.

## Datasets

A dataset has versions, and each program gets the one it asks for:

```python
from pathlib import Path
from clearml import Dataset

Path("orders").mkdir(exist_ok=True)
Path("orders/monday.csv").write_text("item,count\napples,3\n")
data = Dataset.create(dataset_project="shop", dataset_name="orders")
data.add_files("orders")
data.upload()
data.finalize()

print(Dataset.get(dataset_project="shop", dataset_name="orders").get_local_copy())
```

The files are in the bucket, and the page **Datasets** shows which versions there are.

## Programs in the cluster

The same file works in a pod. Make a Secret of it in the pod's project, and tell the program where it is:

```sh
kubectl -n my-project create secret generic clearml-conf --from-file=clearml.conf=$HOME/clearml.conf
```

```yaml
    env:
    - {name: CLEARML_CONFIG_FILE, value: /etc/clearml/clearml.conf}
    volumeMounts:
    - {name: clearml-conf, mountPath: /etc/clearml, readOnly: true}
  volumes:
  - name: clearml-conf
    secret: {secretName: clearml-conf}
```

Pods that cannot reach the gateway, or do not trust its certificate, take the addresses inside the cluster instead: `apiServer`
and `filesServer` for `api_server` and `files_server`, and `s3ClusterURL` for `default_output_uri`, with
`seaweedfs.experiment-tracking.svc:8333` as the `host` and `secure: false`.

**Prefer one address of the bucket for all.** ClearML keeps the address with each file. A file written to
`s3ClusterURL` can be read in the cluster alone, and the page cannot download it.

## Deleting experiments

Archive an experiment, then delete it from the archive, with **Remove all related artifacts and debug samples** chosen. Its files go
from the file server and from the bucket within a minute. For files written to `s3URL`, ClearML has to reach the
gateway from inside the cluster, and to trust its certificate. If it does not, they stay in the bucket.

## A cluster without the Internet

It works, as nothing is downloaded but images. Your programs need the Python package from a mirror of yours. The page asks
GitHub and ClearML's site for a few things from the browser, such as the number of stars, and works without an answer.

## When you delete the stack

The experiments, the files, the volumes and the passwords stay in the project. Installing the stack again picks them up, and the
keys in people's `clearml.conf` go on working. Unlike the PostgreSQL of other stacks, the database stops.

To delete the data for good, delete the PVCs and Secrets in the project `experiment-tracking`. The Secret
`clearml-db-mongodb-encryption-key` belongs to the database's volumes: without it nobody can read them.

**A backup** needs all of it from the same time: MongoDB, the metrics, the files and the bucket. The stack makes none.

## Limits

- **Three servers protect the database alone.** ClearML, its search, its file server and the S3 store have one replica each. When the
  node of one is lost, the page is away until the pod runs elsewhere, and the data is lost if the volume was on that node.
- **One pair of keys for the bucket**, which may read, write and delete everything in it. Give it to those whom you trust with that.
- **Everybody who signs in sees all projects.** Roles, single sign-on and rights by project are in ClearML's paid editions.
- **It runs no experiments.** The page **Workers & Queues** is there, and needs a `clearml-agent`, which the stack does not bring.
- **OpenSearch in place of Elasticsearch**, which ClearML names. ClearML does not test with it; we did, with ClearML's own tests.
- **Licenses.** ClearML's server and MongoDB are under the SSPL. Using them within your organization asks nothing of you. If you offer
  ClearML itself to others as a service, section 13 asks you to publish the source of that service: read it first, or ask
  ClearML for another license.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not under **Stacks** | The app `mongodb-operator` is not there, or was installed less than 10 minutes ago | Install it, and wait |
| The task `clearml` waits, and its Deployment `clearml` has no pod | The project's Pod Security level is `restricted` | Set `baseline`, see [Install](#install) |
| The task `db` fails with `cannot go back to fewer` | `dbReplicas` went from `3` to `1`, or the project has the volumes of an earlier stack with `3` | Set it to `3` |
| A program stops with `It seems ClearML is not configured on this machine` | It does not find `clearml.conf` | Put it into the home directory, or name it in `CLEARML_CONFIG_FILE` |
| A download from the page opens a tab that never loads, at `seaweedfs.experiment-tracking.svc` | The program wrote the file to `s3ClusterURL`, which the browser cannot reach | Read it from a program in the cluster, and use `s3URL` from now on |
| Files stay in the bucket after their experiment is deleted | ClearML does not reach the gateway, or does not trust its certificate | See the log: `kubectl -n experiment-tracking logs deploy/clearml -c delete` |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
