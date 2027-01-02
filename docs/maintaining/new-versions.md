# New Versions of Others

Two workflows look each day for what is new, and tell it on GitHub. They change nothing in the catalog by themselves.

| Workflow | Looks for | Tells it as |
|---|---|---|
| `renovate.yml`, 05:23 in Korea | New versions of the charts of others, of the apps' images, of the Actions, the base images and the Go modules | A pull request for each app, five at a time, and the issue **Dependency Dashboard** with all of them |
| `model-news.yml`, 08:41 in Korea | New models of the makers whose models the catalog has, and changed files of those models | An issue with the label `model-news`, only when there is something new |

## What a pull request has

Renovate moves the version, and runs `hack/bump` before it commits. That sets the digest
of a chart and vendors it, gives the catalog's chart and those with a copy of it their next versions, does the same for each
stack template that installs them, with [the table of templates](../stacks/README.md), the guides and the tests that name it, and makes the lists of apps and
images again. What it cannot do, such as a patch that no longer fits, stands in a comment of the pull request, and the
checks fail until somebody does it on that branch. Renovate leaves a branch alone once somebody else has pushed to it. It makes one
again only when it conflicts with `main`, or after a tick at rebase/retry in the pull request.

## What a person decides

No chart and no image merges itself but those that are tried on a cluster, below, as the checks see no
database that migrates and no GPU. A
new major version is only a line in the Dependency Dashboard: tick it there, and the next run opens the pull request. Read the
license again with it. The small programs beside an app, such as `registry.k8s.io`'s, wait there too, as they come with the next version of
the app's own chart. The Actions, the base images and the Go modules merge by themselves after the checks, as in the other
repositories.

## What moves only together

An image of a chart below that of others, such as kagent's controller `kmcp`, comes with that chart's
rights and CustomResourceDefinitions: Renovate leaves it alone, and `hack/bump` moves it with the chart. Knative Serving is of the versions
that its operator has in it, so it moves by hand with a new operator, whose pull request says how. `test/catalog` fails for a chart
whose setting of a version, such as `rayVersion`, is not that of its images.

## What is held back

It stands in `.github/renovate.json`, each with its reason: LiteLLM stays at 1.115 until 1.120. A new vLLM needs
`make check-engine`, `make check-apis` and `make check-lmcache` where Docker is, which its pull request says.

An image of `quay.io/petasus-ai/catalog` is a copy, so Renovate looks at Docker Hub for its new versions. Renovate finds an
image by the way it is written, and `test/catalog` fails for one that it would not find.

## What is tried on a cluster

The private repository kaas-catalog-try takes each pull request of an app to a KaaS cluster of its own: it installs the app as `main` has
it, puts something in, upgrades it, and looks whether the app works and still has it. [test/upgrade](../../test/upgrade/README.md) says how,
and has the apps that can be tried so far; of another, the run says that it was not. `renovate.yml` reads the
result each morning, and writes it in the pull request as the statuses **Try** and **Who merges**. An app that can be tried merges itself with a patch, and Grafana with a minor version too, when the try
passed, every chart of the pull request was tried, and the license files at the top of the app's source are the same as
before. Where one of these is not so, the status **Who merges** stays pending, and says why. LiteLLM does not merge itself, as its
image is ours. A merge is published at once: the clusters that look for updates offer the new version
within about an hour and a half ([how](../architecture/updates.md)), and the others get it with the next release.

## By hand

Change the version in `hack/vendor/charts/<chart>.yaml`, in `charts/<chart>/values.yaml` or in a template, then
`make bump`. It compares the files with the last commit.

## To set it up

It needs, once, the secret `RENOVATE_TOKEN`, a fine-grained token for this repository alone, with read and write
access to Commit statuses, Contents, Issues, Pull requests and Workflows, and read access to Dependabot alerts. Such a
token cannot read checks, so `renovate.yml` writes how CI and Image ended as a commit status, which Renovate reads
before it merges. Renew it before it ends, or `renovate.yml` fails. Issues have to be on in the repository's settings.
The secret `TRY_RESULTS_KEY` is a deploy key that reads
the results of the tries; the README of kaas-catalog-try says how to renew it.

**Never give this repository a runner of our own.** Anybody can open a pull request in a public repository, and with it give such a
runner work. What needs one goes into a private repository.

Do not give this repository to the Renovate app of Mend that runs for the others: it may not run `hack/bump`, and the
two would work on the same branches. To hear of it all, watch the repository on GitHub, or subscribe a Slack channel to
it with GitHub's app for Slack.
