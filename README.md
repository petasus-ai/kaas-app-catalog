# kaas-app-catalog

The App Catalog of Petasus Kubernetes: example stack templates, and the Helm apps they install,
which a cluster's App Store has from the start. A user installs a template as it is, or copies
it and changes the copy: writing a stack template from nothing is hard, and an example that
works on the cluster is the place to start.

The catalog is an add-on of its own, apart from the console (the release `ks-core`): its own
repository, version and upgrades. petasus-resource-manager installs it on a Petasus Kubernetes
cluster when the site turns it on.

## What it holds

| Template | Apps | What it shows |
|---|---|---|
| `git-server-1.0.1` | `postgresql` 1.0.0, `gitea` 1.0.0 | Tasks in order, one task's outputs as the next one's values, a manifest task (a route). A Git server inside the cluster for Git-based apps and the Git tasks of stacks. |
| `three-tier-web-app-1.0.0` | `postgresql`, `valkey`, `web-app`, each 1.0.0 | Two tasks side by side, and a third that takes the outputs of both. The one to copy for your own application: it runs a small sample until the copy sets an image. |
| `llm-chat-1.0.0` | `postgresql` (twice), `valkey`, `vllm`, `litellm`, `open-webui`, each 1.0.0 | A longer chain with a GPU: a model served by vLLM, LiteLLM as the gateway in front of it, and Open WebUI to chat with it. |
| `wordpress-1.0.0` | `mariadb` 1.0.0, `wordpress` 1.0.0 | The one that needs nothing of the cluster but storage, and so the one to try a new cluster with. A WordPress site on nginx and PHP-FPM, at an IP address of its own where a Service Hub gives one, else at a port of the nodes. |

How to use each template: [docs](docs/README.md). All the Helm apps: [docs/apps.md](docs/apps.md).

The first three put a route on the cluster's shared gateway, and a cluster without one does not get
them. WordPress needs neither that nor a GPU.

A cluster gets as much of the catalog as its level says, the add-on's value `level`:

| Level | For |
|---|---|
| `minimal` | Small or closed sites |
| `standard` | Most clusters; the default |
| `full` | Sites that want everything |

Each level holds the ones before it, and `catalog/levels.yaml` has the level of each chart and
template. All of today's are `minimal`. A level puts apps and templates in the App Store, and
installs none of them. The GPU examples also need `gpu.enabled`, at every level.

The apps are in the App Store as built-in apps of the `system-workspace`
(`application.kubesphere.io/builtin-app: "true"`), each with its chart's name as the label
`catalog.petasus.io/chart`, the templates as released, built-in templates
(`stacks.petasus.io/builtin: "true"`, `catalog.petasus.io/version`).

An app has its chart's plain name, such as `postgresql`, and a user may release an app of the same
name to the App Store. The catalog leaves that one alone, and knows its own by the label. But a
stack's task finds an app by its name: with two of one name in the App Store, whatever their
versions, a task that has installed neither is blocked (`AppAmbiguous`) until one is renamed or
deleted.

## How it gets into a cluster

```
this repository ─build→ quay.io/edgestack/kaas-app-catalog   (charts, templates, the tool)
                └publish→ the chart petasus-kaas-catalog      (petasus-ai/edgestack-helm)
edgespray ─mirror→ the site Harbor
                     library/       the chart and the image above (an add-on)
                     kaas-catalog/  the apps' images, each under its own name
                                    (release/catalog-images.yaml)
petasus-resource-manager ─HelmChartProxy→ the release kaas-catalog in petasus-system,
  │                                        with imageRegistry: <Harbor>/kaas-catalog/
  ├ the hook job kaas-catalog-import, after every install and upgrade
  │   import          waits for the App Store, imports the charts with imageRegistry before
  │                   their images (what is there stays)
  │   sync-templates  waits for the App Store to copy the apps into the store (<app ID>-store),
  │                   then makes the templates the cluster can take
  └ the CronJob kaas-catalog-templates, every 10 minutes
      sync-templates  makes the templates the cluster could not take before
```

`sync-templates` looks at each template in this order, and skips it in that run, with a line
of the log saying why, at the first of these that holds:

1. the cluster has a StackTemplate of its name;
2. its level is above the cluster's (`catalog/levels.yaml`, the chart value `level`);
3. it requires a switch that is off (`catalog.petasus.io/requires: gpu`, the chart value
   `gpu.enabled`);
4. the App Store has no active store copy, of the catalog's own app, of an app version a Helm task
   installs;
5. it requires the cluster's shared Gateway (`catalog.petasus.io/requires: shared-gateway`),
   `kubelb/kubelb`, and the cluster has none yet;
