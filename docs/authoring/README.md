# Making Apps and Stacks

How to make a Helm app or a stack template for the App Store of a Petasus Kubernetes cluster, so that it
installs, upgrades and goes away the way the others there do. It is for any team, inside the company or
outside it, and needs no knowledge of this repository beforehand. You should know Kubernetes and Helm.

| Read | For |
|---|---|
| This page | What to make, the rules, the steps from an idea to a release, and the checks |
| [Making a Helm app](helm-apps.md) | The chart: files, values, images, passwords, volumes, security, operators, and an example to copy |
| [Making a stack template](stack-templates.md) | The template: parameters, tasks, outputs, routes, and an example to copy |
| [Adding a model](models.md) | An app of one language model: the model file, its profiles and their tests on a GPU |

The examples in the two pages are one: Memos, a small web app for notes, as an app, and the stack
`team-notes`, which installs it with a PostgreSQL and a route. Neither is in the catalog. Both were
installed as they are printed.

## The words

| Word | Meaning |
|---|---|
| **App** | A Helm chart in the App Store. A user installs a version of it into a project, under a release name. |
| **Stack template** | A `StackTemplate` object: parameters, tasks and outputs. It has a version, and once released it never changes. |
| **Stack** | What a user makes from a template. The platform installs its tasks in order. |
| **Task** | One step of a stack: a Helm task (an app of the App Store), a manifest task (Kubernetes objects) or a Git task (a path of a Git repository, by Argo CD). |
| **Output** | A value a task leaves for later tasks, or a stack shows its user, such as an address or a Secret's name. |
| **Project** | A Kubernetes namespace, in a **workspace** of the console. |
| **Shared gateway** | The Gateway `kubelb/kubelb`, by which web pages are reached from outside the cluster. |
| **Catalog** | This repository, and what it puts into the App Store of a cluster: the built-in apps and templates. |

## App or stack template?

The App Store installs a single chart already, so a template around one chart adds nothing.

| Make | When |
|---|---|
| An **app** | It is one chart. An app with a database that only it uses is one chart too: the database is a subchart, with a switch for one from outside. |
| A **stack template** | It installs two or more charts in order, and at least one passes a value that the next needs. |
| An **app for an operator** | It is an operator that several apps, templates or users share. A cluster takes one. |
| Both | The parts are of use alone, and together they are something people want ready-made. Make the apps first. |

Two things that follow from how each works:

- A template fixes its project and its release names, so **a cluster takes one stack of a template**. An app goes
  into any number of projects. What people need several of, such as a database, is an app.
- A template installs only apps **the App Store has**, by name and version. The apps come first.

## Two ways to deliver

| | In the catalog | In your own App Store |
|---|---|---|
| For | Something every site may want | Something for your company or customer |
| How | A change to this repository: a branch, or a pull request from a fork | The console: upload the chart as an app of your workspace, import the template |
| Who releases | The maintainers, with the next version of the catalog | The managers of your App Store and its stack templates |
| Reaches | Every cluster of the level you choose | The clusters you upload it to |
| The checks | `make check`, and review | The console's **Check** of a template. Run `make check` in a copy of this repository for the rest. |

Everything in these pages holds for both, with these differences in your own App Store:

- The annotations `catalog.petasus.io/...` do nothing there. The App Store's managers set
  **one per cluster** for an operator themselves, and nothing hides a template from a cluster that lacks what it needs:
  say so in its description.
- Nobody fills in `${ROUTE_DOMAIN}`, `${ROUTE_SCHEME}` and `${IMAGE_REGISTRY}`. Write the values, or make
  parameters of them.
- Nobody puts a site's mirror before the images. On a closed site, name the images at your own registry in
  `values.yaml`.
- An app's name must be one the App Store does not have. With two of one name, a stack that installs either
  stops (`AppAmbiguous`). Put your team's name before it, such as `acme-memos`.
- An imported template is always a draft. Open it, click **Check**, then **Release**.

## The rules

Each has a reason, which the other two pages give. **Test** means that `make test` fails without it. **Review**
means that a person looks for it, and for your own App Store that person is you.

