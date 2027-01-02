# Model Serving

The stack template `model-serving` turns a machine learning model into an API that other programs call:

- **MLflow** keeps the runs of your training programs and a registry of models, each with its versions. Its page is on a route of the
  cluster's shared gateway.
- **KServe** runs a version of a registered model as a server in the cluster. The stack teaches it to fetch models from
  this MLflow.
- **A small gateway** stands before the models on the same hostname, and lets in only callers with a key that you gave out.
- **SeaweedFS**, an S3 store, holds the models' files, and **PostgreSQL** the runs, the metrics and the registry.

It needs no GPU. Your training programs run where they run now, on a laptop or in the cluster: the stack runs none of them. A cluster
takes one, in the project `model-serving`.

This page is for the user who installs the stack, and for those who train and serve models with it.

For language models, take [LLM Chat](llm-chat.md) or [Distributed Inference](distributed-inference.md). To run the training
itself again and again, take [ML Pipelines](ml-pipelines.md), which has an MLflow of its own.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 0.4 CPU and 1.8 GiB requested; the memory limits add up to 6.5 GiB |
| For each model | 0.1 CPU and 512 MiB requested, with a limit of 2 GiB, unless you say otherwise |
| Storage | 74 GiB by default, from the default storage class: 50 for the models, and 8 for each of the three servers of the database |
| Disk of a node | 1 GB of images, compressed, and more once unpacked |
| Apps | `cloudnative-pg`, `kserve-crd` and `kserve-resources`, see below |
| Pod Security | Any level, `restricted` too |
| Internet | For nothing but the images |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `model-serving`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

**First three apps from the App Store**, each once for the whole cluster, with their default values. A cluster that has one of them
already needs no second:

