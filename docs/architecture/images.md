# Where the Images Come From

The charts name each image at its own registry, such as `quay.io/edgestack/postgres` and
`docker.gitea.com/gitea`: nothing in this repository names a site. A site that keeps the images
itself mirrors each under one prefix, as `<prefix><image>`, and gives the prefix to the add-on
once, as its value `imageRegistry`. On a site that sets `kaas_catalog_images_mirrored`,
edgespray mirrors them into the site Harbor's project `kaas-catalog` (`cluster.yml`, the tags
`download-kaas-catalog-images` and `upload-kaas-catalog-images`), and petasus-resource-manager
gives `<Harbor>/kaas-catalog/`.

## The mirror of a site

The add-on's chart carries the list, `deploy/petasus-kaas-catalog/images.yaml`: each image with the
lowest level that needs it, and whether only `gpu.enabled` does. So the list a site mirrors is that
of the catalog it installs.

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

## Images of Docker Hub

Docker Hub limits the pulls of an address, 100 in 6 hours without an account, and the
clusters of a site often share one address. So the charts name a copy, `docker.io/valkey/valkey` as
`quay.io/petasus-ai/catalog/valkey/valkey`, with the same tag, for linux/amd64 and linux/arm64.
`release/docker-hub-images.yaml` lists each image with its license, where its source is, and whether the
license lets the catalog keep a public copy. Where it does not, the image
stays at `docker.io`, as Mattermost's does, and gets no prefix: it is under `kept` in `images.yaml`,
and edgespray does not mirror it. A site that uses those apps much gives its nodes an account of
Docker Hub.

## LiteLLM's image

LiteLLM's image is one of our own, `quay.io/petasus-ai/litellm`: the official one without its enterprise
code, whose license lets nobody mirror it, or run it in production without a subscription, and with two changes:
it follows no redirect of a model's server, but for the calls that `images/litellm/changes.py` names, and it has no
pass-throughs, such as `/vllm/`, which let every key send any path to a model's server. All else in it is unchanged.
`images/litellm/Dockerfile` makes it, `images/litellm/compare.sh` checks it against the official one,
`images/litellm/redirects.py` and `images/litellm/passthroughs.py` test the changes, and the workflow
`litellm.yml` publishes it when the chart names a tag that is not there yet.

## Digests

A tag can be moved to another image, so `release/image-digests.yaml` holds the digest of each image,
and `images.yaml` gives it to the sites (`digest`). `make images` looks up the digest of an image that is new and
never changes one it has; CI fails for an image without one. The workflow `digests.yml` asks the registries
each day, and `image.yml` before a release, whether each tag still has its digest (`make verify-digests`). When one was
moved, find out why, test the new image, delete its line and run `make images`. An image that a push of
this repository publishes, `quay.io/petasus-ai/litellm`, gets its digest from a second `make images` after that push. A copy
of an image of Docker Hub gets the digest it will have at once.
Some makers build a released tag again every night and remove the image it had, as Debezium does, and GitLab with its registry. `release/rebuilt-images.yaml`
lists those: they have no digest, the check only asks whether the tag is there, and a site copies them by their tag.

The charts name the tag alone, on purpose. A mirror may take fewer platforms of an image than it has, and
the index in the mirror then has another digest: a pod that asked for the first one would find no image. So a cluster
that pulls from the images' own registries takes what the tag is that day, and the daily check is what tells.

## Large images, and what is not an image

The images of `vllm` and of Dynamo's workers are over 10 GB each: only a site with `gpu.enabled`
needs to mirror them. PyTorch's, over 3 GB, comes with `kubeflow-trainer`, which every `standard`
cluster has in its App Store, with or without GPUs.

Some apps fetch more than images, such as plugins, a vulnerability database or the images of the
jobs a user runs. On a closed site these need a mirror of their own; the guides, and the comments of
each chart's `values.yaml`, say which.

## Patches

[Patches](../maintaining/patches.md) has the deadlines for a vulnerability, and how a site without the Internet
gets a release: `hack/patch-bundle` puts the images it does not have yet into one directory, by their digests.
