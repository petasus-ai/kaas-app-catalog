# Three-Tier Web App

The stack template `three-tier-web-app` installs a web application with a database and a cache:
PostgreSQL and Valkey side by side, then the application, then a route on the cluster's shared
gateway. The application is a small sample. The template is there to copy: set your own image in the
copy, and your application runs with the same database, cache and route.

A cluster takes one, in the project `web-app`. A copy has a project of its own.

This page is for the user who installs the stack or makes a template from it.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `web-app`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Three-Tier Web App**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `web-app` does not
   exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `web-app.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `replicas` | Application replicas | `2` by default, from 1 to 10. You can change it later. |
   | `dbStorage` | Database volume capacity | `10Gi` by default. It counts at the first install only: a later change does not resize the volume. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its four tasks, `db`, `cache`, `web` and `route`, are **Healthy**.

## What it shows

Open the output `url`. The sample is a guest book:

- **The messages are in PostgreSQL.** They stay when the pods restart, and when the stack is deleted
  and installed again.
- **The latest messages are in Valkey for 10 seconds.** The page says whether they came from the
  cache or the database: reload it to see the change.
- **The visits are counted in Valkey.** The cache is in memory, so the count starts again when the
  cache restarts.
- **Any replica serves the page.** The last line names the pod.

The other outputs:

| Output | What it is |
|---|---|
| `clusterURL` | `http://web-app.web-app.svc/`, the address inside the cluster |
| `database` | The database's address inside the cluster, with its name |
| `databaseSecret` | The Secret with the database's username and password |

In the template itself, see how the tasks fit together: `db` and `cache` depend on nothing and
install at the same time. `web` depends on both, and takes their outputs as its values. An output
cannot hold a password, so `web` gets the name of each password's Secret.

Deleting the stack leaves the database's volume and the password Secrets in the project `web-app`.
Delete the PVC and the Secrets there to free the space.

## Run your own application

Your image must run as a user other than root, take its settings from environment variables, and
keep its data in the database: the pods have no volume.

1. Go to **App Store Management > Stack Templates**, and in the menu of the version of
   `three-tier-web-app` click **Export**.
2. Edit the file. For an application `shop`, in a project of that name:

   | What | Change to |
   |---|---|
   | `metadata.labels`, `metadata.annotations` | Delete them: they mark the catalog's own templates |
   | `spec.name`, `spec.version`, `spec.displayName`, `spec.description` | Your template's, such as `shop` and `1.0.0` |
   | `project: web-app` of each task, and `namespace: web-app` of each output | `shop` |
   | The parameter `host`: `default`, `enum`, and the names in `description` | `shop.<domain>`. A project may use its own name under the domain. |
   | The stack outputs `clusterURL` and `databaseSecret` | `http://web-app.shop.svc/`, `shop/...` |
   | The values of the task `web` | Your image, as below |

   The release names (`web-db`, `web-cache`, `web-app`) may stay. If you change one, change the names
   that come from it too: the ConfigMap `<release>-connection` in the outputs, and the Service
   `<release>` in the route and in `clusterURL`.

3. On the **Stack Templates** page, click **Import** and choose the file. Open the draft, click **Check**, fix
   what it finds, and click **Release**.
4. Install a stack from it, as above.

### The values to change

In the task `web`, turn the sample off and set your image and the port it listens on. Leave
`replicas`, `database` and `cache` as they are:

```yaml
sample: {enabled: false}
image: {registry: registry.example.com, repository: team/shop, tag: "1.0.0"}
port: 3000
```

Set all three parts of `image`: a part you leave out is the sample's. The other values, when you need
them:

| Value | For | Example |
|---|---|---|
| `env`, `envFrom` | More variables, as a container has them | `env: [{name: APP_URL, value: "{{ .Values.scheme }}://{{ .Values.host }}/"}]` |
| `probes.liveness.path`, `probes.readiness.path` | Health checks over HTTP. Without a path, only the port is checked. | `probes: {readiness: {path: /health}}` |
| `probes.startupSeconds` | An application that takes more than 5 minutes to start | `probes: {startupSeconds: 900}` |
| `resources` | The container's requests and limits. The default memory limit is `512Mi`. | `resources: {limits: {memory: 1Gi}}` |
| `command`, `args` | Something other than the image's own command | `args: ["serve"]` |
| `imagePullSecrets` | A private registry. The Secret must be in the project before the install. | `imagePullSecrets: [{name: my-registry}]` |
| `runAsUser` | An image that names no user, or names one without a number | `runAsUser: 1000` |
| `readOnlyRootFilesystem` | A read-only file system, with `/tmp` still writable | `readOnlyRootFilesystem: true` |

To give a new image without a new template version each time, add a parameter, such as `imageTag`,
and set `tag: "{{ .Values.imageTag }}"`. The stack's parameters can then change it.

### The variables your application gets

| Variable | Value |
|---|---|
| `PORT` | The value `port` |
| `DATABASE_URL` | `postgresql://<user>:<password>@<host>:<port>/<database>` |
| `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER`, `DB_PASSWORD` | The same, one by one |
| `REDIS_URL` | `redis://:<password>@<host>:<port>` |
| `CACHE_HOST`, `CACHE_PORT`, `CACHE_PASSWORD` | The same, one by one |

If your application wants other names or another form, build them in `env` from these:

```yaml
env:
- {name: SPRING_DATASOURCE_URL, value: "jdbc:postgresql://$(DB_HOST):$(DB_PORT)/$(DB_NAME)"}
- {name: SPRING_DATASOURCE_USERNAME, value: $(DB_USER)}
- {name: SPRING_DATASOURCE_PASSWORD, value: $(DB_PASSWORD)}
```

The database is empty at the first install, and the user owns it: let the application make its
tables. With more than one replica, several may try at once.

An application without a cache needs no `cache` task: delete it, its name in `dependsOn` of `web`, and
the value `cache`. The same goes for the database.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The task `web` does not become healthy, and a pod shows `CreateContainerConfigError` | The image runs as root, or names its user without a number | Set `runAsUser`. If the image cannot run without root, change the image. |
| A pod restarts, and its log says `bun` was not found | Your image runs with the sample still on | Set `sample: {enabled: false}`. |
| A pod runs but never becomes ready | The application listens on another port or on `127.0.0.1` alone, or a probe's path answers 400 or above | Set `port`, listen on every address, or correct the path. |
| A pod shows `ImagePullBackOff` | A part of `image` is missing or wrong, or the registry needs a Secret | Set `registry`, `repository` and `tag`, and `imagePullSecrets`. |
| The sample's pods are not ready, and the page does not open | The database does not answer, and the sample is ready only when it does | See the pod `web-db-0` in the project. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
