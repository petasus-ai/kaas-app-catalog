# How the apps are tried on a cluster

`hack/try-upgrade` installs an app as `main` has it, puts something into it, upgrades it to the version of this tree, and
looks whether it works and still has what was put there. The maintainers' repository kaas-catalog-try runs it for
each of Renovate's pull requests that changes an app, on a cluster of its own. It is private, as its runner has all rights on that
cluster. An app without a folder here is not tried, and the run says so.

| File in `test/upgrade/<app>` | What it is |
|---|---|
| `case.yaml` | `first`: the apps it needs, installed and upgraded before it. `covers`: other charts that are tried with it. `groups`: the API groups of the CustomResourceDefinitions that it leaves, which are deleted after. `license`: why the license need not be compared, where the app's source has no tag of its `appVersion`. `{}` where there is none of them |
| `<app>.values.yaml` | The values of the app, or of one in `first`. A file is optional |
| `prepare.sh` | What has to be there before the app, such as a Secret. Optional |
| `seed.sh` | Puts something in: what a user would miss after a bad upgrade |
| `check.sh` | Whether the app works and has it. It runs before the upgrade too, so a check that is wrong itself fails there, and says nothing of the new version |

The scripts run in bash after [lib.sh](lib.sh), which has `probe` (a command in a pod of the project, such as `probe curl`),
`secret`, `expect`, `retry`, `up` and `in_pod`. A command that fails ends the try.

**Write what fails when the app is broken.** A page that answers 200 is not enough: read back what was written, write something
new, look at the version that runs (`APP_VERSION`), and that a wrong password is refused. Try the check once against an app that
you broke.

**An app with a folder here merges itself** with a patch: add its files to the rule in `.github/renovate.json`. A test fails until then.

On a cluster for tests, with its file in `KUBECONFIG`:

```sh
kubectl annotate namespace kube-system catalog.petasus.io/try-upgrade=true   # once: it deletes projects and CRDs there
go run ./hack/try-upgrade                # the apps of another version than in origin/main
go run ./hack/try-upgrade -keep gitea    # one app; where it fails, it stays to be looked at
```

What it does not see: GPUs, several replicas, an upgrade over more than one version, and much data.