6. it requires an operator, by a CustomResourceDefinition of its
   (`catalog.petasus.io/requires: crd:kafkas.kafka.strimzi.io`), and the cluster has none yet. The
   operator is an app of the catalog.

A template that is there keeps everything but its icon and area, which follow the catalog's.

A template it makes has its placeholders filled:

| Placeholder | Value | For |
|---|---|---|
| `${IMAGE_REGISTRY}` | the chart value `imageRegistry`; empty for the image's own registry | an image a manifest task names |
| `${ROUTE_DOMAIN}` | the shared Gateway's first domain (`routes.kubesphere.io/project-domain`) | a parameter's default and enum |
| `${ROUTE_SCHEME}` | `https` when the Gateway has the listener `cluster-https`, else `http` | a parameter's default and enum |

A parameter's default whose placeholder has no value on the cluster is left out, and the user
fills the parameter in. A value of a parameter's enum goes the same way, and the enum with its
last value. So a parameter whose enum is its default alone is locked on a cluster that gives the
value, and open on one that does not, as the Git server's `host` is. A released template never
changes, so the values stay those of the run that made it.

## Where the images come from

The charts name each image at its own registry, such as `quay.io/edgestack/postgres` and
`docker.gitea.com/gitea`: nothing in this repository names a site. A site that keeps the images
itself mirrors each under one prefix, as `<prefix><image>`, and gives the prefix to the add-on
once, as its value `imageRegistry`. edgespray mirrors them into its Harbor's project
`kaas-catalog`, and petasus-resource-manager gives `<Harbor>/kaas-catalog/`.

- The import puts the prefix before the `registry` of each image in a chart's `values.yaml`, in
  the package the App Store keeps: `registry: quay.io` becomes
  `registry: <Harbor>/kaas-catalog/quay.io`. The app pulls from the mirror whether a user
  installs it from the App Store or a stack does, and the values the console shows say so.
- `sync-templates` gives it to `${IMAGE_REGISTRY}`, for an image a manifest task names.
- Empty, each image comes from its own registry, as on a cluster that reaches the Internet.

So a chart gives each image as a map of `registry`, `repository` and `tag` in its own
`values.yaml`, a subchart's image included (the chart `gitea` sets the official one's there). Where a
chart of others takes an image in another form, the annotation `catalog.petasus.io/image-paths` of
ours lists the value's place, one path a line, such as `trino/image/repository`. The import
changes nothing else in the file, and `test/catalog` fails when an image would not get the
prefix. A version keeps the prefix it was imported with: the App Store's versions never change.

`vllm`'s image is over 10 GB: only a site with `gpu.enabled` needs to mirror it.

## What the catalog expects

These belong to other components. When they change, the catalog changes with them.

