# Development

```sh
make check             # all that CI checks: before every commit (CLAUDE.md)
make test              # unit tests and the catalog's checks
make test-integration  # the commands against a real API server (envtest)
make images            # release/catalog-images.yaml, the images' digests, and the add-on chart's images.yaml
make check-published   # whether a published version has another content here
make verify-digests    # whether each image's tag still has its digest
make mirror            # the copies of Docker Hub's images that are missing at quay.io
make apps              # docs/apps.md
make icons             # catalog/icons, into the charts and templates
make vendor            # the charts of others, into charts/
make bump              # what a new version of another's chart or image brings with it
make model-news        # what is new on Hugging Face for the catalog's models
make build             # bin/kaas-catalog
make image check-image # the catalog's image, and a run of it against a real API server (Docker on Linux)
```

## The tests

`test/catalog` lints and packages each chart, refuses Bitnami's, installs each template on
paper (each Helm task's chart rendered with the values the task passes, each output read from
the object the task makes, each route's Service), checks the levels, the image list and the digests, and
checks that the import's prefix reaches every image and that each image of Docker Hub is named where
`release/docker-hub-images.yaml` says. `test/integration` runs the hook job's and
the CronJobs' commands against kube-apiserver with the console's CRDs and the chart's RBAC, as the
two service accounts. For the [look for updates](../architecture/updates.md) it publishes the repository on a server of its own.

The workflow `codeql.yml` reads the Go code and the workflows for security mistakes, at each push to `main`, in each pull request and once a
week. What it finds is on GitHub under **Security**, **Code scanning**. Fix it, or dismiss it there with the reason.

## Publishing

The Helm repository and the list on GitHub Pages need [a setting and a key](../architecture/publishing.md#to-set-it-up). The rest is for the add-on.

Publishing needs, in this repository: the secret `QUAY_CI_BOT_SECRET` (quay.io's `edgestack`
account, with write access to `edgestack/kaas-catalog` and to new repositories under
`petasus-ai/catalog/`) for the image and the copies, `QUAY_API_TOKEN` (an OAuth token of the same
account with the scope `repo:admin`) to make the repository of a new copy public, which a push leaves
private, and `MY_TOKEN` (push to `petasus-ai/edgestack-helm`) for the chart.