1. `cloudnative-pg`, the operator that runs the stack's PostgreSQL: see
   [The database of a stack](postgresql.md#before-the-first-of-these-stacks).
2. `kserve-crd`, and when it is ready `kserve-resources`, both in a project of their own, such as `kserve`. They need neither Knative nor
   cert-manager.

The template appears under **Stacks** within 10 minutes after. Leave the apps there while the stack is.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Model Serving**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `model-serving` does not
   exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `model-serving.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `artifactStorage` | Model volume capacity | `50Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks, `db`, `storage`, `mlflow`, `serving`, `gateway` and `route`, are **Healthy**.

The outputs:

| Output | What it is |
|---|---|
| `url` | MLflow's address, for people and for programs |
| `modelsURL` | The address of the models. The model `iris` answers at `<modelsURL>iris/invocations` |
| `adminSecret` | The Secret with the username and password of MLflow's administrator |
| `clientSecret` | The Secret with the username and password for programs that register models |
| `clusterURL` | MLflow's address inside the cluster, for programs there |

## Sign in

Open `url`, and sign in as `admin` with the password in the Secret of `adminSecret`:

```sh
kubectl -n model-serving get secret mlflow-admin -o jsonpath='{.data.password}' | base64 -d
```

## A model, from training to an API

The commands are for a shell with `kubectl` and Python, and the hostname is an example: put yours in its place.

### 1. Train it and register it

Tell MLflow's Python package where the server is, and who you are:

```sh
pip install mlflow==3.19.0 scikit-learn==1.9.1

export MLFLOW_TRACKING_URI=https://model-serving.c1.example.org
export MLFLOW_TRACKING_USERNAME=client
export MLFLOW_TRACKING_PASSWORD=$(kubectl -n model-serving get secret mlflow-client -o jsonpath='{.data.password}' | base64 -d)
```

Save this as `train.py`. It learns to tell three kinds of iris by the size of their petals and sepals, and registers the model as `iris`:

```python
import sys, mlflow
from sklearn.datasets import load_iris
from sklearn.linear_model import LogisticRegression
from sklearn.model_selection import cross_val_score

c = float(sys.argv[1])
X, y = load_iris(return_X_y=True, as_frame=True)
model = LogisticRegression(C=c, max_iter=500)
mlflow.set_experiment("iris")
with mlflow.start_run(run_name=f"C={c}"):
    accuracy = cross_val_score(model, X, y).mean()
    mlflow.log_param("C", c)
    mlflow.log_metric("accuracy", accuracy)
    mlflow.sklearn.log_model(model.fit(X, y), name="model", input_example=X[:2], registered_model_name="iris")
print("accuracy", accuracy)
```

```sh
python train.py 0.01
```

It prints the accuracy, `0.86`. On MLflow's page, click **Model training** at the top left: under **Experiments**, `iris` has the run, and
under **Model registry** is the model `iris` with its version 1.

### 2. Serve it

```sh
kubectl apply -f - <<'EOF'
apiVersion: serving.kserve.io/v1beta1
kind: InferenceService
metadata:
  name: iris
  namespace: model-serving
spec:
  predictor:
    model:
      modelFormat: {name: mlflow}
      storageUri: models:/iris/1
EOF
kubectl -n model-serving wait inferenceservice/iris --for=condition=Ready --timeout=10m
```

`storageUri` is the model's name and version in MLflow. KServe fetches it from there, and starts a server with it. The name of
the `InferenceService` is the one in the API's address, and may be another than the model's.

### 3. Give out a key

Nobody gets in without a key. The keys are the entries of the Secret `model-keys`, which you make: one for each program or
person that calls your models, so that you can take back one without the others. Here is the first, for a program called `shop`:

```sh
kubectl -n model-serving create secret generic model-keys --from-literal=shop=$(openssl rand -hex 24)
```

### 4. Ask it

```sh
KEY=$(kubectl -n model-serving get secret model-keys -o jsonpath='{.data.shop}' | base64 -d)

curl https://model-serving.c1.example.org/serving/iris/invocations \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"dataframe_split": {
        "columns": ["sepal length (cm)", "sepal width (cm)", "petal length (cm)", "petal width (cm)"],
        "data": [[5.1, 3.5, 1.4, 0.2], [7.0, 3.2, 4.7, 1.4]]}}'
```

The answer is `{"predictions": [0, 2]}`: the first flower is of kind 0, the second of kind 2. A new
key works after a minute or two. Until then the answer is `401`.

### 5. Serve version 2

The second flower was the wrong kind: it is of kind 1. Train a better model. The same program with another setting makes version 2:

```sh
python train.py 1
```

Compare the two runs in MLflow. Version 2 has an accuracy of `0.97`, so serve that one:

```sh
kubectl -n model-serving patch inferenceservice iris --type merge \
  -p '{"spec": {"predictor": {"model": {"storageUri": "models:/iris/2"}}}}'
kubectl -n model-serving rollout status deployment/iris-predictor
```

Ask again as before: now it is `{"predictions": [0, 1]}`. Version 1 answered until version 2 was ready, and its pod goes half a minute later. To go back, patch it to `models:/iris/1`.

## Keys

Add a key for one more caller, or take one back:

```sh
kubectl -n model-serving patch secret model-keys -p "{\"stringData\": {\"billing\": \"$(openssl rand -hex 24)\"}}"
kubectl -n model-serving patch secret model-keys --type json -p '[{"op": "remove", "path": "/data/billing"}]'
```

It counts after a minute or two, without a restart. A key opens all models of the stack, and nothing of MLflow. A key with fewer than 16 characters
is not taken.

The gateway writes a line for each request, with the caller's name, the model, the status and the time it took:

```sh
kubectl -n model-serving logs deployment/model-gateway
```

## Your own models

- **What works as it is**: what MLflow's `log_model` or `mlflow.pyfunc` saved, and needs no more than scikit-learn, pandas,
  NumPy and SciPy, which the server has. Train with the same version of scikit-learn, `1.9.1`, as in the example. A model with code of
  your own (`mlflow.pyfunc.PythonModel`) needs Python 3.11 too, as the server has: that code does not load in another version.
- **Other packages**, such as XGBoost or PyTorch: build an image with them, and name it in the `InferenceService`, beside `storageUri`:

  ```dockerfile
  FROM ghcr.io/mlflow/mlflow:v3.19.0-full
  # Without --no-deps, pip adds a large library for GPUs.
  RUN pip install --no-cache-dir --no-deps xgboost==3.2.0
  ```

  ```yaml
      image: registry.example.com/mlflow-xgboost:1
  ```

- **What to send**: `dataframe_split` and `dataframe_records` for tables, `inputs` and `instances` for arrays. MLflow's page of the
  model shows its input under **Schema**.
- **More memory or CPU** than the 2 GiB: `resources` beside `storageUri`, such as `resources: {requests: {memory: 2Gi}, limits: {memory: 6Gi}}`.
- **More than one server** for a model: `minReplicas: 2` under `predictor`.
- **An alias in place of a number**: `storageUri: models:/iris@champion` takes the version that has the alias `champion` in MLflow, when the
  server starts. Moving the alias changes nothing that runs. A number says what is served, and going back is one line.

What is served, and from where:

```sh
kubectl -n model-serving get inferenceservice -o custom-columns=NAME:.metadata.name,MODEL:.spec.predictor.model.storageUri,READY:'.status.conditions[?(@.type=="Ready")].status'
```

## Programs in the cluster

They register models at `clusterURL`, `http://mlflow.model-serving.svc:5000`, and ask models with a key at
`http://model-gateway.model-serving.svc/serving/iris/invocations`. A NetworkPolicy keeps other projects from
the models' own Services, which ask for no key, where the cluster's network enforces such policies.

## A cluster without the Internet

It works, as nothing is downloaded but images. Your programs need the Python packages from a mirror of yours.

## When you delete the stack

First delete the models you serve, `kubectl -n model-serving delete inferenceservice --all`. The stack does not know
them, and they would run on without the NetworkPolicy that keeps other projects out.

The runs, the registered models, the keys and the passwords stay in the project. Installing the stack again picks them up: then apply your
`InferenceService` again. To free the space, delete the PVCs and the Secrets in the project `model-serving`, and
[the database](postgresql.md#after-you-delete-the-stack), which runs on until then.

**A backup** needs the database and the S3 store's volume from the same time: the one has the registry, the other the files. The stack makes
none.

## Limits

- **A model may run code.** A server gets no password of MLflow and no rights in the cluster. Still serve only models of people you trust.
- **Everybody with the account `client` may register models.** They read those of others, and change their own. The administrator adds more
  users in MLflow.
- **A key is for all models**, and nothing limits how often a caller asks. The gateway takes requests of up to 1 GiB.
- **No scaling to zero, and no share of the traffic for a new version**: in KServe these need Knative.
- **One replica of MLflow and of the S3 store, and no backup.** While they are away the models answer on, but no server starts anew, as
  it fetches its model first.
- **`models:/` belongs to this stack in the whole cluster.** An `InferenceService` of another project that asks for it does not start, as the
  password of MLflow is in this project alone.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not under **Stacks** | One of the apps `cloudnative-pg` and `kserve-crd` is not there, or was installed less than 10 minutes ago | Install it, and wait |
| An API answers `401` | The key is not in `model-keys`, is shorter than 16 characters, or was made less than two minutes ago | See which keys count: `kubectl -n model-serving logs deployment/model-gateway \| grep "keys of"` |
| An API answers `502`, `no model ... answers` | No `InferenceService` of that name is ready | See its pod: `kubectl -n model-serving get pods` |
| The pod waits in `Init:Error`, and `kubectl logs <pod> -c storage-initializer` ends with `Model Version ... not found` | `storageUri` names a model or version that MLflow does not have | Correct it. A version that ran before runs on meanwhile |
| The pod is in `CrashLoopBackOff`, and its log warns that `The version of Python that the model was saved in ... differs` | The model has code of your own, saved by another version of Python than 3.11 | Log it again from Python 3.11 |
| The pod is in `Init:CreateContainerConfigError`: `secret "mlflow-client" not found` | The `InferenceService` is in another project | Make it in `model-serving` |
| `status.url` of an `InferenceService` leads nowhere | KServe makes up that address. The stack does not use it | Use `modelsURL` |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
