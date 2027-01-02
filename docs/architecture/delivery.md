# How the Catalog Gets into a Cluster

The catalog is an add-on of its own, apart from the console (the release `ks-core`): its own
repository, version and upgrades. petasus-resource-manager installs it on a Petasus Kubernetes
cluster when the site turns it on.

What `main` has is [on GitHub Pages](publishing.md) too, and a cluster that can reach it gets [the new versions by itself](updates.md), without a
release of the add-on.

## Levels

A cluster gets as much of the catalog as its level says, the add-on's value `level`:

| Level | For |
|---|---|
| `minimal` | Small or closed sites |
| `standard` | Most clusters; the default |
| `full` | Sites that want everything |

Each level holds the ones before it, and `catalog/levels.yaml` has the level of each chart and
template. A level puts apps and templates in the App Store, and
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

## The way into a cluster

```
this repository ─build→ quay.io/edgestack/kaas-catalog   (charts, templates, the tool)
                └publish→ the chart petasus-kaas-catalog      (petasus-ai/edgestack-helm)
edgespray ─mirror→ the site Harbor
                     library/       the chart and the image above (an add-on)
                     kaas-catalog/  the apps' images, each under its own name (images.yaml of
                                    that chart), when the site asks for them
petasus-resource-manager ─HelmChartProxy→ the release kaas-catalog in petasus-system,
  │                                        with imageRegistry: <Harbor>/kaas-catalog/
  ├ the hook job kaas-catalog-import, after every install and upgrade
  │   import          waits for the App Store, imports the charts with imageRegistry before
  │                   their images (what is there stays)
  │   sync-templates  waits for the App Store to copy the apps into the store (<app ID>-store),
  │                   then makes the templates the cluster can take
  ├ the CronJob kaas-catalog-templates, every 10 minutes
  │   sync-templates  makes the templates the cluster could not take before
  └ the CronJob kaas-catalog-update, every hour, but not with an imageRegistry
      update          puts in what the catalog published since (updates.md)
```

`sync-templates` looks at each template in this order, and skips it in that run, with a line
of the log saying why, at the first of these that holds:

1. the cluster has a StackTemplate of its name, or has or had a newer version of it, or somebody
   deleted it or suspended all its versions ([What does not come](updates.md#what-does-not-come));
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

A template that is there keeps everything but its icon, its area and its words, which follow the
catalog's.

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
| The [images](images.md) of `deploy/petasus-kaas-catalog/images.yaml`, each as `<prefix><image>` in the site Harbor's public project `kaas-catalog` | edgespray |
| Way out to `https://petasus-ai.github.io`, for the new versions; without it the cluster keeps what the add-on brought | the site |
| The values `imageRegistry`, that prefix (`<Harbor>/kaas-catalog/`), `level` and `gpu.enabled` | petasus-resource-manager |

The release must be in `petasus-system`, the namespace of the App Store's ConfigMap and Secret.

## What stays

- **Removing the add-on** takes the CronJobs, and nothing the catalog put in: the apps, their
  versions and the templates stay, as stacks may run them. Delete them in the console when
  nothing uses them.
- **What an administrator deleted or suspended** stays away, also after an upgrade or a new
  installation of the add-on: the ConfigMap `kaas-catalog-update` remembers it.
- **A lower level** takes nothing away either: what a higher one put in stays. A higher level adds
  what is missing when the add-on is upgraded with it.
- **An app or template the catalog drops or renames** stays too, beside the new one: version 0.1.0's
  `petasus-postgresql`, `petasus-gitea` and `petasus-git-server` are now `postgresql`, `gitea` and
  `git-server` ([how to move](../stacks/git-server.md#move-from-petasus-git-server)).
- **A cluster released from its Service Hub** loses its shared Gateway; a template made before
  stays, and installing it fails at its route. Suspend it in the console.
- **Deleting a Git server stack** leaves its data: the database's and Gitea's volumes and their
  password Secrets stay in the project `git-server`, and installing the template again picks
  them up. Delete the PVCs and Secrets there to free the space. The other templates do the same in
  their projects, but for `streaming-analytics` and `event-driven-app`, whose Kafka cluster goes with its messages. A
  database of `postgresql-cluster` even runs on. Each guide says what stays.
