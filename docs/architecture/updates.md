# How a Cluster Gets New Versions by Itself

Every hour a cluster looks at [what the catalog publishes](publishing.md), and puts new versions of the apps and the stack templates in. It needs no
new release of the add-on for that. Nothing that users installed changes: the console shows that there is a new version, and the user decides.

The CronJob `kaas-catalog-update` does it, with the command `update` of the catalog's image ([internal/update](../../internal/update/update.go)):

1. It waits for a random time, up to 10 minutes, so that the clusters do not all ask at once.
2. It reads the signed list, `v1/apps.json`. It stops when no key of the catalog signed it, and when it is older than the last one that it read.
3. When the list is new, it suspends the [withdrawn versions](#take-a-version-back), and puts the newest version of each chart into the App Store.
4. It waits for the App Store to copy the new apps into the store, and makes the newest version of each stack template that the cluster can take. It
   does so each hour, as a template may wait for an operator or for the shared Gateway.

The level, the GPU switch and the [conditions of the templates](delivery.md#the-way-into-a-cluster) are those of the import. Each file is checked by its SHA-256. One
that is not right leaves out that app alone. The job fails then, and the next hour tries again.

## What does not come

| In the cluster | What happens |
|---|---|
| The app or the template was deleted | It stays away, with its new versions too |
| The newest version was deleted | It stays away, and the next one comes |
| All versions are suspended | No new one comes, until one of them is offered again |
| One of the versions is suspended | It stays so, and the next one comes |
| The console does not know a field of a template | The template is left out, and is tried again each hour |

To know this, the catalog remembers the newest version of each app and template that it ever put in. The import of the add-on and `sync-templates`
go by the same record. So an add-on whose image is older than what the cluster got since brings no old version, and no old description.

**Only the newest version comes.** A cluster that was off for a month does not get the versions in between.

## What an administrator can set

The ConfigMap `kaas-catalog-update-settings` in `petasus-system`. The catalog does not make it, so an upgrade does not change it back:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: kaas-catalog-update-settings
  namespace: petasus-system
data:
  enabled: "false"                          # no more looks; what came stays
  url: https://mirror.example/kaas-catalog  # a copy of the site, on a server with HTTPS
```

Without the ConfigMap, or an item of it, the add-on's values `updates.enabled` and `updates.url` are right. A copy of the site needs no change: the signature is the
catalog's own, wherever the files are.

A site that sets `imageRegistry` has no CronJob. Its clusters take the apps' images from the site's mirror, which does not have those of a
version that came later. They get the new versions with the add-on, as before.

## How it went

The ConfigMap `kaas-catalog-update` in `petasus-system` has it as JSON, in `state.json` ([record.go](../../internal/record/record.go)):

```sh
kubectl get configmap kaas-catalog-update -n petasus-system -o jsonpath='{.data.state\.json}'
```

| Field | What it says |
|---|---|
| `lastCheck`, `lastSuccess` | When it last looked, and when all went well |
| `looking` | Since when it looks, while it does |
| `lastError`, `lastReason` | Why the last look did not go well, in words and as one of the reasons that the console translates |
| `added` | The last 50 versions that came |
| `skipped` | Why an app or a template did not come |
| `waiting` | The templates that come by themselves once the cluster has what they need: an operator, an app, the shared Gateway, or a newer console or catalog |
| `charts`, `templates` | The newest version that the catalog ever put in |
| `withdrawn` | The versions that the catalog suspended |

**An address that cannot be reached is no failure of the job.** A cluster without the internet goes on with what its add-on brought, and `lastError` says so.

The console shows it in App Store Management, under Catalog Updates, where a platform administrator sets the address and looks at once. Its server reads
these two ConfigMaps and the CronJob by their names, so none of them changes without it. An operator that a template requires has its name for people in
[requires.go](../../internal/requires/requires.go).

To look at once without the console:

```sh
kubectl create job --from=cronjob/kaas-catalog-update look-now -n petasus-system
```

To bring back an app that was deleted, take its name out of `charts` in `state.json`, and `applied` too, and look again. For a template it is `templates`.

The ConfigMap stays when the add-on is removed. The Lease `kaas-catalog` beside it lets the import and the look for updates write into the App Store one after
the other.

## Take a version back

A newer version that is right is the better way, and comes by itself within about an hour and a half. When nobody should install a version until then, write it into
[catalog/withdrawn.yaml](../../catalog/withdrawn.yaml), with the reason. Each cluster suspends it, once. What is installed goes on. An administrator of the
cluster may offer it again, and then it stays.

A chart is never taken back alone: a template that installs it goes too, or gets another version of the chart. `make check-published` says so when
a version is not a published one.
