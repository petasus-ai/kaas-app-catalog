# Vision Training

The stack template `vision-training` takes a team from a pile of images to a trained model, with each step on record:

- **Label Studio** shows the images to people, who say what is in them, on a web page.
- **ClearML** keeps the datasets made of the labels, each with its versions, and the settings, metrics and models of each
  training run, on a web page of its own.
- **SeaweedFS**, an S3 store, holds the images and their labels in the bucket `images`, and the datasets and models in the
  bucket `clearml`.
- **PostgreSQL** holds Label Studio's projects, and **MongoDB** ClearML's experiments, each on three servers. ClearML brings the
  rest itself: **OpenSearch** for the metrics and logs, a cache, and a file server.

Your programs run where they run now, on a laptop, on a server or in the cluster: the stack runs none of them, and needs no
GPU. A cluster takes one, in the project `vision-training`.

This page is for the user who installs the stack, for those who label, and for those who write the programs. If you have no images
to label, take [Experiment Tracking](experiment-tracking.md): it is the same without Label Studio.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 1.1 CPU and 5.5 GiB requested; the memory limits add up to 18 GiB |
| Storage | 215 GiB by default, from the default storage class: 100 for the S3 store, 30 for the metrics, 20 for ClearML's file server, 10 for Label Studio's own files, 10 for each of MongoDB's three servers, 8 for each of PostgreSQL's three, and 1 for the cache |
| Operators | The apps `cloudnative-pg` and `mongodb-operator`, see below |
| Pod Security | The level `baseline` or `privileged` in the project, if it has one. ClearML's image runs as the root user, here without any of its rights. |
| Internet | For nothing but the images of the containers |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `vision-training`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

**First the operators that run the stack's databases**, each once for the whole cluster, from the App Store, with its default values:

