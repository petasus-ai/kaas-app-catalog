# ML Workbench

The stack template `ml-workbench` gives each person a JupyterLab of their own, and the team one place
for the runs, metrics and models of their work:

- **JupyterHub** signs people in and starts a server for each, with their files on a volume of their
  own.
- **MLflow** keeps what the notebooks log. A notebook needs no setup for it: the address, the client
  and an account are there.
- **PostgreSQL** holds MLflow's runs and metrics, and **SeaweedFS**, an S3 store, holds the models and
  files.

It needs no GPU. A cluster takes one, in the project `ml-workbench`.

This page is for the user who installs the stack, and for those who work in it.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `ml-workbench`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **ML Workbench**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `ml-workbench` does not
   exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `ml-workbench.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `homeStorage` | Home volume capacity | `10Gi` by default, for each user. A later change counts for new users only. |
   | `serverMemory` | Memory limit per user | `4G` by default. A later change counts when a user's server starts again. |
   | `artifactStorage` | Artifact volume capacity | `50Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its five tasks, `db`, `storage`, `mlflow`, `jupyterhub` and `route`, are
**Healthy**.

The outputs:

| Output | What it is |
|---|---|
| `url` | JupyterHub's address |
| `adminSecret` | The Secret with the username and password of JupyterHub's administrator |
| `mlflowURL` | MLflow's address, the same hostname with `/mlflow/` |
| `mlflowAdminSecret` | The Secret with the username and password of MLflow's administrator |
| `mlflowClusterURL` | MLflow's address inside the cluster, for `MLFLOW_TRACKING_URI` |

## Let people in

Nobody gets in without an administrator:

1. A new user opens `url`, clicks **Sign up**, and chooses a username and a password of 10 characters or
   more.
2. The administrator signs in with the username and password of the Secret `adminSecret`, opens
   `<url>hub/authorize`, and authorizes the user.
3. The user signs in.

The administrator sees who has a server, and stops one, under **Admin**. An administrator does not open
the servers of others.

## A first run

1. Sign in to JupyterHub and start your server. The first start on a node takes a few minutes: the
   notebook image is over 1 GB.
2. Open a Python notebook and run this:

   ```python
   import matplotlib.pyplot as plt
   import mlflow
   from sklearn.datasets import load_iris
   from sklearn.linear_model import LogisticRegression

   mlflow.set_experiment("iris")
   X, y = load_iris(return_X_y=True, as_frame=True)
   with mlflow.start_run(run_name="first"):
       model = LogisticRegression(max_iter=500).fit(X, y)
       mlflow.log_metric("accuracy", model.score(X, y))
       fig, ax = plt.subplots()
       ax.scatter(X.iloc[:, 0], X.iloc[:, 1], c=y)
       mlflow.log_figure(fig, "iris.png")
       mlflow.sklearn.log_model(model, name="model", registered_model_name="iris", input_example=X[:2])
   ```

3. Open MLflow at `mlflowURL`. It asks for a username and a password. Yours are in your server:

   ```python
   import os
   print(os.environ["MLFLOW_TRACKING_USERNAME"], os.environ["MLFLOW_TRACKING_PASSWORD"])
   ```

   Clear that output before you share the notebook.

4. The experiment `iris` has your run, with its metric, its figure and its model. The numbers are in
   PostgreSQL and the files in the S3 store. MLflow passes the files on, so no notebook has the store's
   keys.

The link that MLflow prints after a run is its address inside the cluster, which your browser cannot
open. Open `mlflowURL` instead.

Everyone sees the experiments and models of everyone. Only who made one, or MLflow's administrator, may
change it.

## What is in a notebook

The image is Jupyter's `scipy-notebook`: Python with pandas, scikit-learn, matplotlib and more. It has no
MLflow. When your server starts, a small container copies MLflow's Python client from MLflow's own image
into it, so nothing is downloaded from the Internet and the client has the server's version. The client
is there for the image's own Python, not in a virtual environment you make: install `mlflow` there
yourself.

- **Packages you install** with `pip install` go when the server stops. Only your home directory,
  `/home/jovyan`, stays. `pip install --user` puts a package there. It needs the Internet or a package
  mirror.
- **Tree models of scikit-learn**, such as a random forest: MLflow saves models in the format `skops`,
  which refuses types it does not know. Give `log_model` the types it names, as `skops_trusted_types`, or
  `serialization_format="cloudpickle"`, for models that only people you trust can change.
- **A server that nobody uses for 8 hours stops.** Long work with no page open and no output counts as
  unused.
- **A notebook reaches** the Internet and the project `ml-workbench`. Other projects, the cluster's nodes
  and the Kubernetes API are closed to it.

## Log from elsewhere in the cluster

A training job in another project sets `MLFLOW_TRACKING_URI` to the output `mlflowClusterURL`. For the
account, use the one MLflow has for programs: the Secret `mlflow-client` in the project `ml-workbench` has
its `username` and `password`, for `MLFLOW_TRACKING_USERNAME` and `MLFLOW_TRACKING_PASSWORD`. A pod reads
only the Secrets of its own project, so copy it there.

## What stays when you delete the stack

The users' volumes, the runs, the models, the accounts and the passwords stay in the project. Installing
the stack again picks them up.

Users' servers keep running when the stack goes. Stop them first, under **Admin** in JupyterHub, or delete
the pods `jupyter-<username>` afterwards.

To free the space, delete the PVCs and the Secrets in the project `ml-workbench`, and
[the database](postgresql.md#after-you-delete-the-stack), which runs on until then. PVCs named
`claim-<username>` are the users' homes.

## Limits

- **Deleting a user in JupyterHub deletes their volume** with all their files. Their runs and their MLflow
  account stay.
- **The users should trust each other.** All the notebooks and MLflow are on one hostname, which a browser
  treats as one site.
- **One replica of each part but the database, and no backup.** While a node is down, what runs on it is not reachable.
- **No GPU for notebooks.** It would take another image and a device request, in a copy of the template.
- **Another notebook image**, in a copy of the template, must have JupyterHub 5, and pandas, pyarrow and
  SQLAlchemy for the MLflow client.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| Sign-in fails right after sign-up | The administrator has not let the user in | Open `<url>hub/authorize`. |
| A server stays at **Pending** | The node pulls the image, or no node has 1 GB of memory free | See the events on the page. Stop servers nobody uses. |
| The kernel dies | The notebook took more memory than the limit | Raise `serverMemory`, and stop and start the server. |
| Logging to MLflow answers 401 | MLflow did not answer when the server started, so the hub made no account | Check the pod `mlflow`, then stop and start the server. |
| MLflow answers 403, "Invalid Host header" | It was opened under another hostname | Use `mlflowURL`. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