### Every app

| # | Rule | Checked by |
|---|---|---|
| A1 | Every image is `registry`, `repository` and `tag` in the chart's own `values.yaml`, with a fixed version as the tag, never `latest` | Test, the tag by review |
| A2 | No chart of Bitnami's, at any depth, and no image of theirs | Test, the image by review |
| A3 | The license of everything it installs is read, allows this use, and is in `catalog.petasus.io/license` | Test that it is there, review of the rest |
| A4 | No password in `values.yaml`, and none the same everywhere: made at random at the first install, or taken from a Secret by its name | Review |
| A5 | An upgrade keeps passwords and data. Deleting the app keeps them too, and installing it again under the same name picks them up | Review |
| A6 | How to connect is in the ConfigMap `<release>-connection`, with the name of the Secret and never what is in it | Review |
| A7 | It runs under the Pod Security level `restricted`. If it cannot, its description or comments say which level it needs, and why | Review |
| A8 | Requests for CPU and memory and a limit for memory, small enough for a first try. A startup probe that allows a slow first start | Review |
| A9 | It starts without the Internet. If it cannot, or a part needs it, the comments of `values.yaml` say what, and how to give a mirror | Review |
| A10 | An operator has `catalog.petasus.io/single-instance: "true"`, and its CustomResourceDefinitions stay when it is deleted | Test for the first, review for the second |
| A11 | It works with its default values: a user can click **Install** and get something that runs. What has no sensible default fails with a message that says what to set | Test that it renders, review |
| A12 | A released version never changes. Any change is a new version | Review |
| A13 | Its summary and its description are in the console's five languages, in `catalog/descriptions/<chart>.yaml` | Test that it is there, review |

### Every stack template

| # | Rule | Checked by |
|---|---|---|
| S1 | Its object's name is `<spec.name>-<spec.version>`, and all its tasks are in one project, of the name `spec.name` | Test for the first, review |
| S2 | It names app versions that the catalog has | Test |
| S3 | A task takes what it needs from the outputs of the tasks before it, and depends on them. No address is written twice | Test that outputs exist, review |
| S4 | No password in a parameter or an output. A Secret goes by its name | Platform for outputs, review |
| S5 | It installs no operator that other templates could want too. It requires it (`crd:<name>`) | Review |
| S6 | On a cluster with a domain and HTTPS, the default of every parameter is enough | Test |
| S7 | Its summary and description, and the descriptions of its outputs and parameters, are in the console's five languages, as are the parameters' labels | Test for the first two, review for the rest |
| S8 | It has a guide in `docs/stacks/`, for the user who installs it | Review |
| S9 | It was installed, used, deleted and installed again on a real cluster | You, in the pull request |

## From an idea to a release

### 1. Look whether it is there

See [Helm apps](../apps.md) and [the stack templates](../stacks/README.md) for what the catalog has, and the [roadmap](../maintaining/roadmap.md) for
what it may get. "Not in the catalog" on the roadmap lists what was turned down, and why. For something new in
the catalog, open an issue first that says what it is, for whom, its license and its level.

### 2. Read the license

Do it before anything else, as it can end the work. Read the license of the software, of the chart if you take
one, and of each image. **An image may hold parts under other terms than the project itself**: the web page of a database, a
plugin, the client of a paid edition. Look for license files in the image, and at what its Dockerfile copies.

| License | What it means here |
|---|---|
| Apache-2.0, MIT, BSD, PostgreSQL, ISC | No obstacle |
| MPL-2.0, LGPL, GPL, AGPL-3.0 | Usable. Whoever gives copies has to say where the source is, which `release/docker-hub-images.yaml` does. A **chart** under AGPL or GPL is not taken into this repository, which is Apache-2.0: write a chart of our own. |
| SSPL, BSL, Elastic License, "Sustainable Use", "Community License" and other source-available ones | Ask the maintainers first. Many forbid offering the software as a service, which a provider of clusters may be doing. |
| Free for some number of users, or with a logo that has to stay | Usable, and the condition goes into `catalog.petasus.io/license` and the guide |
| No license to be found | Not usable |

