# What the Catalog Publishes

The workflow [Publish](../../.github/workflows/publish.yml) puts the catalog of `main` on GitHub Pages, once **CI** and **Image** have passed:

| Address | What it is |
|---|---|
| `https://petasus-ai.github.io/kaas-catalog/charts` | A Helm repository with every chart of the catalog |
| `https://petasus-ai.github.io/kaas-catalog/v1/apps.json` | The signed list of the stack templates, for clusters that look for new versions by themselves |

A cluster with the add-on reads the list every hour, and puts in what is new ([how](updates.md)). So what is merged into `main` is offered to users
within about an hour and a half, without a release.

## The Helm repository

```sh
helm repo add petasus https://petasus-ai.github.io/kaas-catalog/charts
```

It is a repository like any other, and the console takes its address as an app repository too. Its apps are then apart from those of the add-on: they have
other IDs, no level, no translated description, and no stack template installs them.

- **An old version stays.** The console takes a version out of its list when the repository has it no more.
- **A published version never changes.** A chart with the same version and another content stops the workflow, and everything after it waits. So
  `make check-published`, which CI runs, finds it before the merge. Raise the version.
- **The icons are files,** and the index has their addresses. In the charts they are data URIs, and 169 of those would make the index ten times as large.

## The list

`apps.json` has `signed`, and `signatures` over the bytes of `signed` as they stand in the file, made with Ed25519. Its fields are in
[feed.go](../../internal/feed/feed.go). Everything else is checked by its SHA-256: the list has that of each file it names, and the index of the charts
has that of each package. So a copy of the site on another server is as good as the site.

- **Paths are relative to the list.** The address may change.
- **The name of a file has its digest,** but for `apps.json`, `charts/index.yaml` and the packages of the charts. GitHub Pages lets a cache keep a file for 10 minutes, so a
  file that changed under its name would not fit the list. The files of the list before stay for one more build.
- **The charts that the catalog has now** are those of `levels.yaml`, in the package `meta`. The index has those too that it once had.
- **The words, the icon and the backups of a stack template** may change without a new version, as they do in a cluster. What it installs may not.
- **A withdrawn version** ([how](updates.md#take-a-version-back)) stays in the repository. The clusters suspend it.
- **A new field** does not change `schemaVersion`. A field that goes, or means another thing, makes a new schema in a directory of its own (`v2/`), and `v1/` stays.

## How a build goes

`hack/publish` reads the site that is there, checks all of it, adds the new versions, and writes the whole again, as Pages replaces a site as a whole. It stops when
it cannot read a file, so that no version gets lost. The workflow then waits 11 minutes, until no cache has the site before, and reads everything as a cluster
would. Only then the next build begins. When nothing changed, it publishes nothing.

To try it here:

```sh
go run ./hack/publish -new-key /tmp/key.pem > /tmp/pub.pem   # a key to try with; its public half goes to internal/feed/keys.pem
CATALOG_SIGNING_KEY="$(cat /tmp/key.pem)" go run ./hack/publish -first -address http://127.0.0.1:8000 -out dist/site
python3 -m http.server --bind 127.0.0.1 --directory dist/site 8000
go run ./hack/publish -verify -address http://127.0.0.1:8000
```

## To set it up

1. Settings → Pages → Source: **GitHub Actions**.
2. The private key as the secret `CATALOG_SIGNING_KEY` of the environment `github-pages`, which only `main` may use.
3. Actions → **Publish** → Run workflow, with **first**. It refuses when something is published already.

## To change the key

`internal/feed/keys.pem` may have more than one key. Add the new public key and release the add-on. When the clusters have that release, put the new private key in the
secret, and take the old public key out with a later release. A key that got out is taken out at once: clusters without the new one then get
nothing new until their add-on is upgraded. The console's server has the public keys too, in kubesphere's `pkg/models/catalogupdates/feed.go`: it tries an address
before an administrator saves it, and refuses one whose list is signed with a key it does not know.

## To give it a domain

GitHub sends the old address on to a custom domain, so the clusters and the registered repositories go on with the one they know. Change `Address` in
`internal/feed/feed.go` in the same step: the next build writes the addresses of the icons anew. A site that lets out only some addresses has to
let out the new one first. Do not take a domain away again.

## How large it may get

GitHub Pages takes 1 GB, and asks for less than 100 GB a month. A console that has the repository registered keeps the index in one object, for which
etcd takes 1.5 MB. A version adds about 55 KB to the site and 0.3 KB to the packed index. The workflow warns at 70% of each, which is about
2,500 versions for the index. Then old versions have to go, and which ones is to be decided.
