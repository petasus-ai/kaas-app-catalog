# Patches

How soon a fix of a vulnerability is in the catalog, and how it gets to a site without the Internet.

## Deadlines

They count from the day the fix can be had: a release of the software, or of the image it stands on.

| Severity (CVSS v3) | In a release of the catalog |
|---|---|
| Critical, 9.0 and more | 7 days |
| High, 7.0 to 8.9 | 30 days |
| Lower | With the next upgrade of the app |

- **Known to be used in attacks**, as in CISA's list of known exploited vulnerabilities: as if critical, whatever its number.
- **Without a fix**: say in the app's guide what to turn off until there is one.
- **What the app does not use**, such as a library that no code calls: note why in the commit, and take it with the next upgrade.

These are the catalog's own deadlines, proposed and not promised in a contract. The operator of a cluster installs the
release: until then the cluster has the old image.

To see what an image has, run a scanner of your own on `release/catalog-images.yaml`. The daily workflow `digests.yml` tells
when a tag was moved to another image, and not whether an image is vulnerable.

A vulnerability that somebody reports to us ([SECURITY.md](../../SECURITY.md)) comes in on GitHub, under **Security**, and not as an issue.

## A patch, step by step

1. Raise the image's tag in the chart, and the chart's version. A released version never changes.
2. Run `make images`: the new image gets its digest in `release/image-digests.yaml`, and in
   `deploy/petasus-kaas-catalog/images.yaml`, the list for the sites.
3. Raise the version of each stack template that installs the app.
4. Release the catalog. In the console, the app and the stack then offer the upgrade.

## A site without the Internet

A bundle has the images that the new release needs and the one at the site does not. On a machine with the Internet, at the
tag of the new release:

```sh
git show v1.2.0:deploy/petasus-kaas-catalog/images.yaml > site.yaml      # v1.2.0 is at the site
go run ./hack/patch-bundle make -n -before site.yaml -level standard     # what would be in it
go run ./hack/patch-bundle make -before site.yaml -level standard -out bundle \
  -image quay.io/edgestack/kaas-catalog:v1.3.0@sha256:<digest>       # the catalog itself
go build -o bundle/patch-bundle ./hack/patch-bundle                      # for the machine at the site
```

Give `-level` and `-gpu` as the add-on's values `level` and `gpu.enabled` have them at the site. Put the chart
`petasus-kaas-catalog` of the release into the directory too, and carry it over. At the site, after `docker login` to its Harbor:

```sh
./bundle/patch-bundle load -from bundle -apps harbor.example.org/kaas-catalog/ -platform harbor.example.org/library/
```

Then upgrade the add-on to the new chart, and the apps and stacks in the console.

- **Each image is taken by its digest**, with all its platforms. One of `release/rebuilt-images.yaml`, whose maker builds the tag
  again every night, is taken by its tag, and `bundle.yaml` has the digest it had. `load` first reads the whole bundle: if a file is damaged
  or missing, it pushes nothing.
- **The images of `kept` in `images.yaml` are not in a bundle.** Their licenses let nobody give a copy away: the site gets them
  itself.
- **Layers that images share are in it once.** Images for GPUs still take 10 GB and more each.
- `load` again after a broken connection: what is there already is not sent again.