This is how the maintainers read them, and not legal advice.

### 3. Choose where the chart comes from

In this order:

1. **The project's own chart**, vendored as a subchart of a small one of ours, which sets its values. Take it when
   it is kept up, its images can be moved to a mirror, and it needs few patches.
2. **The project's operator**, when clustering, failover or upgrades matter, with a small chart of ours that makes
   an instance.
3. **A chart of our own**, when there is no such chart, or it is deprecated, brings Bitnami's, has a license this
   repository cannot take, or would need more patches than a new chart has lines. For one server with one volume it is
   about 150 lines, and the [example](helm-apps.md#an-example-to-copy) is most of them.

Look at what the published chart makes, not at its README: `helm template` it, and read the objects.

### 4. Set up

You need Go (the version in `go.mod`), Helm, `kubectl`, `git`, and a cluster to try things on. For that,
[kind](https://kind.sigs.k8s.io) on a laptop is enough for most apps:

```sh
git clone https://github.com/petasus-ai/kaas-catalog && cd kaas-catalog
kind create cluster --name catalog --kubeconfig /tmp/catalog.kubeconfig
export KUBECONFIG=/tmp/catalog.kubeconfig
# The routes of stack templates are objects of the Gateway API.
kubectl apply --server-side -f https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.4.0/standard-install.yaml
```

What such a cluster does not show: the console's rights and checks, routes that lead anywhere, GPUs, several nodes,
and whether network policies hold.

### 5. Make the app

Follow [Making a Helm app](helm-apps.md). It is done when it passes
[its own test on a cluster](helm-apps.md#try-it).

### 6. Make the template

Follow [Making a stack template](stack-templates.md), if there is to be one.

### 7. Put it into the catalog

For each **app** `<chart>`:

| File | What |
|---|---|
| `charts/<chart>/` | The chart |
| `hack/vendor/charts/<chart>.yaml` | For a chart of others in it: version, address, digest, what to take out, patches |
| `catalog/levels.yaml` | One line: the least level that gets it |
| `catalog/import-config.yaml` | One line: its category in the App Store |
| `catalog/descriptions/<chart>.yaml` | Its summary and its description in the console's five languages |
| `catalog/icons/apps/<chart>.webp` | Its logo |
| `release/docker-hub-images.yaml` | One entry for each image of Docker Hub, with its license |
| `NOTICE` | One entry for a chart of others: name, version, address, copyright, license, what was changed. One too for a file adapted from the software's own |
| `charts/<chart>/LICENSE.<subchart>` | The text of the license of a chart of others that has none in it, where the license asks for it, as MIT does |

For each **template**:

| File | What |
|---|---|
| `catalog/templates/<name>-<version>.yaml` | The template |
| `catalog/levels.yaml` | One line. Never below the level of an app it installs |
| `catalog/icons/templates/<name>.svg` | Its drawing |
| `docs/stacks/<name>.md` | Its guide |
| `docs/stacks/README.md` | A line in the table of templates, with its guide, its apps and their versions |

Then let the tools write the rest, in this order, and commit what they write:

```sh
make icons     # the icons, into the charts and templates
make images    # release/catalog-images.yaml and image-digests.yaml, and the images a site mirrors
make apps      # docs/apps.md
make check     # every check
```

Which level: `minimal` is for small or closed sites, `standard` for what many clusters want, `full` for the rest.
A chart that a template installs is at the level of that template or below.

### 8. Ask for review

A pull request, or a branch, says:

- what it is, for whom, and at which level;
- the license of each part;
- what you ran on a cluster, with the result: installed, used, upgraded, deleted, installed again;
- what you could not try, such as GPUs or a closed site;
- anything that breaks a rule above, and why.

Images of Docker Hub are copied to `quay.io/petasus-ai/catalog` when the branch is pushed to this repository. From
a fork they are not, so until a maintainer pushes your branch, a cluster cannot pull them there. To try your app,
give it Docker Hub's name: `--set image.registry=docker.io --set image.repository=<repository>`.

## When a check fails

`make check` runs `go vet`, the tests of `test/catalog`, those of `test/integration` against a real API server, and
compares the image list. The messages you are most likely to see:

| Message | What to do |
|---|---|
| `does not name its registry` | The image is `library/x` or `x`. Name it in full: `docker.io/library/x`. |
| `... with the prefix, want ...` | An image does not come from the chart's own `values.yaml`. Set a subchart's image there, or list the value's path in `catalog.petasus.io/image-paths`. |
| `is not in release/docker-hub-images.yaml` | Read the image's license, and add it. |
| `has copy: true` | The chart names the image at `docker.io`. Name it at `quay.io/petasus-ai/catalog/<repository>`. |
| `is off by default: give its tag` | The image is in the values, and nothing by default uses it. Add its tag to `tags` of its entry. |
| `the package holds Bitnami's` | Take the subchart out with `drop` in the vendor list. |
| `has N custom resource definitions, and no annotation` | Add `catalog.petasus.io/single-instance: "true"`. |
| `over a Secret's 1024` | Helm keeps a release in one Secret of 1 MiB. Take files out with `remove`, or descriptions with `trim`. |
| `neither its chart nor its en is the description of the chart` | The `description` of `Chart.yaml` has changed. Put it in `en` of `catalog/descriptions/<chart>.yaml`, take the line `chart` out, and translate what changed. |
| `is not in <language>` | A text that users read lacks a language: see [The languages of the catalog](../localization/README.md). |
| `the glossary has ...` | The text has a form that [the glossary](../localization/glossary.md#never) rules out. |
| `has no level`, `has no category` | Add the line to `catalog/levels.yaml` or `catalog/import-config.yaml`. |
| `does not have its icon`, `docs/apps.md is not the charts'`, `is not the charts' images`, `has no digest` | Run `make icons`, `make apps` or `make images`. |
| `the task makes no ConfigMap ...` | An output names an object the task's chart does not make under that release name. |
| `the route ... sends to ..., which no task makes` | The Service's name or port in the `HTTPRoute` is wrong. See the chart's objects with `helm template`. |
| `is at version ... in charts/, not ...` | The template names another version than the chart has now. A new chart version needs a new template version. |

## Change something that is released

A cluster keeps each version it has, so a mistake is never corrected in place.

1. Change the chart, and raise `version` in its `Chart.yaml`: the last number for a fix or a new image, the middle one
   for a new value, the first one when an upgrade needs something of the user.
2. Raise the version of **every** template that installs it: rename the file, and change `metadata.name`,
   `spec.version` and the task's `version`. `grep -l "app: <chart>$" catalog/templates/*` finds them. A template
   changed for another reason gets a new version too.
3. A chart that others have as a subchart (`local:` in `hack/vendor/charts`) is copied again with
   `go run ./hack/vendor <chart>`, and those charts get new versions as well.
4. Install the old version on a cluster, put data in, upgrade to the new one, and look that the data and the
   passwords are the same.
5. Run the tools of [step 7](#7-put-it-into-the-catalog), and change the versions in `docs/stacks/README.md`, the guide and
   the roadmap.

## Before you ask for review

- [ ] `make check` passes, and what the `make` tools wrote is in the commit
- [ ] Installed with the default values alone, and it became ready within 15 minutes
- [ ] Installed in a project with the Pod Security level `restricted`, or the level it needs is documented
- [ ] Signed in or connected with what the Secret says, and did the one thing the app is for
- [ ] Upgraded with a changed value: the passwords and the data are the same
- [ ] Deleted: the volumes and Secrets stayed, and nothing else did
- [ ] Installed again under the same name: the data is there, and the old password works
- [ ] No image from a registry that is not in `release/catalog-images.yaml` (`kubectl get pods -o yaml | grep image:`)
- [ ] The licenses of the software, the chart and every image are read and written down
- [ ] For a template: the guide is followed from its first line to its last, by someone who did not write it
