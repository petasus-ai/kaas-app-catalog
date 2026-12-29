# ML Pipelines

The stack template `ml-pipelines` runs the steps of machine learning one after the other or side by side, each in a
container of its own, and keeps what comes out:

- **Argo Workflows** runs the pipelines. Its page starts them, shows each step while it runs, and gives its logs and files.
- **MLflow** keeps the metrics and models of the runs, to compare them.
- **SeaweedFS**, an S3 store, holds the files that steps pass on to each other, and MLflow's models. **PostgreSQL** holds
  MLflow's runs and metrics.

It needs no GPU, and a step may ask for one. A cluster takes one, in the project `ml-pipelines`.

This page is for the user who installs the stack, and for those who write pipelines.

Another template, [ML Workbench](ml-workbench.md), gives people notebooks. Take this one for work that runs again and again
without anybody watching.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `ml-pipelines`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

A cluster takes one Argo Workflows. If it has the app `argo-workflows`, the task `workflows` stops with `OnePerCluster`: delete that
app first. Its workflows stay.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **ML Pipelines**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `ml-pipelines` does not
   exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `ml-pipelines.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `artifactStorage` | Artifact volume capacity | `50Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks, `db`, `storage`, `mlflow`, `workflows`, `settings` and `route`, are
**Healthy**.

The outputs:

| Output | What it is |
|---|---|
| `url` | Argo Workflows' address |
| `serviceAccount` | The ServiceAccount to sign in to it with |
| `mlflowURL` | MLflow's address, the same hostname with `/mlflow/` |
| `mlflowAdminSecret` | The Secret with the username and password of MLflow's administrator |
| `mlflowClusterURL` | MLflow's address inside the cluster, for `MLFLOW_TRACKING_URI` |
| `mlflowClientSecret` | The Secret with the username and password for programs that log to MLflow |
| `workflowsClusterURL` | The address inside the cluster of Argo Workflows' API |

## Sign in

**Argo Workflows** takes a token of Kubernetes, which lasts as long as you say. Somebody with rights on the project makes one:

```sh
echo "Bearer $(kubectl -n ml-pipelines create token argo-workflows-user --duration=8h)"
```

Open `url`, and paste the whole line, with `Bearer`, into the box in the middle, **client authentication**. Whoever has the token
may start, stop and delete the project's workflows, and read the keys of the S3 store, which the page needs to open the
steps' files.

**MLflow** asks for a username and a password, those in the Secret of `mlflowAdminSecret`:

```sh
kubectl -n ml-pipelines get secret mlflow-admin -o go-template='{{.data.username | base64decode}} {{.data.password | base64decode}}{{"\n"}}'
```

## A first pipeline

It prepares a small data set, trains two models side by side, and registers the better one in MLflow. In Argo Workflows,
open **Workflow Templates**, click **Create New Workflow Template**, replace what is there with this, and click **Create**. Or
save it as a file, and `kubectl apply -f` it.

```yaml
apiVersion: argoproj.io/v1alpha1
kind: WorkflowTemplate
metadata:
  name: iris
  namespace: ml-pipelines
spec:
  entrypoint: main
  # Every step: MLflow's own image, which has scikit-learn, and the way to MLflow.
  podSpecPatch: |
    containers:
    - name: main
      envFrom:
      - configMapRef: {name: mlflow-env}
      env:
      - {name: HOME, value: /tmp}
      - name: MLFLOW_TRACKING_PASSWORD
        valueFrom: {secretKeyRef: {name: mlflow-client, key: password}}
  templates:
  - name: main
    dag:
      tasks:
      - {name: prepare, template: prepare}
      - name: train
        template: train
        depends: prepare
        arguments:
          parameters: [{name: c, value: "{{item}}"}]
          artifacts: [{name: data, from: "{{tasks.prepare.outputs.artifacts.data}}"}]
        withItems: ["0.01", "1"]
      - name: register
        template: register
        depends: train
        arguments:
          parameters: [{name: results, value: "{{tasks.train.outputs.parameters.result}}"}]
  - name: prepare
    script:
      image: ghcr.io/mlflow/mlflow:v3.19.0-full
      command: [python]
      source: |
        from sklearn.datasets import load_iris
        load_iris(as_frame=True).frame.to_csv("/tmp/iris.csv", index=False)
    outputs:
      artifacts: [{name: data, path: /tmp/iris.csv}]
  - name: train
    inputs:
      parameters: [{name: c}]
      artifacts: [{name: data, path: /tmp/iris.csv}]
    script:
      image: ghcr.io/mlflow/mlflow:v3.19.0-full
      command: [python]
      resources: {requests: {cpu: 100m, memory: 512Mi}, limits: {memory: 1Gi}}
      source: |
        import json, mlflow, pandas as pd
        from sklearn.model_selection import cross_val_score
        from sklearn.linear_model import LogisticRegression
        data = pd.read_csv("/tmp/iris.csv")
        X, y = data.drop(columns="target"), data["target"]
        c = float("{{inputs.parameters.c}}")
        mlflow.set_experiment("iris-pipeline")
        with mlflow.start_run(run_name=f"C={c}"):
            model = LogisticRegression(C=c, max_iter=500)
            accuracy = cross_val_score(model, X, y).mean()
            mlflow.log_param("C", c)
            mlflow.log_metric("accuracy", accuracy)
            info = mlflow.sklearn.log_model(model.fit(X, y), name="model", input_example=X[:2])
        json.dump({"accuracy": accuracy, "model": info.model_uri}, open("/tmp/result.json", "w"))
    outputs:
      parameters: [{name: result, valueFrom: {path: /tmp/result.json}}]
  - name: register
    inputs:
      parameters: [{name: results}]
    script:
      image: ghcr.io/mlflow/mlflow:v3.19.0-full
      command: [python]
      source: |
        import json, mlflow
        results = json.loads('''{{inputs.parameters.results}}''')
        best = max(results, key=lambda r: r["accuracy"])
        version = mlflow.register_model(best["model"], "iris-pipeline")
        print("registered version", version.version, "with accuracy", best["accuracy"])
```

