# Making a Helm App

How to write the chart of an app for the App Store. Read [Making apps and stacks](README.md) first: it says
when an app is the right thing to make, the rules by number (A1 to A12), and the way to a release.

Contents: [the files](#the-files) · [Chart.yaml](#chartyaml) · [values.yaml](#valuesyaml) · [images](#images) ·
[passwords](#passwords-and-keys) · [how to connect](#how-to-connect-the-connection-configmap) · [data](#data) ·
[pods](#pods) · [when it is ready](#when-the-platform-calls-it-ready) · [rights and hooks](#whose-rights-and-hooks) ·
[a chart of others](#wrapping-a-chart-of-others) · [operators](#operators) · [GPUs](#gpus) ·
[no Internet](#a-cluster-without-the-internet) · [icon](#the-icon) · [an example](#an-example-to-copy) ·
[try it](#try-it) · [mistakes](#mistakes-others-made)

## The files

```
charts/<chart>/
  Chart.yaml               the name, the versions, the license, the description people read
  values.yaml              every setting, each with a comment; the console shows this file at the install
  templates/_helpers.tpl   labels
  templates/<chart>.yaml   the objects
  charts/<subchart>/       a chart of others or a copy of one of ours, unpacked; hack/vendor writes it
  files/                   scripts and configuration, read with .Files.Get
```

The folder has the chart's name. The name is the app's name in the App Store, by which stack templates find it,
so it is plain and stays: `valkey`, `qdrant`, `milvus-operator`. For what an operator runs, and for the
same thing on several servers, `<thing>-cluster`.

The chart passes `helm lint` without a warning.

## Chart.yaml

| Field | What to write |
|---|---|
| `apiVersion`, `type` | `v2`, `application` |
| `name` | The folder's name |
| `description` | What it is, in English, in the first sentence: `docs/apps.md` takes that one. Then what a user has to know before the install: what it needs, where the password is, what stays when it is deleted. The App Store shows it. |
| `version` | The catalog's own version of the chart, in SemVer, from `1.0.0`. Not the software's. |
| `appVersion` | The software's version, in quotes |
| `kubeVersion` | `">=1.30.0-0"`, or later if it needs that. With `-0`, or a provider's version such as `1.32.1-gke.1` is refused. |
| `home` | The software's own page |
| `sources` | `https://github.com/petasus-ai/kaas-catalog` first, which marks a chart as ours, then the software's source |
| `keywords`, `maintainers` | For the search; as in the example |
| `icon` | One line, `icon: ""`. `make icons` fills it in. |
| `dependencies` | The subcharts, by name and version. No `repository`: they come from `charts/`. |

**The description in the other languages** is not in the chart: see
[the description in five languages](#the-description-in-five-languages).

The annotations:

| Annotation | For |
|---|---|
| `catalog.petasus.io/license` | Required. The licenses of all it installs, by SPDX name, with any condition on the use |
| `catalog.petasus.io/single-instance: "true"` | A cluster takes one. The App Store then refuses a second release and says where the first is. For an operator, and whatever has cluster-wide objects with fixed names |
| `catalog.petasus.io/requires: gpu` | Nothing in it runs without a GPU. Only sites with GPUs get it. A chart may require nothing else. |
| `catalog.petasus.io/ready-timeout` | How long a start may take, such as `4h`, where 15 minutes are too short, as for a model that is downloaded and loaded: see [When a release is ready](#when-the-platform-calls-it-ready) |
| `catalog.petasus.io/badge` | Up to four letters on the icon, where apps share a logo: `OP` for an operator, `HA` for a cluster |
| `artifacthub.io/containsSecurityUpdates: "true"` | This version fixes a security problem of the version before it. The health check of the model service and its update then say so. Write it only where the release notes of the program say so, and take it out with the next version. |
| `catalog.petasus.io/image-paths` | See [images](#images) |
| `catalog.petasus.io/not-images` | What looks like an image in the chart's objects and is none |

## values.yaml

It is a page of the console: a user who installs the app reads and edits it, with its comments. So write it for that
user.

- **Each value has a comment** that says what it does, what happens when it changes later, and when to change it. A
  value that counts at the first install only says so.
- **Few values.** Those a user has a reason to change. Not every field of the software: give `extraEnv`, or a map that
  goes into the configuration file, for the rest.
- **The defaults install** something that runs, on a small cluster, without the Internet where that is possible.
- **The same names everywhere**, so that who knows one app knows the next:

| Value | Holds |
|---|---|
| `image`, `imagePullSecrets` | See [images](#images) |
| `url` | The address people open, with `http://` or `https://`, without a slash at the end |
| `database: {host, port, name, username, passwordSecret: {name, key}}` | A database from outside. An app that brings its own calls this `externalDatabase` or `database`, and has `postgresql.enabled`. |
| `cache: {host, port, passwordSecret: {name, key}}` | A Valkey or Redis from outside |
| `s3: {endpoint, region, bucket, secret}` | A bucket; the Secret has the keys `accessKey` and `secretKey` |
| `admin: {username, email}` | The first administrator, without a password |
| `persistence: {size, storageClass}` | The volume. An empty `storageClass` is the cluster's default |
| `resources`, `nodeSelector`, `tolerations` | As a pod has them |
| `extraEnv` | More variables, as a container has them |

**Values come as strings from a stack.** A stack's task may pass `"5432"` where you think of a number, as outputs are
strings. Write templates that take both: `{{ .Values.database.port | quote }}` in a variable, `{{ int .Values.x }}`
where a number is needed. If you have a `values.schema.json`, let it take both too.

**Fail early.** What cannot work should not install. Say what to set:

```yaml
{{- if and .Values.database.host (not .Values.database.passwordSecret.name) }}
{{- fail "database.passwordSecret.name is needed with database.host: the Secret that holds the password" }}
{{- end }}
```

## Images

Write each image as a map in the chart's own `values.yaml`, and put the three together in the template:

```yaml
image:
  registry: ghcr.io
  repository: usememos/memos
  tag: 26.11.3
  pullPolicy: IfNotPresent
```

```yaml
image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
```

Why: a closed site keeps copies of the images in its own registry, and the catalog's import puts that registry before
each `registry` in this file when it puts the chart in the App Store. An image it does not find is pulled from the
Internet, and fails there.

- **The tag** is a fixed version, never `latest` or `26`. The most exact one there is.
- **The platforms**: `linux/amd64`, and `linux/arm64` where there is one. `docker buildx imagetools inspect <image>`
  lists them. Say it in the description if one is missing. Look before you write the chart: an image for `linux/amd64`
  alone does not run on an arm64 test cluster, as on a Mac.
- **The official image**, or the software's own. Not Bitnami's, and not a stranger's. If the makers have it at a registry other than
  Docker Hub, such as ghcr.io, quay.io or public.ecr.aws, take that: it needs no copy. Pull it once to see, as some of those
  addresses only lead to Docker Hub.
- **An image of Docker Hub** is named at the catalog's copy, `quay.io/petasus-ai/catalog/<repository>`, as Docker Hub limits
  pulls. `docker.io/library/nginx:1.30` is `quay.io/petasus-ai/catalog/library/nginx:1.30`. It needs an entry in
  `release/docker-hub-images.yaml`: the license, the source's address, and `copy: true` when the license lets the catalog
  give copies to others. When it does not, `copy: false` with `why`, and the chart names it at `docker.io`.
- **An image that is off by default** is in `values.yaml` in the same form. Its tag goes into `tags` of that entry too.

**In a chart of others**, set its images in your `values.yaml`, under the subchart's name. If it takes `registry` and
`repository` apart, that is all. If it takes the image in another form, list the path of each such value:

```yaml
annotations:
  catalog.petasus.io/image-paths: |
    trino/image/repository
    cloudnative-pg/config/data/POSTGRES_IMAGE_NAME
```

Each named value has to begin with a registry's host: `quay.io/petasus-ai/catalog/trinodb/trino`. The name of an
image that an operator is told to start, in a variable or a ConfigMap, counts as well. If the chart has an image written
into its templates, a [patch](#wrapping-a-chart-of-others) makes a value of it.

**`make images` finds an image only by its whole name**, `<registry>/<repository>:<tag>`, in what the chart makes with its
defaults. An operator that gets the name in one variable and the tag in another hides it, and no check tells. Then write the
whole names into the ConfigMap `<release>-connection` as well, as `charts/jupyterhub` does, or into an annotation. The same
goes for an image that is off by default and not from Docker Hub, such as one for GPUs. After `make images`, compare `release/catalog-images.yaml` with the pods that
really ran.

## Passwords and keys

No password is in `values.yaml`, not even as an example: values are shown in the console, kept with the release, and
exported to Git. The chart makes each password at the first install, and keeps it for good:

```yaml
{{- $password := randAlphaNum 32 }}
{{- with lookup "v1" "Secret" .Release.Namespace .Release.Name }}
{{- with .data }}
{{- with index . "password" }}
{{- $password = b64dec . }}
{{- end }}
{{- end }}
{{- end }}
apiVersion: v1
kind: Secret
type: Opaque
metadata:
  name: {{ .Release.Name }}
  namespace: {{ .Release.Namespace }}
  annotations:
    helm.sh/resource-policy: keep
stringData:
  password: {{ $password | quote }}
```

- `lookup` finds the Secret at every upgrade, so the password stays. Without it, each upgrade makes a new one, and the
  database, which has the old one, refuses the application.
- `helm.sh/resource-policy: keep` leaves the Secret when the app is deleted, beside the volume it belongs to.
- `lookup` finds nothing in `helm template`, so the password is another one at each render. That is right.
- Letters and digits only (`randAlphaNum`): a password with `/` or `@` breaks an address it is put into.
- **Some keys have a form**, such as 32 bytes in base64 or a Fernet key. Read what the software takes, and look at the log
  after a first use: some take any text, and then store nothing or encrypt nothing, without an error.
- **Every key that data depends on** gets the same: the key an application encrypts with, the one it signs sessions with.
  Look for a default that is "the same for all" in the software's configuration.
- **A password from outside** is taken by the Secret's name and key: `passwordSecret: {name: "", key: password}`. The
  template never reads what is in it, but gives it to the container with `secretKeyRef`, or mounts it.
- When the software can only read a password from a configuration file, write the file in an init container from a
  variable, or use the file's own way to read variables. Do not put the password into a ConfigMap.
- **The first administrator** is made by the chart, with a password in the Secret `<release>-admin`. If the software lets the
  first visitor make that account, the description says so: whoever comes first has it.

Do not turn off sign-in to make things simple. For software that has none:

- **Programs call it**: put nginx before it in the same pod, which asks for a key from the Secret, and let the software itself listen on
  `127.0.0.1` alone. `charts/chromadb` is a model.
- **A helper that only this app uses**, such as a queue without a password: run it in the app's pod, on `127.0.0.1`.
- **People open its page**: say in the description that it has no sign-in, keep other projects out with a NetworkPolicy, and give it no
  route.

## How to connect: the connection ConfigMap

Each app that others may use makes a ConfigMap `<release>-connection`. A stack's next task reads its outputs from there,
as an output may not read a Secret. People read it too.

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ .Release.Name }}-connection
  namespace: {{ .Release.Namespace }}
data:
  host: {{ printf "%s.%s.svc" .Release.Name .Release.Namespace | quote }}
  port: "5432"
  database: {{ .Values.auth.database | quote }}
  username: {{ .Values.auth.username | quote }}
  passwordSecret: {{ .Release.Name | quote }}
```

Take these keys, so that one app can stand in for another:

| Kind of app | Keys |
|---|---|
| A database | `host`, `port`, `database`, `username`, `passwordSecret` (its key: `password`); `readOnlyHost` where there are replicas |
| A cache | `host`, `port`, `passwordSecret` |
| S3 storage | `host`, `port`, `endpoint`, `region`, `accessKeySecret` (its keys: `accessKey`, `secretKey`) |
| A web app or an API | `host`, `port`, `url`; with a key for programs, `apiKeySecret` (its key: `api-key`) |
| An API of language models | `baseURL`, with `/v1`; `model`; `apiKeySecret` (its key: `api-key`) |
| With an administrator | `adminSecret` (its keys: `username`, `password`) |

Every value is a string, and none is empty. The host is `<service>.<project>.svc`, which works from every project
and with any cluster domain. nginx is an exception: it asks the DNS for a name just as it is written, so give it the whole one,
`<service>.<project>.svc.cluster.local`, with the domain as a value. Once released, a key keeps its name and meaning.

## Data

- **One server with one volume** is a StatefulSet with a `volumeClaimTemplates`. Its claim stays when the app is deleted, and is
  found again by the next install of that name. If it has to be a Deployment, the claim is an object of the chart with
  `helm.sh/resource-policy: keep`, and the strategy is `Recreate`, as two pods cannot have the volume.
- **A claim template cannot change.** An upgrade with another `persistence.size` would be refused by Kubernetes. Read the size
  back with `lookup`, as the [example](#an-example-to-copy) does, and say in the comment how to grow the claim.
- **What stays is said**: in the chart's description, for the user who deletes it.
- **A database of its own**, for an app that needs one: a copy of the catalog's `postgresql`, `mariadb` or `valkey` as a
  subchart (`local: postgresql` in the vendor list), with `enabled`, a `nameSuffix` such as `-db`, and the values for one
  from outside. `charts/openproject` is a model. Do not use a dependency's `alias`: the catalog's checks and its import do not know it,
  and miss that subchart's images.
- **Files that must outlive the pod** go to the volume or to S3. Start the app, use it, delete the pod, and look what is
  missing.

## Pods

| Field | Value | Why |
|---|---|---|
| Pod `securityContext` | `runAsNonRoot: true`, `runAsUser` and `runAsGroup` by number, `fsGroup` for the volume, `seccompProfile: {type: RuntimeDefault}` | The Pod Security level `restricted`, which a project may have |
| Container `securityContext` | `allowPrivilegeEscalation: false`, `capabilities: {drop: [ALL]}`, and `readOnlyRootFilesystem: true` with an `emptyDir` on `/tmp` where it works | The same |
| `automountServiceAccountToken` | `false`, unless it talks to the Kubernetes API. Then a ServiceAccount with a Role of just what it needs | A broken application should not have the cluster |
| `enableServiceLinks` | `false` | Kubernetes adds variables such as `MEMOS_PORT=tcp://...` for each Service, which some software takes for its own settings |
| `resources` | Requests as small as it runs with when idle; a memory limit it does not reach in normal use; no CPU limit | People try things on small clusters |
| `startupProbe` | `periodSeconds` times `failureThreshold` is the longest first start, migrations included, 5 minutes or more | Without it, the liveness probe kills a slow first start, for ever |
| `readinessProbe`, `livenessProbe` | An address that needs no sign-in. Liveness does not ask the database: else all restart when that is away | |
| `replicas` | 1, unless the software really shares its work | Two of what was made for one damage data |

An image that starts as root to change the owner of its files, and then gives root up, usually also runs as the later user from
the start: look at its start script for the number. A user that the image does not know has no home, and `git` and many other
tools then fail when they write there: set `HOME` to a folder of a volume or an `emptyDir`.

An image that needs root for good is a reason to look for another. If there is none, take the lowest Pod Security level that it runs with
(`baseline` before `privileged`), and say in the description which level its project needs, and why. The same goes for what has
to reach the node itself, such as storage drivers.

Ports below 1024 need root. Set the software to a higher one, and let the Service have 80.

Do not name an `Ingress`, a `NodePort` or a `LoadBalancer`: the Service is a `ClusterIP`. Who installs the app adds a route
in the console, and a stack template brings its own. The description says which Service and port the route goes to. If the
software has to know its address, that is the value `url`.

A port that is not HTTP and has to be reached from outside, such as the video of a meeting, cannot use such a route. Give its Service
the value `service.type`, with `ClusterIP` as the default, and say in the description what does not work until it is set.

A **NetworkPolicy** is for an app without sign-in, or one that runs the code of its users. Let in the app's own project, and say
so in the description. Remember that a cluster's network may not enforce it.

## When the platform calls it ready

The console installs with Helm, without waiting (`--wait` is off), and then judges the release's objects itself. A stack's
next task starts when all are ready:

| Object | Ready when |
|---|---|
| Deployment, StatefulSet, DaemonSet | All its pods run the new version and are ready |
| Job | It is complete. A Job that failed makes the release fail. |
| PersistentVolumeClaim | It is bound, or waits for its first pod |
| Service of type `LoadBalancer` | It has an address |
| A custom resource | Its condition `Ready` is true, or else `Succeeded`. **With neither condition, at once** |
| Everything else | At once |

What follows from it:

- **15 minutes** after the install, a release that is not ready is called failed. It recovers by itself when it becomes ready, but
  the user has seen an error. A chart that takes longer says so with `catalog.petasus.io/ready-timeout`, up to `12h`, and is then shown as
  progressing for that time while its pods start. Pods that wait for a GPU, cannot pull their image or have started again more than twice
  are called failed after 15 minutes all the same. A chart with such a chart in it need not say it again. An older platform does not read
  it.
- **A custom resource whose operator writes no `Ready`** counts as ready before anything runs. Add a Job to the chart that waits
  until it is, or a stack's next task comes too early. The same goes for one that the operator has not looked at yet.
- **A Deployment fails for good** when it makes no progress for `progressDeadlineSeconds`, 10 minutes by default. Raise that
  for a slow start.

## Whose rights, and hooks

An app is installed with the rights of the user who installs it: the platform checks each object the chart makes, and each
`lookup`, against what that user may do. A chart with objects in its project alone needs the role `admin` of the project. One
with a ClusterRole, a CustomResourceDefinition or a webhook needs `cluster-admin`. Keep an app that is no operator free of
those, so that people without that role can install it.

Some objects are refused in any chart: stacks, Argo CD's, `CertificateSigningRequest`, and those with the labels
`iam.kubesphere.io/...` that only the console writes.

About Helm's hooks:

- **`post-install` does not mean "after it is ready"**, as the install does not wait. Such a Job starts right after the objects are made,
  and has to wait for the server itself.
- A **`pre-install`** hook runs before the chart's Secrets and ConfigMaps are there, and before a database in the same chart. A published
  chart that makes its tables in such a hook cannot have one: patch the hook, or write a chart of your own.
- A hook's Job is no object of the release: it is not judged, and not deleted with it. Give it a
  `helm.sh/hook-delete-policy`.
- So prefer an init container, which waits and prepares, or a plain Job with a name that has a hash of what it does, as a Job cannot
  change.

## Wrapping a chart of others

The chart is ours, with the published one as a subchart, unpacked in `charts/<chart>/charts`. Nothing is downloaded at a
build. The list `hack/vendor/charts/<chart>.yaml` says where it comes from:

```yaml
# Qdrant's own chart. The digest is of the package the chart index names:
# https://qdrant.github.io/qdrant-helm/index.yaml.
# renovate: registryUrl=https://qdrant.github.io/qdrant-helm
- name: qdrant
  version: 1.21.0
  url: https://github.com/qdrant/qdrant-helm/releases/download/qdrant-1.21.0/qdrant-1.21.0.tgz
  sha256: 9094d2b544dc3a84b927980eb004d14deb5800d7fdd8f482593396cd11da6aba
  remove: [CHANGELOG.md, templates/tests]
```

| Field | For |
|---|---|
| `name`, `version` | As its `Chart.yaml` has them, which may differ from the chart index: `1.24.2`, not `v1.24.2` |
| `url` | The package: `https://`, or `oci://` without the version |
| `sha256` | `go run ./hack/vendor -digest <url> [version]` prints it |
| `drop` | Subcharts to take out: Bitnami's, and what the catalog has as an app |
| `remove` | Files to take out: tests, examples, long READMEs, dashboards |
| `trim` | Files whose `description` fields go: large CustomResourceDefinitions |
| `patches` | Changes to it, as files for `git apply` beside the list. Each begins with why it is needed |
| `local` | Instead of all that, a chart of the catalog's own to copy |

`go run ./hack/vendor <chart>` writes the subchart. Never edit it by hand: the next run takes that away. Then your chart has:

1. `Chart.yaml`, with the subchart in `dependencies`, by the same name and version;
2. `values.yaml`, with the settings under the subchart's name: the images, one replica, the volume, resources, the security
   contexts, telemetry off, and what the rules ask for;
3. `templates/`, with what the published chart lacks: the Secret that keeps its password, and the ConfigMap
   `<release>-connection`;
4. an entry in `NOTICE`, and the text of the license in `LICENSE.<subchart>` where the published chart has none and its license
   asks for it, as MIT does.

What to look for in the published chart, by reading what `helm template` prints:

- a password in a Secret that is made again at every upgrade. Give it the name of your Secret (`existingSecret`);
- names that are the same in every release, which break the second one in a project. Patch them;
- ClusterRoles that are not needed;
- images in the templates, init containers and tests;
- volumes that go when the app is deleted: add the annotation `helm.sh/resource-policy: keep`;
- helpers with names such as `labels`: all templates of a release share one space of names, so call yours
  `catalog-<chart>.labels`;
- **defaults that come back.** Your values are laid over the subchart's, so leaving a key out does not remove it. `null` in your
  `values.yaml` removes it with the Helm library that this repository's checks use, version 3, and does not with the command `helm` of
  version 4. Do not rely on it: set another value, such as an empty list, or patch the subchart;
- a value with `{{ }}` in it, such as the name of your Secret: it works only where the subchart passes it to `tpl`;
- what `NOTES.txt` does: some hold the checks that refuse a wrong setting;
- what `remove` took out. Files that a template reads with `.Files` go without an error. Compare the kinds before and after:
  `helm template ... | grep '^kind:' | sort | uniq -c`;
- subcharts of subcharts: `drop` reaches the first level alone, and does not tell when it finds no such name. For the next level, use
  `remove`;
- subcharts that your values turn off: the catalog's checks read them all the same, so name their images too, or `drop` them.

## Operators

An operator is an app of its own, and what it runs another: `mariadb-operator` and `mariadb-cluster`.

**The operator:**

- `catalog.petasus.io/single-instance: "true"`. It watches every project.
- **Its CustomResourceDefinitions stay** when the app is deleted. If they went, Kubernetes would delete every object of their kinds
  in the whole cluster, databases among them. In `templates/` they need `helm.sh/resource-policy: keep`, by a value or a patch. In a
  chart's `crds/` folder Helm keeps them by itself, and never upgrades them either: say so in the comments, as
  `charts/strimzi-kafka-operator/values.yaml` does. Prefer `templates/`.
- **No cert-manager needed**: a cluster may have none. Many operators can make the certificate of their webhook themselves. Else
  make it in a template with `genSelfSignedCert`, read back with `lookup`, for ten years, as
  `charts/cloudnative-pg/templates/plugin-certificates.yaml` does. Or turn the webhook off, if it only checks.
- The images it starts are images of the chart: set them in `values.yaml`, with their registries. An operator that takes them from its
  custom resource alone needs a second chart that makes this resource, as `knative-serving` is for `knative-operator`.
- Its description says: one per cluster, in a project of its own, what happens to what it runs when it is deleted, and to install it
  again under the same name in the same project. Helm takes the kept objects back only then.
- If it can, `rbac.authorization.k8s.io/aggregate-to-edit` on its ClusterRoles, so that people who may edit a project can make its
  resources there.

**What it runs:**

- The chart makes the custom resource, the Secret and the ConfigMap `<release>-connection`, and names every image in the resource.
- It says in its description which app has to be there first. Without the CustomResourceDefinition the install fails.
- When deleting the custom resource deletes its volumes, the resource stays too (`keep`), with a value `keepOnDelete`, as
  `charts/postgresql-cluster` does. The description says how to delete it for good.
- Give the operator time at a delete: an app that is deleted together with its operator may never end, as nobody is left to
  take off the finalizer. The same goes for objects that people made themselves: say what to delete first.

## GPUs

- `catalog.petasus.io/requires: gpu` when nothing in it runs without one, and also when its image is so large that a site without
  GPUs should not have to mirror it.
- A cluster gives GPUs in one of two ways: by Dynamic Resource Allocation, with a `ResourceClaimTemplate` of a
  device class such as `gpu.nvidia.com`, or as the extended resource `nvidia.com/gpu`. Take both, with the values `gpu.count`,
  `gpu.deviceClass` and `gpu.resourceName`, as `charts/vllm` does.
- The first start pulls 10 GB and loads a model. Set the startup probe and `progressDeadlineSeconds` for that, and a volume for
  the model.
- `/dev/shm` is 64 MiB unless you mount an `emptyDir` of `medium: Memory` there. PyTorch needs more.
- Without a GPU to try it on, say so in the pull request.

## A cluster without the Internet

Look for what the software fetches, and turn it off or make a value of it:

- reports of its use ("telemetry"), looks for a new version, news on the first page;
- plugins, models, language files, vulnerability lists at the first start;
- fonts and scripts that its pages take from other sites: open the page with the browser's network tab;
- packages that a user installs later. Give a value for a mirror of pypi.org or npm, and say so.

To test: run it in a project with a NetworkPolicy that lets traffic out to the cluster alone, on a network that enforces
it, or with `docker run --network none`. A start that hangs for minutes is often a request that waits for its time to run out.

## The icon

`catalog/icons/apps/<chart>.webp`: the project's own logo on a transparent square of 176 by 176, at most 12 KB. Also `.svg` or
`.png`. No frame: the console draws it, in the color of the app's category. Take it from the project, the CNCF's artwork, or a
collection whose license allows it, such as [Dashboard Icons](https://github.com/homarr-labs/dashboard-icons):

```sh
cwebp -resize 176 176 logo.png -o catalog/icons/apps/<chart>.webp
make icons
```

The category is a line of `catalog/import-config.yaml`: `AI/ML`, `Big Data`, `CI/CD`, `CMS`, `Collaboration`,
`Database & Cache`, `Message Queueing`, `Monitoring & Logging`, `Platform`, `Security`, `Storage` or `Web Server`.
`AI Models` has only the apps that `make models` makes, one language model each. An app that runs, trains or uses models
is in `AI/ML`.

## The description in five languages

`catalog/descriptions/<chart>.yaml` has a summary of one line and the description of `Chart.yaml`, each in the languages of the console:

```yaml
summary:
  en: Keeps short notes in Markdown, for one person or a team.
  ko: ...
  zh: ...
  tc: ...
  ja: ...
en: |-
  Memos is a web app for short notes in Markdown, for one person or a team. ...

  The data is kept when the app is deleted. ...
ko: ...
zh: ...
tc: ...
ja: ...
```

- `summary` is for the app's card and the head of its page. The page shows the description below it, in one paragraph or two.
- `en` is what the App Store shows in English. It is the `description` of the chart's `Chart.yaml`, word for word, but for the paragraphs. To word it better without a new version of
  the chart, change `en` and keep the chart's own text in a line `chart:` above it. The next version of the chart takes the text of `en`, and the
  line goes. A test fails when neither is the chart's: the translations are then of another text.
- Each says what the English says, all of it, in the terms of the glossaries: see [The languages of the catalog](../localization/README.md). Names of
  products, Secrets and values stay.
- It is no part of the chart, so a better translation needs no new version. The apps that a cluster has get it with the next
  import, but for an app whose description someone changed in the App Store.
- A model has no such file: its descriptions are in its [model file](models.md).

## An example to copy

Memos, a web app with one volume, that keeps its data in SQLite or in a PostgreSQL from outside. The whole chart is four files.

`charts/memos/Chart.yaml`:

```yaml
apiVersion: v2
name: memos
description: >-
  Memos is a web app for short notes in Markdown, for one person or a team. It stores its data in SQLite
  on its volume, or in a PostgreSQL database that you set in the values. The first visitor creates the
  administrator account. The data is kept when the app is deleted. To use it again, reinstall the app
  with the same name in the same project. The ConfigMap <release>-connection provides the connection
  details for the next task of a stack.
type: application
# The catalog's own version of the chart; Memos's is appVersion. A change, of the chart or the image, is
# a new version: a released stack template names this one for good.
version: 1.0.0
appVersion: "26.11.3"
kubeVersion: ">=1.30.0-0"
home: https://usememos.com
sources:
- https://github.com/petasus-ai/kaas-catalog
- https://github.com/usememos/memos
keywords:
- memos
- notes
annotations:
  # The licenses of what it installs, for docs/apps.md.
  catalog.petasus.io/license: "MIT"
maintainers:
- name: Petasus
  url: https://github.com/petasus-ai/kaas-catalog
# Memos's logo, from catalog/icons (make icons).
icon: ""
```

`charts/memos/values.yaml`:

```yaml
# Memos of the Petasus KaaS App Catalog.

# The official image. A site that mirrors the catalog's images has its mirror put before the registry
# when the catalog puts the chart in the App Store.
image:
  registry: ghcr.io
  repository: usememos/memos
  tag: 26.11.3
  pullPolicy: IfNotPresent
imagePullSecrets: []

# The address people open, such as https://memos.example.com, without a slash at the end. Memos puts it
# into the links it gives out. Empty: links have the address of the request.
url: ""

# A PostgreSQL database for the notes and the accounts. Without a host they are in SQLite, on the volume.
# Set it at the install: Memos does not move the notes from one to the other.
database:
  host: ""
  port: 5432
  name: memos
  username: memos
  # The Secret, in the release's project, that holds the password. The password goes into an address, so
  # it may have letters, digits, - and _ alone, as those that the catalog's databases make.
  passwordSecret:
    name: ""
    key: password

# The volume, kept when the app is deleted: the files people upload, and the SQLite database.
persistence:
  size: 5Gi
  # Empty: the cluster's default storage class.
  storageClass: ""

resources:
  requests:
    cpu: 20m
    memory: 64Mi
  limits:
    memory: 512Mi

nodeSelector: {}
tolerations: []
```

`charts/memos/templates/_helpers.tpl`:

```yaml
{{- define "memos.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "memos.selectorLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "memos.selectorLabels" -}}
app.kubernetes.io/name: {{ .Chart.Name }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end }}
```

`charts/memos/templates/memos.yaml`:

```yaml
{{- /*
Memos, one replica. Its volume is the StatefulSet's claim data-<release>-0, which stays when the release
goes. A StatefulSet's claim template cannot change, so an upgrade keeps the size the StatefulSet has,
whatever persistence.size says: a larger volume is the claim's to grow, where its storage class allows it
(kubectl edit pvc data-<release>-0).
*/ -}}
{{- $name := .Release.Name }}
{{- $db := .Values.database }}
{{- if and $db.host (not $db.passwordSecret.name) }}
{{- fail "database.passwordSecret.name is needed with database.host: the Secret that holds the password" }}
{{- end }}
{{- $size := .Values.persistence.size }}
{{- with lookup "apps/v1" "StatefulSet" .Release.Namespace $name }}
{{- range .spec.volumeClaimTemplates }}
{{- if eq .metadata.name "data" }}
{{- $size = .spec.resources.requests.storage }}
{{- end }}
{{- end }}
{{- end }}
{{- $host := printf "%s.%s.svc" $name .Release.Namespace }}
# How to connect: what a stack's next task reads as outputs.
apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ $name }}-connection
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "memos.labels" . | nindent 4 }}
data:
  host: {{ $host | quote }}
  port: "80"
  url: {{ printf "http://%s" $host | quote }}
---
apiVersion: v1
kind: Service
metadata:
  name: {{ $name }}
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "memos.labels" . | nindent 4 }}
spec:
  selector:
    {{- include "memos.selectorLabels" . | nindent 4 }}
  ports:
  - name: http
    port: 80
    targetPort: http
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: {{ $name }}
  namespace: {{ .Release.Namespace }}
  labels:
    {{- include "memos.labels" . | nindent 4 }}
spec:
  serviceName: {{ $name }}
  replicas: 1
  selector:
    matchLabels:
      {{- include "memos.selectorLabels" . | nindent 6 }}
  template:
    metadata:
      labels:
        {{- include "memos.selectorLabels" . | nindent 8 }}
    spec:
      automountServiceAccountToken: false
      enableServiceLinks: false
      # The user the image's start script changes to when it starts as root, which it may not here.
      securityContext:
        runAsNonRoot: true
        runAsUser: 10001
        runAsGroup: 10001
        fsGroup: 10001
        fsGroupChangePolicy: OnRootMismatch
        seccompProfile:
          type: RuntimeDefault
      {{- with .Values.imagePullSecrets }}
      imagePullSecrets:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      {{- with .Values.nodeSelector }}
      nodeSelector:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      {{- with .Values.tolerations }}
      tolerations:
        {{- toYaml . | nindent 8 }}
      {{- end }}
      containers:
      - name: memos
        image: {{ .Values.image.registry }}/{{ .Values.image.repository }}:{{ .Values.image.tag }}
        imagePullPolicy: {{ .Values.image.pullPolicy }}
        env:
        {{- with .Values.url }}
        - name: MEMOS_INSTANCE_URL
          value: {{ . | quote }}
        {{- end }}
        {{- if $db.host }}
        - name: DB_PASSWORD
          valueFrom:
            secretKeyRef:
              name: {{ $db.passwordSecret.name }}
              key: {{ $db.passwordSecret.key }}
        - name: MEMOS_DRIVER
          value: postgres
        # Kubernetes puts the password in: the value here has none.
        - name: MEMOS_DSN
          value: {{ printf "postgres://%s:$(DB_PASSWORD)@%s:%v/%s?sslmode=disable" $db.username $db.host $db.port $db.name | quote }}
        {{- end }}
        ports:
        - name: http
          containerPort: 5230
        startupProbe:
          httpGet:
            path: /healthz
            port: http
          periodSeconds: 2
          failureThreshold: 150
        readinessProbe:
          httpGet:
            path: /healthz
            port: http
          periodSeconds: 10
        livenessProbe:
          httpGet:
            path: /healthz
            port: http
          periodSeconds: 20
          timeoutSeconds: 5
          failureThreshold: 6
        resources:
          {{- toYaml .Values.resources | nindent 10 }}
        securityContext:
          allowPrivilegeEscalation: false
          readOnlyRootFilesystem: true
          capabilities:
            drop: [ALL]
        volumeMounts:
        - name: data
          mountPath: /var/opt/memos
        - name: tmp
          mountPath: /tmp
      volumes:
      - name: tmp
        emptyDir: {}
  volumeClaimTemplates:
  - metadata:
      name: data
      labels:
        {{- include "memos.selectorLabels" . | nindent 8 }}
    spec:
      accessModes: [ReadWriteOnce]
      {{- with .Values.persistence.storageClass }}
      storageClassName: {{ . }}
      {{- end }}
      resources:
        requests:
          storage: {{ $size }}
```

Things to notice:

- Memos lets the first visitor make the administrator's account, so there is no Secret of the chart's own. A chart that makes a password
  has the Secret of [passwords](#passwords-and-keys) above.
- The image starts as root and changes to the user 10001. Here it is 10001 from the start.
- `$(DB_PASSWORD)` is put in by Kubernetes, not by Helm: the password is in no object but the Secret. The variable has to stand before
  the one that uses it.
- `sslmode=disable` is right for a database inside the cluster that has no certificate. For one outside, this would be a value.
- `enableServiceLinks: false` matters here: with a Service named `memos`, Kubernetes would set `MEMOS_PORT` to
  `tcp://10.96.0.1:80`, which Memos reads as its port.

Other charts to look at, by what they show:

| For | Look at |
|---|---|
| A server with a password of its own | `charts/valkey`, `charts/postgresql` |
| A web app with an optional database and S3 | `charts/mlflow` |
| An app that brings its database | `charts/openproject`, `charts/wikijs` |
| A thin chart around a published one | `charts/qdrant`, `charts/grafana` |
| An operator, with patches | `charts/mariadb-operator`, `charts/cloudnative-pg` |
| What an operator runs | `charts/postgresql-cluster` |
| Several servers with failover, without an operator | `charts/valkey-cluster` |
| A server with a GPU | `charts/vllm` |
| A model server on processors alone | `charts/llama-cpp` |

## Try it

Set `KUBECONFIG` to a test cluster, as in [Set up](README.md#4-set-up). First on paper, then for real, in a project with
the strictest Pod Security level:

```sh
helm lint charts/memos
helm template memos charts/memos -n try | less      # read it all, once

kubectl create namespace try
kubectl label namespace try pod-security.kubernetes.io/enforce=restricted
helm install memos charts/memos -n try --wait --timeout 15m
kubectl get pods,pvc,secrets,configmaps -n try
kubectl port-forward -n try svc/memos 8080:80        # and use it, at http://localhost:8080
```

Then its life. Put something in first, a note or a row, to find again:

```sh
# An upgrade: the passwords and the data stay. The two sums are the same. (Memos alone makes no Secret: da39a3ee... is the
# sum of nothing. Compare them for a chart that makes a password.)
secrets() { kubectl get secrets -n try --field-selector type=Opaque -o jsonpath='{.items[*].data}' | shasum; }
secrets
helm upgrade memos charts/memos -n try --set resources.limits.memory=1Gi --wait
secrets

# A restart: nothing was in the pod alone.
kubectl delete pod -n try memos-0

# Deleted and installed again: the same.
helm uninstall memos -n try --wait
kubectl get all,pvc,secrets,configmaps -n try        # the claims and the Secrets of passwords, and no more
helm install memos charts/memos -n try --wait

# Twice in one project, unless a cluster takes one.
helm install memos2 charts/memos -n try --wait
```

- **Look for what you put in**, not only whether the pod is ready. A pod is ready with a new, empty database too.
- **Ready has to mean ready.** Some servers say so on a port for health seconds before their API answers. A step that comes next, in the
  chart or in a stack, then fails at one install in ten. Wait for what that step needs.
- **Read the logs of all its pods after you used it.** All can be ready while a part that works in the background has stopped for good:
  the page opens, and the search stays empty.
- **`helm upgrade` without any value** keeps those of the last release. To go back to the chart's defaults, add `--reset-values`.
- **Use it as people will**: open its page in a browser, and do not stop at its API. Wrong addresses and blocked connections show only
  there.
- **Fill in what it needs from outside.** A chart that cannot run without a value, such as an address of yours, still has to render with its
  defaults, or `make check` fails. Let it `fail` with a message only when `lookup` finds the project's ServiceAccount `default`, which it
  does on a cluster and not on paper.
- **Leave room on the node's disk.** Some software, OpenSearch for one, stops writing when the disk of its node is about 90% full.
- **When all is deleted**, `kubectl delete namespace try` ends, and nothing is left in the cluster but the
  CustomResourceDefinitions. Programs make objects of their own, such as a webhook's configuration, that no release knows of.
- **Docker Hub answers `429`** after some pulls. `mirror.gcr.io/<repository>` has many of the same images, without that limit. For the test
  alone, set it with `--set image.registry=mirror.gcr.io --set image.repository=<repository>`.

At last `make check`, once the chart has its lines in the [other files](README.md#7-put-it-into-the-catalog).

## Mistakes others made

| Mistake | What happens |
|---|---|
| `randAlphaNum` without `lookup` | The first upgrade locks the application out of its database |
| The Secret goes with the app, the volume stays | Installed again, the old data has a password nobody knows |
| `persistence.size` straight into `volumeClaimTemplates` | An upgrade with another size fails: `updates to statefulset spec ... are forbidden` |
| `helm.sh/chart` in `selector.matchLabels`, or in the labels of a claim template | The next version cannot be installed over this one, as both are fixed |
| A liveness probe and no startup probe | The first start, with its migrations, is killed again and again, and may leave the database half made |
| A ConfigMap changes and the pod does not notice | The upgrade does nothing until a restart. Put `checksum/config: {{ ... | sha256sum }}` in the pod's annotations. |
| A checksum of a Secret made with `randAlphaNum` | The pod restarts at every upgrade, or a dry run differs from the install |
| `{{ .Values.port }}` where a string is needed | `cannot unmarshal number into Go struct field EnvVar.value of type string`. Use `quote`. |
| A large number in a value, printed with `{{ }}` | `1e+07`. Use `{{ int64 .Values.x }}`, or make the value a string |
| nginx with `location /files/` alone, and a program that uploads to `/files` | nginx sends it on to `/files/`, which turns the upload into a `GET`. The program is told that all went well, and the file is gone. Add `location = /files` |
| Keys that stand in the image or in its published settings | Whoever read the source can sign in. Make each anew, and try that the published ones are refused |
| `latest` as a tag | What was tested is not what is installed, and a closed site has another one than its neighbor |
| An operator's CustomResourceDefinitions without `keep` | Deleting the app deletes every database in the cluster |