| What | Whose |
|---|---|
| The CRDs `helmapplications`, `helmapplicationversions`, `helmcategories` (`application.kubesphere.io/v1alpha1`) | the console (`ks-core`) |
| The CRD `stacktemplates.stacks.petasus.io`; without it `sync-templates` makes nothing and succeeds | the console |
| The ConfigMap `petasus-system/kubesphere-config`, `kubesphere.yaml`, `openpitrix.s3` (the App Store's S3 address and bucket) | the console |
| The Secret `petasus-system/kubesphere-secret-config`, its item `openpitrix.yaml` alone (the S3 keys); its `kubesphere.yaml`, with the JWT secret, is never mounted | the console |
| The workspace `system-workspace` | the console |
| The S3 store's pods, `app: seaweedfs` and `tier: storage`, on port 8333 (`appStore.s3`), behind the console's NetworkPolicy `seaweedfs-all-in-one`, which lets in the console's own pods alone; the chart's NetworkPolicy `kaas-catalog-import-app-store` lets the import in too | the console |
| A store copy, `<app ID>-store`, of each active app | the console |
| The Gateway `kubelb/kubelb`, which is there while the cluster is bound to a Service Hub (`wordpress` asks for a LoadBalancer then), its annotation `routes.kubesphere.io/project-domain` and its listener `cluster-https`, which a cluster without a Service Hub does not have | petasus-resource-manager |
| The images of `release/catalog-images.yaml`, each as `<prefix><image>` in the site Harbor's public project `kaas-catalog` | edgespray |
| The values `imageRegistry`, that prefix (`<Harbor>/kaas-catalog/`), `level` and `gpu.enabled` | petasus-resource-manager |

The release must be in `petasus-system`, the namespace of the App Store's ConfigMap and Secret.

## What stays

- **Removing the add-on** takes the CronJob, and nothing the catalog put in: the apps, their
  versions and the templates stay, as stacks may run them. Delete them in the console when
  nothing uses them.
- **A lower level** takes nothing away either: what a higher one put in stays. A higher level adds
  what is missing when the add-on is upgraded with it.
- **An app or template the catalog drops or renames** stays too, beside the new one: version 0.1.0's
  `petasus-postgresql`, `petasus-gitea` and `petasus-git-server` are now `postgresql`, `gitea` and
  `git-server` ([how to move](docs/git-server.md#move-from-petasus-git-server)).
- **A cluster released from its Service Hub** loses its shared Gateway; a template made before
  stays, and installing it fails at its route. Suspend it in the console.
- **Deleting a Git server stack** leaves its data: the database's and Gitea's volumes and their
  password Secrets stay in the project `git-server`, and installing the template again picks
  them up. Delete the PVCs and Secrets there to free the space. The other templates do the same in
  their projects, `web-app`, `llm-chat` and `wordpress`; each guide says what stays.

## Licenses

This repository is Apache-2.0 (`LICENSE`), with code from openpitrix-jobs (`NOTICE`). The apps have
licenses of their own: [docs/apps.md](docs/apps.md) names each, and `NOTICE` the charts of others
that the catalog holds. The logos in `catalog/icons/apps` are their owners' trademarks, there to
tell the apps apart.

The catalog carries no Bitnami chart: Broadcom's 2026 terms forbid their free use outside
one's organization. Published charts that bundle some, as Gitea's does, are vendored without them
(`drop` in `hack/vendor/charts`), and the build and the tests refuse a chart that holds one.

## Changing the catalog

- **A chart or an image** is a new chart version (the catalog's own SemVer; the upstream
  version is `appVersion`), and a new version of every template that installs it. A chart gives
  each image as `registry`, `repository` and `tag` in its `values.yaml` (see "Where the images
  come from").
- **A template** is a new file, `catalog/templates/<name>-<version>.yaml`; the file of the
  version before goes, as its app versions leave `charts/`. Clusters keep the versions they
  have. Write the display name, the description and the outputs' descriptions in English, and
  each parameter's label and description in the five languages of the console, in the terms of
  ks-console's glossaries. A new template gets a guide in `docs/`, listed in `docs/README.md`.
- **A level** is one line of `catalog/levels.yaml` for each chart and template, by name: a new one
  needs its line, and moving one needs no new version. A template is never below a chart it
  installs.
- **A chart of others** is a subchart of one of ours, unpacked in `charts/<chart>/charts`, so that a
  build downloads nothing. `hack/vendor/charts/<chart>.yaml` lists its version, address and digest
  (`go run ./hack/vendor -digest <url>`), what to take out, and patches. Change the list, then
  `go run ./hack/vendor <chart>`. `local: postgresql` copies a chart of our own instead.
- **An icon** is a file in `catalog/icons`: an app's logo, `apps/<chart>`, or a template's
  drawing, `templates/<spec.name>.svg`, black lines, 24 by 24. The console draws the frame around it, in
  the color of the app's category or of the template's `catalog.petasus.io/area`. `make icons` puts
  the files into the charts and templates. Apps that share a logo have a
  `catalog.petasus.io/badge`, up to four letters.
- **An app a cluster takes once**, such as an operator with its custom resource definitions, has
  `catalog.petasus.io/single-instance: "true"` in its `Chart.yaml`. The App Store then refuses a second
  release, and says where the first one is. Its managers can change that for each app.
- Then `make images` (`release/catalog-images.yaml`, the images a site mirrors), `make apps`
  (`docs/apps.md`) and `make check`.

To try a template on a test cluster:
`KUBECONFIG=<file> go run ./hack/try-template catalog/templates/<file>` installs its tasks in order.

## Development

```sh
make test              # unit tests and the catalog's checks
make test-integration  # the commands against a real API server (envtest)
make images            # release/catalog-images.yaml
make apps              # docs/apps.md
make icons             # catalog/icons, into the charts and templates
make vendor            # the charts of others, into charts/
make build             # bin/kaas-catalog
```

`test/catalog` lints and packages each chart, refuses Bitnami's, installs each template on
paper (each Helm task's chart rendered with the values the task passes, each output read from
the object the task makes, each route's Service), checks the levels and the image list, and
checks that the import's prefix reaches every image. `test/integration` runs the hook job's and
the CronJob's commands against kube-apiserver with the console's CRDs and the chart's RBAC, as the
two service accounts.

Publishing needs, in this repository: the secret `QUAY_CI_BOT_SECRET` (quay.io's `edgestack`
robot, with write access to `edgestack/kaas-app-catalog`) for the image, and `MY_TOKEN` (push to
`petasus-ai/edgestack-helm`) for the chart.