Then click **Submit**, and **Submit** again. The graph has the five steps, and is done after a minute or two:

- Click a step for its logs, and `prepare` for its file `data`, which is in the S3 store.
- In MLflow, the experiment `iris-pipeline` has a run for each value of `c`, with its accuracy. Under **Models**, `iris-pipeline` has
  version 1, from the better run. Submit it again, and there is a version 2.

## Write your own

- **The image** of a step has what it runs. The example uses MLflow's, with Python, scikit-learn and pandas, as the cluster has it
  already. Build your own for more, and give each step its `command`: without it, Argo Workflows asks the image's registry for
  it. On a site with a mirror of its own, put the mirror's address before the image, as the pod `mlflow` has it.
- **To log to MLflow**, a step takes the ConfigMap `mlflow-env` and the password in the Secret `mlflow-client`. The example's
  `podSpecPatch` gives them to all its steps.
- **Small values go on as parameters**, as the accuracy does, and **files as artifacts**. Artifacts need no setup: they go to the bucket
  `workflows`.
- **On a schedule**: a `CronWorkflow` with `workflowTemplateRef: {name: iris}`, on the page **Cron Workflows**.
- **With a GPU**: `resources: {limits: {nvidia.com/gpu: 1}}` in the step, on a cluster that has the GPU Operator.
- **From a program**, in the cluster: `POST <workflowsClusterURL>/api/v1/workflows/ml-pipelines/submit` with the token as the
  header `Authorization`, and `{"resourceKind": "WorkflowTemplate", "resourceName": "iris"}`.

A step runs as the user 8737 under the Pod Security level `restricted`, whatever its image says. An image that needs another user
gets it in the workflow's `spec.securityContext`. The root user is refused.

Pipelines run in the project `ml-pipelines`. The controller sees workflows of other projects too, but the store's and MLflow's
Secrets are here alone.

## A cluster without the Internet

It works, as nothing is downloaded but images. The steps' own images have to be in a registry the cluster reaches.

## What stays when you delete the stack

The workflows, with their files, the runs, the models and the passwords stay in the project. Installing the stack again picks them
up. While it is gone, no workflow starts or goes on.

To free the space, delete the PVCs and the Secrets in the project `ml-pipelines`, and
[the database](postgresql.md#after-you-delete-the-stack), which runs on until then. The custom resource definitions of Argo
Workflows stay too. Deleting them deletes the workflows of every project.

## Limits

- **A finished workflow goes after seven days**, with its pods. Its files stay in the bucket `workflows`, and what it logged in
  MLflow. Nothing empties the bucket by itself.
- **One sign-in for all** in Argo Workflows. It can use single sign-on, in a copy of the template (`server.sso` of its chart).
- **One replica of each part but the database, and no backup.** A running step goes on while the controller is down.
- **Argo Workflows' own resources cannot be in a manifest task** of a stack template. Make workflow templates on its page, with
  `kubectl`, or with Argo CD from a Git repository.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The page shows nothing but an error 401 or 403 | The token ran out, or `Bearer` is missing before it | Make a new one, and paste the whole line at **User**, the lowest icon |
| `The saved sklearn model references untrusted types` | MLflow saves no tree models without your word for it | Give `log_model` the types it names, as `skops_trusted_types` |
| A step does not start, and its pod says `breaks non-root policy` | It is told to run as the root user | Take that out of the workflow's `securityContext`, and build the image for another user |
| A step waits as **Pending** | No node has the CPU, memory or GPU it asks for | See the pod's events |
| MLflow answers 403, "Invalid Host header" | It was opened under another hostname | Use `mlflowURL` |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
