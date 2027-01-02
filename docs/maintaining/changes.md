# Changing the Catalog

How to make an app or a stack template, step by step and with an example to copy:
[Making apps and stacks](../authoring/README.md). In short:

- **A chart or an image** is a new chart version (the catalog's own SemVer; the upstream
  version is `appVersion`), and a new version of every template that installs it. A chart gives
  each image as `registry`, `repository` and `tag` in its `values.yaml` ([Where the
  images come from](../architecture/images.md)).
- **An image of Docker Hub** needs its line in `release/docker-hub-images.yaml`, once its license is read.
  With `copy: true`, name it at `quay.io/petasus-ai/catalog/<repository>`. The workflow `mirror.yml`
  copies it there when the branch is pushed. A copy is public at once.
- **A template** is a new file, `catalog/templates/<name>-<version>.yaml`; the file of the
  version before goes, as its app versions leave `charts/`. Clusters keep the versions they
  have. Write the display name in English, and the description, the outputs' descriptions and
  the summaries, each parameter's label and description in the five languages of the console, in the terms of
  the glossaries ([The languages of the catalog](../localization/README.md)). A new template gets a guide in
  `docs/stacks/`, and a line in the table of `docs/stacks/README.md`.
- **A chart's description** is in English in its `Chart.yaml`, and in the console's five languages in
  `catalog/descriptions/<chart>.yaml`, with a summary of one line for the app's card. A better text in any of them needs no new version: the next import
  gives it to the apps that a cluster has.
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
- **A version that should not have gone out** goes into `catalog/withdrawn.yaml` ([how](../architecture/updates.md#take-a-version-back)).
- Then `make images` (`release/catalog-images.yaml`, `release/image-digests.yaml`, and the add-on chart's
  `images.yaml`, which a site mirrors), `make apps`
  (`docs/apps.md`) and `make check`.

What is merged reaches the clusters by itself, within about an hour and a half ([how](../architecture/updates.md)). So merge what users may install.

To try a template on a test cluster:
`KUBECONFIG=<file> go run ./hack/try-template catalog/templates/<file>` installs its tasks in order.
`KUBECONFIG=<file> go run ./hack/try-upgrade <app>` tries the upgrade of an app from `main`'s version ([how](../../test/upgrade/README.md)).