- `cloudnative-pg`, as [The database of a stack](postgresql.md#before-the-first-of-these-stacks) says;
- `mongodb-operator`, in a project of its own, such as `mongodb-operator`.

The template appears under **Stacks** within 10 minutes after. Leave both apps there while the databases are.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Vision Training**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `vision-training` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough for a start:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `vision-training.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `adminEmail` | Administrator email | `admin@example.com` by default. The first administrator of Label Studio signs in with it, and it cannot be changed later. No mail is sent to it. |
   | `artifactStorage` | S3 volume capacity | `100Gi` by default, for the images, the datasets and the models. A dataset holds copies of its images. |
   | `fileStorage` | File volume capacity | `20Gi` by default, for the plots and sample images that programs report to ClearML. |
   | `metricStorage` | Metrics volume capacity | `30Gi` by default, for the metrics and the console's text. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for a trial. You can change `1` to `3` later, but not back: the task `experimentdb` then fails, and MongoDB runs on as it was. |

   The three capacities and the email count at the first install only: a later change does not resize the volumes.

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks, `labeldb`, `experimentdb`, `storage`, `labelstudio`, `clearml` and `route`, are **Healthy**.
That takes a few minutes, most of them for the images.

If your administrator set the Pod Security level `restricted` on projects, ClearML cannot start:

```sh
kubectl label namespace vision-training pod-security.kubernetes.io/enforce=baseline --overwrite
```

The outputs:

| Output | What it is |
|---|---|
| `url` | ClearML's address |
| `labelStudioURL` | Label Studio's address, the same hostname with `/label-studio/` |
| `adminSecret` | The Secret with the username and password of ClearML's administrator |
| `labelStudioAdminSecret` | The Secret with the email and password of Label Studio's administrator |
| `s3URL` | The S3 store, for programs everywhere. Its buckets are `images` and `clearml` |
| `s3Secret` | The Secret with the store's `accessKey` and `secretKey` |
| `apiServer`, `filesServer`, `s3ClusterURL` | The addresses inside the cluster, see [Programs in the cluster](#programs-in-the-cluster) |

## Sign in

**ClearML**: open `url`, and sign in as `admin` with this password:

```sh
kubectl -n vision-training get secret clearml-admin -o jsonpath='{.data.password}' | base64 -d
```

**Label Studio**: open `labelStudioURL`, and sign in with the email you gave as `adminEmail`, and this password:

```sh
kubectl -n vision-training get secret label-studio-admin -o jsonpath='{.data.password}' | base64 -d
```

More people come in by a link: under **Organization**, click **Add Members**, copy the link, and send it to them. Each makes an
account with it.

ClearML's people get usernames of their own in a copy of the template: the value `users` of the app `clearml`, such as
`users: [{username: jane, name: Jane}]`. Their passwords are in the Secret `clearml-users`.

## From images to a model

One round through the stack, with 40 small images of handwritten digits, which you label yourself. It takes a quarter of an hour.

### 1. Set up your programs

Do this where your programs run. It is once for each person.

1. On ClearML's page, open **Settings**, then **Workspace**, and make new credentials. Keep the page open: it shows the secret
   once.
2. Get the keys of the S3 store:

   ```sh
   kubectl -n vision-training get secret seaweedfs -o go-template='{{.data.accessKey | base64decode}} {{.data.secretKey | base64decode}}{{"\n"}}'
   ```

3. Write the file `~/clearml.conf`, with your address and the four keys. It is for you alone: `chmod 600 ~/clearml.conf`.

   ```
   api {
     web_server: "https://vision-training.c1.example.org"
     api_server: "https://vision-training.c1.example.org/api"
     files_server: "https://vision-training.c1.example.org/files"
     credentials { "access_key": "...", "secret_key": "..." }
   }
   sdk {
     # Models, datasets and other files go to the S3 store. The number is the port, and has to be there.
     development.default_output_uri: "s3://vision-training.c1.example.org:443/clearml"
     aws.s3.credentials: [
       { host: "vision-training.c1.example.org:443", key: "...", secret: "...", secure: true, multipart: true }
     ]
   }
   ```

   With `http`, the port is `80` and `secure` is `false`.

4. Run `pip install clearml boto3 scikit-learn pillow`.

### 2. Put images into the store

The programs here have the store's address in their first lines: write yours. This one, `upload.py`, takes 40 images of a 0, 1 or 2
from scikit-learn, which has them in its package, and puts them into the folder `digits` of the bucket `images`:

```python
from pathlib import Path
from clearml import StorageManager
from PIL import Image
from sklearn.datasets import load_digits

STORE = "s3://vision-training.c1.example.org:443"

Path("digits").mkdir(exist_ok=True)
digits = load_digits()
for i in [i for i, n in enumerate(digits.target) if n < 3][:40]:
    pixels = Image.fromarray((digits.images[i] * 15.9).astype("uint8"))
    pixels.resize((256, 256)).save(f"digits/{i:03}.png")
StorageManager.upload_folder("digits", f"{STORE}/images/digits")
```

For images of your own, `upload_folder` is all it takes.

### 3. Label them

1. In Label Studio, click **Create Project**, and name it `digits`.
2. Under **Labeling Setup**, click **Custom template**, and paste this in place of what is there under **Code**:

   ```xml
   <View>
     <Image name="image" value="$image"/>
     <Choices name="digit" toName="image" showInLine="true">
       <Choice value="0" hotkey="0"/>
       <Choice value="1" hotkey="1"/>
       <Choice value="2" hotkey="2"/>
     </Choices>
   </View>
   ```

3. Click **Save**, then **Connect Cloud Storage**. Choose **Amazon S3**, click **Next**, and enter:

   | Field | Value |
   |---|---|
   | Storage Title | `digits` |
   | Bucket Name | `images` |
   | Access Key ID, Secret Access Key | `accessKey` and `secretKey` of the store |

   Leave the rest as it is, the endpoint empty too: the stack has set it. Click **Test Connection**, then **Next**.
4. Enter the **Bucket Prefix** `digits`, choose the **Import Method** **Files**, and click **Load Preview**: it lists the 40 images. Click
   **Next**, then **Save & Sync**.
5. Now the place where the labels go: click **Add Target Storage**, choose **Amazon S3**, click **Next**, and enter the title `labels`, the bucket
   `images`, the prefix `labels` and the same two keys. Turn on **Can delete objects from storage**, so that a label deleted here is
   deleted there. Click **Test Connection**, then **Save**.
6. Go back to the project, and click **Label All Tasks**. For each image press the key `0`, `1` or `2`, then **Submit**, or Ctrl and Enter (Command and
   Enter on a Mac).

Each label is in the bucket as soon as it is submitted, as a small JSON file under `labels/`. New images in `digits/` come in with **Sync Storage** in the
project's settings, under **Cloud Storage**. Another project gets prefixes of its own, for its images and for its labels.

### 4. Make a dataset of the labels

`dataset.py` reads the images and the labels from the bucket, and makes a dataset of them in ClearML:

```python
import json
import shutil
from pathlib import Path
from clearml import Dataset, StorageManager

STORE = "s3://vision-training.c1.example.org:443"

for folder in ("work", "dataset"):                             # what an earlier run left
    shutil.rmtree(folder, ignore_errors=True)
for folder in ("digits", "labels"):
    StorageManager.download_folder(f"{STORE}/images/{folder}", "work")

Path("dataset/images").mkdir(parents=True)
rows = []
for file in Path("work/labels").iterdir():
    label = json.loads(file.read_text())
    if not label["was_cancelled"]:                             # not an image that was skipped
        image = Path(label["task"]["data"]["image"]).name      # s3://images/digits/000.png
        shutil.copy(f"work/digits/{image}", "dataset/images")
        rows.append(f'{image},{label["result"][0]["value"]["choices"][0]}')
Path("dataset/labels.csv").write_text("file,label\n" + "\n".join(sorted(rows)) + "\n")

data = Dataset.create(dataset_project="digits", dataset_name="digits")
data.add_files("dataset")
data.upload()
data.finalize()
print(len(rows), "images in version", data.version, "of the dataset")
```

ClearML's page shows it under **Datasets**, with its files. Label more images and run it again: that makes the next version, `1.0.1`, and the
first one stays as it was, so that you can always tell what a model was trained on.

### 5. Train

`train.py` gets the dataset from ClearML, not from the folder, and may run on another machine:

```python
import csv
from pathlib import Path
import joblib
import numpy as np
from clearml import Dataset, Task
from PIL import Image
from sklearn.model_selection import train_test_split
from sklearn.neural_network import MLPClassifier

task = Task.init(project_name="digits", task_name="first training")
settings = task.connect({"neurons": 16, "learning_rate": 0.001, "epochs": 30})
folder = Path(Dataset.get(dataset_project="digits", dataset_name="digits", alias="digits").get_local_copy())

rows = list(csv.DictReader(open(folder / "labels.csv")))
X = np.array([np.asarray(Image.open(folder / "images" / r["file"]).resize((16, 16))).ravel() / 255 for r in rows])
y = np.array([r["label"] for r in rows])
X_train, X_test, y_train, y_test = train_test_split(X, y, test_size=0.3, random_state=0, stratify=y)

model = MLPClassifier(settings["neurons"], learning_rate_init=settings["learning_rate"], random_state=0)
for epoch in range(settings["epochs"]):
    model.partial_fit(X_train, y_train, classes=np.unique(y))
    task.get_logger().report_scalar("accuracy", "test", model.score(X_test, y_test), epoch)
    task.get_logger().report_scalar("loss", "train", model.loss_, epoch)

joblib.dump(model, "digits.joblib")
print("accuracy", model.score(X_test, y_test))
```

It prints the address of its page. There, under **Scalars**, the accuracy grows with the epochs; under **Configuration** are the
settings, and the ID of the dataset it was trained on; under **Artifacts** is the model. Change `neurons`, run it again, select both in
the list, and click **Compare**.

**To download the model** on the page, click the arrow beside its name under **Artifacts**. The first time, the page asks for the
store's keys: enter `accessKey` and `secretKey`, and leave the rest as it is.

ClearML finds the metrics and models of the usual packages, such as PyTorch with TensorBoard, by itself, on a GPU as well.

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
and `filesServer` for `api_server` and `files_server`, and `s3ClusterURL` in place of `s3URL`, with
`seaweedfs.vision-training.svc:8333` as the `host` and `secure: false`.

**Prefer one address of the store for all.** ClearML keeps the address with each file. A dataset or model written to
`s3ClusterURL` can be read in the cluster alone, and the page cannot download it. The other way round, a program with
`s3ClusterURL` in its file cannot read a dataset written to `s3URL`, such as the one above: it says `Missing key and secret for
S3 storage access`. It needs an entry for that host as well, and a way to the gateway.

## How the browser gets the images

Label Studio lists the images and writes the labels inside the cluster, with the keys of whoever connected the bucket. For each image the browser asks
Label Studio, which checks that the person is signed in, and answers with an address signed for that one image, such as
`https://vision-training.c1.example.org/label-studio/signed/images/digits/000.png?X-Amz-...`. It works for the minutes that the storage says, for
whoever has it, and then no more. So the people who label need no key of the store, and nobody reads the bucket without one.

## A cluster without the Internet

It works, as nothing is downloaded but the containers' images. Your programs need the Python packages from a mirror of yours. ClearML's page asks
GitHub and ClearML's site for a few things from the browser, such as the number of stars, and works without an answer.

## When you delete the stack

The images, labels, datasets, experiments, volumes and passwords stay in the project. Installing the stack again picks them up, and the keys in
people's `clearml.conf` go on working. PostgreSQL runs on, as [The database of a stack](postgresql.md#after-you-delete-the-stack) says, and
MongoDB stops.

To delete the data for good, delete the PostgreSQL first, then the PVCs and Secrets in the project `vision-training`:

```sh
kubectl -n vision-training delete clusters.postgresql.cnpg.io labelstudio-db
```

The Secret `clearml-db-mongodb-encryption-key` belongs to MongoDB's volumes: without it nobody can read them.

**A backup** needs all of it from the same time: PostgreSQL, MongoDB, the metrics, the files and the two buckets. The stack makes none.

## Limits

- **Three servers protect the databases alone.** Label Studio, ClearML, its search, its file server and the S3 store have one replica each. When the
  node of one is lost, its page is away until the pod runs elsewhere, and the data is lost if the volume was on that node.
- **One pair of keys for the store**, which may read, write and delete everything in both buckets. Give it to those who write programs, and
  whom you trust with that.
- **Everybody who signs in sees all projects**, in Label Studio as in ClearML. Roles, reviews of labels and single sign-on are in the paid editions of both.
- **It trains nothing itself.** ClearML's page **Workers & Queues** is there, and needs a `clearml-agent`, which the stack does not bring.
- **OpenSearch in place of Elasticsearch**, which ClearML names. ClearML does not test with it; we did, with ClearML's own tests.
- **Licenses.** ClearML's server and MongoDB are under the SSPL. Using them within your organization asks nothing of you. If you offer
  ClearML itself to others as a service, section 13 asks you to publish the source of that service: read it first, or ask
  ClearML for another license. Label Studio is under the Apache License 2.0.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not under **Stacks** | One of the apps `cloudnative-pg` and `mongodb-operator` is not there, or was installed less than 10 minutes ago | Install it, and wait |
| The task `clearml` waits, and its Deployment `clearml` has no pod | The project's Pod Security level is `restricted` | Set `baseline`, see [Install](#install) |
| The task `experimentdb` fails with `cannot go back to fewer` | `dbReplicas` went from `3` to `1`, or the project has the volumes of an earlier stack with `3` | Set it to `3` |
| A program stops with `Missing key and secret for S3 storage access` | It does not find `clearml.conf`, or no `host` there is the one in the address, with its port | Put the file into the home directory, or name it in `CLEARML_CONFIG_FILE`, and compare the two |
| Label Studio's form says `Access Key ID is required` | A storage needs the keys, also where the stack has set the endpoint | Enter the two keys of the Secret `seaweedfs` |
| The same image comes back after **Skip** | Label Studio shows skipped images again when no others are left | Label it, or leave it: the programs here pass over it |
| The arrow beside a model does nothing | The browser still has the store's old keys, such as those of a stack whose data was deleted | The keys on ClearML's page under **Settings**, **Configuration**, **Web App Cloud Access** have to be those of the Secret `seaweedfs` |
| A download from ClearML's page opens a tab that never loads, at `seaweedfs.vision-training.svc` | The program wrote the file to `s3ClusterURL`, which the browser cannot reach | Read it from a program in the cluster, and use `s3URL` from now on |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the templates handle them the same way.
