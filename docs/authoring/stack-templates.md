# Making a Stack Template

How to write a stack template: several apps that install in order and find each other by themselves. Read
[Making apps and stacks](README.md) first: it says when a template is the right thing to make, the rules by number
(S1 to S9), and the way to a release. The apps it installs come first: [Making a Helm app](helm-apps.md).

Contents: [how a stack runs](#how-a-stack-runs) · [design it](#design-it-first) · [the file](#the-file) ·
[placeholders](#placeholders) · [parameters](#parameters) · [tasks](#tasks) · [templates in values](#templates-in-values) ·
[outputs](#outputs) · [Helm tasks](#helm-tasks) · [manifest tasks](#manifest-tasks) · [the route](#the-route) ·
[secrets](#secrets) · [databases](#databases) · [operators](#operators) · [GPUs and long starts](#gpus-and-long-starts) ·
[deleting](#what-a-delete-does) · [the drawing](#the-drawing) · [the guide](#the-guide) · [an example](#an-example-to-copy) ·
[try it](#try-it) · [why a task stops](#why-a-task-stops)

## How a stack runs

1. A user opens the template in the App Store, fills in its parameters, and chooses a workspace. The user is the stack's **owner**: all
   it does is checked against that user's rights.
2. The platform makes the project if it is not there, in that workspace.
3. Every task whose dependencies are all **Healthy** starts, those side by side that do not wait for each other.
4. A task is Healthy when all its objects are ready ([when that is](helm-apps.md#when-the-platform-calls-it-ready)) and its
   outputs are read. Then the next ones start, with those outputs as values.
5. The stack is ready when every task is Healthy, and shows its own outputs.
6. An upgrade, to other parameters or another version of the template, goes through the tasks in the same order, and changes those
   whose values changed. A delete goes in reverse.

A task that runs is not taken down when one before it gets sick.

## Design it first

Draw the tasks and what passes between them, before any YAML. For the example:

```
db (postgresql) ──host, port, database, username, passwordSecret──▶ memos ──▶ route
```

- **What starts side by side?** Databases and stores that need nothing. Give a task only the dependencies it really has.
- **What passes from one to the next?** Addresses, and names of Secrets. If nothing passes between two apps, they need no template.
- **Which project?** One for the whole stack, of the template's name. Its routes then get the name `<template>.<domain>`, its Secrets
  are in reach of all its apps, and a user finds everything in one place.
- **What do most users have to decide?** Those are the parameters, and usually fewer than eight. The rest is fixed in the values of
  the tasks, and a user who wants more copies the template.
- **How large is it?** Add up the requests and volumes. A stack for a first try fits a cluster of three small nodes.

Limits of the platform: 20 tasks, 30 parameters, 10 outputs of a task, 10 of the stack, 1,024 characters of description.

## The file

`catalog/templates/<name>-<version>.yaml`:

```yaml
# What the stack is, and anything a maintainer has to know.
apiVersion: stacks.petasus.io/v1alpha1
kind: StackTemplate
metadata:
  name: team-notes-1.0.0          # <spec.name>-<spec.version>, always
  annotations:
    catalog.petasus.io/area: web  # ai, database, data, devops, platform or web: the color of its frame
    catalog.petasus.io/icon: ""   # one line; make icons fills it in
    # One line in each language, for the card and the head of the page; at most 160 characters.
    catalog.petasus.io/summaries: |-
      {"en": "...", "ko": "...", "zh": "...", "tc": "...", "ja": "..."}
    catalog.petasus.io/requires: shared-gateway
spec:
  name: team-notes                # lower-case letters, digits and hyphens; also the project's name
  version: 1.0.0                  # SemVer
  state: Released
  displayName: Team Notes (Memos) # at most 128 characters, in English
  description: >-                 # at most 1,024, in English
    ...
  descriptions:                   # the same in the console's other languages
    ko: ...
    zh: ...
    tc: ...
    ja: ...
  parameters: []
  tasks: []
  outputs: []
```

**The description** says, in this order: what gets installed and what people do with it; what it needs from outside, such as an
operator, a GPU or a model; "One per cluster, in the project ..."; and what a delete leaves. It has one paragraph or two: what it is and runs, then the
rest.

**`catalog.petasus.io/requires`** is a list, with commas, of what the cluster must have. The template is not offered until it is there:

| Entry | The cluster must have |
|---|---|
| `shared-gateway` | The Gateway `kubelb/kubelb`. For every template with a route it cannot go without. |
| `gpu` | The site's switch for GPUs. For a template that installs an app which requires it. |
| `crd:<plural>.<group>` | An operator, by one of its CustomResourceDefinitions, such as `crd:clusters.postgresql.cnpg.io` |

## Placeholders

The catalog fills these in once, when it makes the template on a cluster. In your own App Store nobody does: write the values.

| Placeholder | Becomes | Where |
|---|---|---|
| `${ROUTE_DOMAIN}` | The cluster's domain, such as `c1.example.org` | A parameter's `default` and `enum` only |
| `${ROUTE_SCHEME}` | `https` or `http`, as the shared gateway serves | The same |
| `${IMAGE_REGISTRY}` | The site's mirror, or nothing | Before each image in a manifest task: `image: ${IMAGE_REGISTRY}quay.io/...` |

On a cluster without a domain, a default or enum with `${ROUTE_DOMAIN}` is left out, and the user has to fill the parameter in.
Everything else of the form `${...}`, as in a shell script, stays as it is.

## Parameters

```yaml
- name: fileStorage
  type: string                    # string, integer, number or boolean
  default: 20Gi
  pattern: '^[1-9][0-9]*Gi$'      # RE2, for a string. minimum and maximum for an integer
  label: {en: File volume capacity, ko: 파일 볼륨 용량, zh: 文件卷容量, tc: 檔案磁碟區容量, ja: ファイルのボリューム容量}
  description:
    en: Capacity of the volume that holds the files, such as 20Gi.
    ko: ...
```

- **Every parameter has a default** that works, or is `required`. An optional one without a default is `""`, `0` or `false`.
- **Check what is entered**: `pattern` with `^` and `$`, `minimum`, `enum`. A value goes into YAML that is parsed already, so it cannot
  break the YAML. It can break a shell script or an SQL text it stands in: allow only the characters you mean.
- **A password is never a parameter.** A stack's parameters are shown, and exported to Git. The user makes a Secret, and picks it:
  `picker: {kind: Secret, project: team-notes}`. The value is the Secret's name. The description says which keys it has.
- **A choice that cannot be changed later** says so in its description, as the capacity of a volume.
- **Every parameter is read** by some task or output.

Use the same names and texts as the other templates. Copy these from one of them, and change the names in the text:

| Parameter | Type | Default | For |
|---|---|---|---|
| `host` | string, required | `<name>.${ROUTE_DOMAIN}`, and the same as the only `enum` | The route's hostname |
| `scheme` | string, required | `${ROUTE_SCHEME}`, `enum: [http, https]` | The protocol in addresses the apps give out |
| `dbReplicas` | integer | `3`, `enum: [1, 3]` | The servers of a `postgresql-cluster` |
| `valkeyReplicas` | integer | `3`, `enum: [1, 3]` | The servers of a `valkey-cluster` |
| `dbStorage`, `fileStorage`, ... | string | such as `10Gi` | The capacity of a volume |
| `adminEmail` | string | `admin@example.com` | The first administrator |
| `gpuCount`, `deviceClass` | integer, string | `1`, `gpu.nvidia.com` | GPUs |
| `hfTokenSecret` | string, with a picker | `""` | A Secret with a Hugging Face token |

Why `host` has its default as its only `enum`: a project may use the hostname `<project>.<domain>`, and HTTPS covers that one. So where
the cluster has a domain there is one right answer, and the enum locks it. Where it has none, both go, and the user enters a name.

**Five languages.** `label` and `description` have `en`, `ko`, `zh` (Simplified Chinese), `tc` (Traditional Chinese, Taiwan) and `ja`. Write
English first, and translate from it, in the terms of the glossaries: [The languages of the catalog](../localization/README.md) says which, and how
to add a term. For example:

| en | ko | zh | tc | ja |
|---|---|---|---|---|
| Hostname | 호스트 이름 | 主机名 | 主機名稱 | ホスト名 |
| Volume capacity | 볼륨 용량 | 卷容量 | 磁碟區容量 | ボリューム容量 |
| Project | 프로젝트 | 项目 | 專案 | プロジェクト |
| Cluster | 클러스터 | 集群 | 叢集 | クラスター |
| Secret | 시크릿 | 保密字典 | 祕密 | シークレット |
| Replicas | 복제본 | 副本 | 複本 | レプリカ |

A test fails where a language is missing. If you cannot write one of them, say so in the pull request: it is written before the merge. The
display name is in English alone.

The template's description and those of its `outputs` are in English too, and in the other four languages in `descriptions` beside them. Keep each
paragraph on one line, in a block (`|-`) with an empty line between two: YAML makes a space of a line break, which Chinese and Japanese do not have. When you change the English, change all of them.

## Tasks

```yaml
- name: memos          # lower-case letters, digits and hyphens. Without hyphens it is easier to read outputs of
  dependsOn: [db]      # tasks that must be Healthy first
  timeout: 30m         # only when 15 minutes are not enough
  helm: {...}          # or manifest: {...}, or git: {...}: exactly one
  outputs: []
```

Name a task by its part in the stack, not by its product: `db`, `cache`, `storage`, `gateway`, `route`. Another product may take that part in a
later version.

A Git task delivers a path of a Git repository through Argo CD. The catalog's templates have none, as many clusters reach no Git server
outside, and the repository has to be registered in the cluster first. It is for templates in your own App Store.

## Templates in values

`{{ ... }}` stands in the values of a Helm task, in the manifests and in the stack's outputs. It is Go's `text/template`, with less than Helm has:

| Can be read | |
|---|---|
| `.Values.<parameter>` | A parameter of the template. Not a chart's value |
| `.Outputs.<task>.<output>` | An output of a task this one depends on, directly or through others |
| `index .Outputs "<my-task>" "<output>"` | The same, for a task with a hyphen in its name |

| Functions | |
|---|---|
| `printf`, `eq`, `ne`, `and`, `or`, `not`, `len`, `index` | As in Go |
| `quote`, `toJson`, `b64enc` | As in Helm |

There is no `default`, `lookup`, `include`, `toYaml`, `trim` or other function of Helm's or Sprig's.

**The YAML is parsed first, and then each string is rendered on its own.** Four things follow:

1. **Always quote**: `size: "{{ .Values.dbStorage }}"`. Without the quotes, `{` begins a YAML map.
2. **A string that is one reference and nothing else keeps the type** of the parameter: `replicas: "{{ .Values.dbReplicas }}"` gives the
   number `3`. With anything beside it, it is a string: `"{{ .Values.host }}:80"`. Outputs are always strings.
3. **A block cannot stand around lines.** `{{ if }}` works inside one string alone. What a parameter turns on or off is a value of the
   chart, `enabled: "{{ .Values.x }}"`, not lines that come and go.
4. **Keys are never rendered**, nor are the names of apps, versions, projects and releases.

Where Kubernetes wants a string and the parameter is a number, as in a variable's `value` or a ConfigMap, use
`"{{ printf \"%v\" .Values.count }}"` or, in single quotes, `'{{ printf "%v" .Values.count }}'`.

A `{{` that belongs to the software, as in a Grafana dashboard, is written `{{ "{{" }}`.

## Outputs

**Of a task**: a field of an object, read when the task is Healthy. Take them from the app's
[connection ConfigMap](helm-apps.md#how-to-connect-the-connection-configmap):

```yaml
outputs:
- {name: host, fromResource: {apiVersion: v1, kind: ConfigMap, namespace: team-notes, name: notes-db-connection, jsonPath: .data.host}}
```

- Names are letters and digits, without hyphens.
- The field has one value, no list or map, and is not empty. If it is not there yet, the task waits for it.
- A Secret cannot be read: its value would be shown in the stack. Pass its name.
- Do not write an address by hand that an output has. `http://memos.team-notes.svc` in the values of another task breaks when a chart
  names its Service differently, and nothing notices.

**Of the stack**: what the user needs next. First `url`; then the Secret with the password, as `<project>/<Secret>`, with the names of its
keys in the description; then the addresses inside the cluster that programs use.

```yaml
outputs:
- name: url
  description: Memos's address. The first visitor makes the administrator's account there.
  descriptions:
    ko: Memos의 주소입니다. 처음 방문한 사람이 관리자 계정을 만듭니다.
    zh: Memos 的地址。首位访问者在此创建管理员帐户。
    tc: Memos 的位址。第一位造訪者會在此建立管理員帳戶。
    ja: Memosのアドレスです。最初にアクセスした人が管理者アカウントを作成します。
  value: "{{ .Values.scheme }}://{{ .Values.host }}/"
```

## Helm tasks

```yaml
helm:
  app: postgresql          # the app's name in the App Store
  version: 1.0.0           # the chart's version, not PostgreSQL's
  project: team-notes      # the same in all tasks
  releaseName: notes-db    # names the objects: the Service, the Secret, the claim
  values: |
    auth: {database: memos, username: memos}
    persistence: {size: "{{ .Values.dbStorage }}"}
```

- **`values` is a text** (`|`), with the chart's own values in it. Only what differs from the chart's defaults, and with a comment for
  what is not plain.
- **The release name** says whose it is, `notes-db` rather than `postgresql`: a stack may have two databases. It cannot change in a later
  version of the template, as that would be another release, with an empty volume.
- **An app that brings its own database** has it turned off, `postgresql: {enabled: false}`, when the stack has one for it.
- **Two applications, two databases.** Give each its own release. Migrations of two in one database get into each other's way.

## Manifest tasks

For what is no app: routes, the custom resources of an operator, a Job that prepares something, a ConfigMap that two apps read.

```yaml
manifest:
  project: team-notes
  manifest: |
    apiVersion: v1
    kind: ConfigMap
    metadata: {name: settings}
    data: {url: "{{ .Values.scheme }}://{{ .Values.host }}"}
```

- Objects without a `namespace` go into `project`. An object belongs to one task, and may not be there already.
- **Refused kinds**: stacks and stack templates, HelmReleases and what else the App Store has, Argo CD's objects, users and roles of the
  console, and `CertificateSigningRequest`.
- **A CustomResourceDefinition or Namespace** stays when the stack is deleted.
- **A custom resource without a `Ready` condition** counts as ready at once. Put a Job beside it that ends when the thing answers. The task is
  Healthy only then (without its `securityContext` and `resources` here):

  ```yaml
  apiVersion: batch/v1
  kind: Job
  metadata: {name: topics-ready}
  spec:
    backoffLimit: 10
    template:
      spec:
        restartPolicy: OnFailure
        containers:
        - name: wait
          image: ${IMAGE_REGISTRY}quay.io/strimzi/kafka:1.4.0-kafka-4.4.0
          command: [bash, -c]
          args:
          - |
            until bin/kafka-topics.sh --bootstrap-server "$SERVERS" --describe --topic events; do sleep 5; done
          env:
          - {name: SERVERS, value: "{{ .Outputs.kafka.bootstrapServers }}"}
  ```

- **A Job cannot change**: a parameter in its pod makes the next upgrade fail with `field is immutable`. Keep parameters out of Jobs, or
  put them into a ConfigMap that the Job reads. A Job that ran does not run again.
- **A ServiceMonitor or a PodMonitor** for what the manifests make goes beside it, for the platform's dashboards, with
  `crd:podmonitors.monitoring.coreos.com` in `requires`: a manifest cannot ask whether the cluster knows a kind, as a chart does. Every
  Petasus Kubernetes cluster knows these.
- **What a Job does can be done twice**: `CREATE TABLE IF NOT EXISTS`, "make it unless it is there". It runs again when the stack is
  installed again, on the old data.
- The pods here have the same `securityContext`, `resources` and fixed images as [an app's](helm-apps.md#pods). The image list
  finds images in manifests too.
- **What an operator makes can outlive its use.** Deleted in one go with its operator's helper, a custom resource may keep a finalizer that
  nobody takes off. Put it into a task of its own, after the one it needs: a delete goes in reverse.
- More than a page of it, or anything with a password to make, is better as a chart: only a chart can `lookup` and `randAlphaNum`.

## The route

```yaml
- name: route
  dependsOn: [memos]
  manifest:
    project: team-notes
    manifest: |
      apiVersion: gateway.networking.k8s.io/v1
      kind: HTTPRoute
      metadata: {name: memos}
      spec:
        parentRefs: [{name: kubelb, namespace: kubelb}]
        hostnames: ["{{ .Values.host }}"]
        rules:
        - backendRefs: [{name: memos, port: 80}]
```

- **Always the shared gateway**, and always a hostname. A route without one, or on another gateway, is refused.
- **One hostname**, `<project>.<domain>`. For two web apps in a stack, split it by path, with the app that can live under a path on it
  (`matches: [{path: {type: PathPrefix, value: /sonarqube}}]`), as `cicd-suite` does. Names below it,
  `x.<project>.<domain>`, are allowed, but HTTPS does not cover them.
- **A route that can be off** is the app's chart's, by a value that is empty without one, such as `route.hostname` of `litellm`
  and `langfuse`: a template cannot leave out an object. `llm-gateway` does this, and so does not require `shared-gateway`.
- **`port` is the Service's**, not the container's.
- **Long answers** need `timeouts: {request: 0s}` in the rule: streams of a language model, large uploads, clones of a repository.
- **Tell the app its address**, by its value `url` or what it calls that. TLS ends at the gateway, and the app gets plain HTTP with
  `X-Forwarded-Proto`. An app that does not know this sends the browser in circles, or refuses the sign-in.
- **Nothing without a sign-in gets a route.** Put the address inside the cluster into an output instead.
- Something that speaks no HTTP, such as SSH, cannot go through it. `slurm-cluster` and `wordpress` show the ways around.

## Secrets

- A Secret made by one app's chart is read by another **by its name**, in the same project. That is why all is in one project.
- What passes is the name, as an output, and the key, which the chart's description gives:
  `passwordSecret: {name: "{{ .Outputs.db.passwordSecret }}", key: password}`.
- When two apps need the same secret, the first makes it and the second reads it. `cicd-suite` does this with the token of a Git
  server and its runner.
- When the second needs it in another form, such as within a configuration file, that is the second one's chart to do, in an init
  container.

## Databases

| Take | When |
|---|---|
| `postgresql-cluster`, with `dbReplicas` | The usual one. Three servers and automatic failover. Needs the operator, so the template has `crd:clusters.postgresql.cnpg.io` in `requires`, and its guide points to [The database of a stack](../stacks/postgresql.md) |
| `postgresql` | A small example that should work on any cluster |
| `valkey` | A cache: `maxmemoryPolicy: allkeys-lru`. A queue: `noeviction`, with `persistence.enabled: true`, or work gets lost |
| `valkey-cluster`, with a parameter such as `valkeyReplicas` | The same with three servers and automatic failover, where a server or a node that fails should not stop the work. A stack may change its `valkey` to it under the same `releaseName`: the data, the password and the address stay |
| `seaweedfs` | An S3 store for the stack. `buckets: [...]` makes the buckets |
| `object-storage`, with the parameters `builtInStorage` and `s3...` of `llm-gateway` | The same SeaweedFS, or a bucket outside instead, which it tries before anything changes. A stack may change its `seaweedfs` to it under the same `releaseName`: the data, the keys and the address stay. The outputs are the same for both. The bucket's name and the CA's ConfigMap go to the next task from the parameters |

## Operators

**Do not install an operator that another template or a user may want too.** A cluster takes one, and the second stack would stop with
`OnePerCluster`. Require it instead, by a CustomResourceDefinition of its: `catalog.petasus.io/requires: crd:kafkas.kafka.strimzi.io`. The
template is offered once the operator is there, and the guide says which app to install first.

An operator that belongs to this template alone may be a task of it, as in `slurm-cluster`. Then everything it runs is in tasks that depend
on it, so that it goes last.

Operators that only work together may be a template of their own, with nothing that uses them, for the administrator who prepares a
cluster: `distributed-inference-base`.

## GPUs and long starts

- `catalog.petasus.io/requires: gpu` is required when an app of the template has it.
- `timeout` on a task that downloads a model, such as `2h`. It bounds how long the task may take. The platform calls a release failed
  after 15 minutes, and Healthy again by itself once it is ready, unless its chart has the annotation `catalog.petasus.io/ready-timeout`, as
  `vllm` has: the guide of an app without it tells the user to wait.
- Say in the guide how many GPUs, of how much memory.

## What a delete does

The tasks go in reverse order. Of a Helm task, everything but what the chart keeps: volumes, Secrets with passwords, some databases. Of a
manifest task, everything but CustomResourceDefinitions and Namespaces. The project stays.

- **A resource that needs its operator or its server to go** is in a later task than that. A `KafkaTopic` in the same task as its `Kafka`
  may wait for ever for somebody to take off its finalizer.
- **Installed again**, the stack finds its old data and passwords. Try it: it is where most templates break first, by a Job that
  cannot run twice or a password made anew.
- The template's description and its guide say what stays, and how to delete that too.

## The drawing

`catalog/icons/templates/<name>.svg`: black lines on nothing, 24 by 24, about 1.9 wide, without text, at most 12 KB. It shows what the
stack is for, not a product's logo. The console colors it by the area, and draws the frame. For `team-notes`:

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#000" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M5 3.5h14v11l-5.5 6H5zM13.5 20.5v-6H19M8.5 8h7M8.5 11.5h4"/></svg>
```

## The guide

`docs/stacks/<name>.md`, for the user who installs the stack, who may know none of its parts. [RAG Platform](../stacks/rag-platform.md) is a good one to
follow. Its parts, in this order:

| Part | Says |
|---|---|
| The first lines | What it installs and what for, each part in a line, "A cluster takes one, in the project ...", and what it does not bring |
| **What the cluster needs** | A table: CPU, memory and storage as sums, the operator, GPUs, Pod Security, the Internet |
| **Install** | The role, what to do before, the clicks in the console, a table of all parameters, and which tasks there are when it is ready |
| **Sign in** | The address, the Secret, the command that prints the password |
| **Use it** | One round through what it is for, that touches every part. A user who gets to its end knows that the stack works |
| **From programs** | The addresses inside the cluster, with an example that can be pasted |
| **A cluster without the Internet** | What does not work there, and what to do |
| **When you delete the stack** | What stays, how to delete it, and what belongs together in a backup |
| **Limits** | What it is not: one replica, conditions of a license, what is turned off |
| **Troubleshooting** | A table: what you see, the cause, what to do. Only what really happened to somebody |

Write what you did, and paste the commands you ran. Then follow it from the first line on a clean cluster.

## An example to copy

`catalog/templates/team-notes-1.0.0.yaml`, with the app `memos` of [the other page](helm-apps.md#an-example-to-copy):

```yaml
# The team notes: PostgreSQL, then Memos, which keeps its notes in it, then a route on the cluster's
# shared Gateway. A released version never changes: a fix is a new file, the next version.
apiVersion: stacks.petasus.io/v1alpha1
kind: StackTemplate
metadata:
  name: team-notes-1.0.0
  annotations:
    # The color of its frame in the App Store, and its drawing, from catalog/icons (make icons).
    catalog.petasus.io/area: web
    catalog.petasus.io/icon: ""
    # A route anywhere but on the shared Gateway is refused.
    catalog.petasus.io/requires: shared-gateway
spec:
  name: team-notes
  version: 1.0.0
  state: Released
  displayName: Team Notes (Memos)
  description: >-
    Installs Memos, where a team writes short notes in Markdown, and PostgreSQL, which stores them. Memos
    is available through the cluster's shared gateway. Only one can be installed per cluster, in the
    project team-notes. When you delete the stack, the notes, the files and the database password are
    kept in the project. If you reinstall the stack, it uses them again.
  # descriptions: the same in ko, zh, tc and ja, and so for each output below.
  parameters:
  - name: host
    type: string
    required: true
    # On a cluster with a domain, the one name the project may use that HTTPS serves too: the
    # enum locks it. Without a domain, the default and the enum go, and the user gives a name.
    default: team-notes.${ROUTE_DOMAIN}
    enum: ["team-notes.${ROUTE_DOMAIN}"]
    pattern: '^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$'
    label: {en: Hostname, ko: 호스트 이름, zh: 主机名, tc: 主機名稱, ja: ホスト名}
    description:
      en: >-
        Hostname of the route to Memos. If the cluster has a domain, the hostname is set to
        team-notes.<domain> and cannot be changed. If this field is empty, the cluster has no domain. In
        that case, enter the hostname that the cluster administrator assigned to the project team-notes.
      ko: Memos 라우트의 호스트 이름입니다. 클러스터에 도메인이 있으면 team-notes.<도메인>으로 자동 설정되며 변경할 수 없습니다. 비어 있으면 클러스터에 도메인이 없는 것이므로, 클러스터 관리자가 team-notes 프로젝트에 지정한 호스트 이름을 입력하세요.
      zh: Memos 路由的主机名。集群有域名时，自动设置为 team-notes.<域名>，且不可更改。如果为空，说明集群没有域名，请输入集群管理员分配给项目 team-notes 的主机名。
      tc: Memos 路由的主機名稱。叢集有網域時，會自動設定為 team-notes.<網域>，且無法變更。如果此欄位為空，表示叢集沒有網域，請輸入叢集管理員指派給專案 team-notes 的主機名稱。
      ja: Memosのルートのホスト名です。クラスターにドメインがある場合は、team-notes.<ドメイン>に自動設定され、変更できません。空の場合はクラスターにドメインがないため、クラスター管理者がプロジェクトteam-notesに割り当てたホスト名を入力してください。
  - name: scheme
    type: string
    required: true
    default: ${ROUTE_SCHEME}
    enum: [http, https]
    label: {en: Protocol, ko: 프로토콜, zh: 协议, tc: 通訊協定, ja: プロトコル}
    description:
      en: Protocol of Memos's URL. The default is https when the shared gateway serves HTTPS.
      ko: Memos URL의 프로토콜입니다. 공유 게이트웨이가 HTTPS를 제공하면 기본값은 https입니다.
      zh: Memos URL 的协议。共享网关提供 HTTPS 时，默认值为 https。
      tc: Memos URL 的通訊協定。共用閘道提供 HTTPS 時，預設值為 https。
      ja: MemosのURLのプロトコルです。共有ゲートウェイがHTTPSを提供する場合、デフォルト値はhttpsです。
  - name: dbStorage
    type: string
    default: 10Gi
    pattern: '^[1-9][0-9]*Gi$'
    label: {en: Database volume capacity, ko: 데이터베이스 볼륨 용량, zh: 数据库卷容量, tc: 資料庫磁碟區容量, ja: データベースのボリューム容量}
    description:
      en: Capacity of PostgreSQL's volume, such as 10Gi.
      ko: 'PostgreSQL 볼륨의 용량입니다(예: 10Gi).'
      zh: PostgreSQL 卷的容量，例如 10Gi。
      tc: PostgreSQL 磁碟區的容量，例如 10Gi。
      ja: 'PostgreSQLのボリュームの容量です(例: 10Gi)。'
  tasks:
  - name: db
    helm:
      app: postgresql
      version: 1.0.0
      project: team-notes
      releaseName: notes-db
      values: |
        auth: {database: memos, username: memos}
        persistence: {size: "{{ .Values.dbStorage }}"}
    outputs:
    - {name: host, fromResource: {apiVersion: v1, kind: ConfigMap, namespace: team-notes, name: notes-db-connection, jsonPath: .data.host}}
    - {name: port, fromResource: {apiVersion: v1, kind: ConfigMap, namespace: team-notes, name: notes-db-connection, jsonPath: .data.port}}
    - {name: database, fromResource: {apiVersion: v1, kind: ConfigMap, namespace: team-notes, name: notes-db-connection, jsonPath: .data.database}}
    - {name: username, fromResource: {apiVersion: v1, kind: ConfigMap, namespace: team-notes, name: notes-db-connection, jsonPath: .data.username}}
    - {name: passwordSecret, fromResource: {apiVersion: v1, kind: ConfigMap, namespace: team-notes, name: notes-db-connection, jsonPath: .data.passwordSecret}}
  - name: memos
    dependsOn: [db]
    helm:
      app: memos
      version: 1.0.0
      project: team-notes
      releaseName: memos
      values: |
        url: "{{ .Values.scheme }}://{{ .Values.host }}"
        database:
          host: "{{ .Outputs.db.host }}"
          port: "{{ .Outputs.db.port }}"
          name: "{{ .Outputs.db.database }}"
          username: "{{ .Outputs.db.username }}"
          passwordSecret: {name: "{{ .Outputs.db.passwordSecret }}", key: password}
    outputs:
    - {name: url, fromResource: {apiVersion: v1, kind: ConfigMap, namespace: team-notes, name: memos-connection, jsonPath: .data.url}}
  - name: route
    dependsOn: [memos]
    manifest:
      project: team-notes
      manifest: |
        apiVersion: gateway.networking.k8s.io/v1
        kind: HTTPRoute
        metadata: {name: memos}
        spec:
          parentRefs: [{name: kubelb, namespace: kubelb}]
          hostnames: ["{{ .Values.host }}"]
          rules:
          - backendRefs: [{name: memos, port: 80}]
  outputs:
  - name: url
    description: Memos's address. The first visitor makes the administrator's account there.
    value: "{{ .Values.scheme }}://{{ .Values.host }}/"
  - name: clusterURL
    description: Memos's address inside the cluster, for programs that use its API.
    value: "{{ .Outputs.memos.url }}/"
```

The catalog's own templates to look at, by what they show:

| For | Look at |
|---|---|
| The smallest one | `git-server` |
| Your own application with a database and a cache | `three-tier-web-app`, made to be copied ([how](../stacks/three-tier-web-app.md#run-your-own-application)) |
| Two web apps on one hostname | `cicd-suite`, `file-sharing`, `llm-gateway` |
| Several stores side by side | `rag-platform`, `lakehouse` |
| Custom resources, and Jobs that wait | `streaming-analytics` |
| An operator and its resources in one stack | `secret-management`, `slurm-cluster` |
| A GPU | `llm-chat`, `training-platform` |
| A model on processors alone, and a parameter that chooses between tested sizes | `llm-chat-cpu` |

## Try it

On paper, with the checks. They fill in the placeholders, render each task with the values the one before gives it, read each output, and
look for each route's Service:

```sh
go test ./test/catalog -run 'TestTemplates|TestLevels|TestIcons'
```

On a cluster without the console, with a tool that installs the tasks with `helm` and `kubectl` in their order. It is close to what the
platform does, and needs `KUBECONFIG` set to a test cluster ([Set up](README.md#4-set-up)) and the operators the template requires:

```sh
go run ./hack/try-template catalog/templates/team-notes-1.0.0.yaml -n                  # only print it
go run ./hack/try-template catalog/templates/team-notes-1.0.0.yaml dbStorage=1Gi       # install it
go run ./hack/try-template catalog/templates/team-notes-1.0.0.yaml -from memos         # go on at a task
kubectl port-forward -n team-notes svc/memos 8080:80                                   # there is no route here
```

It waits for apps and Jobs, but not for custom resources, and checks nobody's rights. So at last on a Petasus Kubernetes cluster:

1. **App Store Management > Stack Templates > Import**. For this, replace the placeholders by hand. The apps have to be in the App Store.
2. Open the draft, and click **Check**. It finds references to nothing, unused parameters, and types that do not fit.
3. **Release** it, install a stack from it with the defaults alone, and follow its guide.
4. Change a parameter, and upgrade. Delete the stack. Install it again.

## Why a task stops

What the console shows on a task, for a mistake in a template:

| Reason | Cause |
|---|---|
| `AppNotFound`, `AppVersionNotReleased` | The App Store has no app of that name, or not that version |
| `AppAmbiguous` | It has two apps of that name |
| `OnePerCluster` | The app is for one per cluster, and there is one |
| `RenderFailed` | A `{{ }}` that does not work out. The message has the place |
| `KindNotFound` | A custom resource without its CustomResourceDefinition: the operator is missing, in `requires` or as a task before |
| `KindNotAllowed` | A kind that a manifest task may not make |
| `NameConflict`, `ReleaseExists` | An object or a release of that name is there, and is not the stack's |
| `ReleaseIdentityChanged` | A new version changed a task's `project` or `releaseName` |
| `Forbidden` | The owner may not do it. For an operator or a new project they need `cluster-admin` |
| `CapturingOutputs`, for long | An output's object or field is not there: look at its name and `jsonPath` |
| `OutputReadForbidden` | An output that reads a Secret |
| `ApplyFailed` | Kubernetes refused an object: a field that cannot change, or a policy, such as that of the routes |
| `HelmFailed`, `ResourcesFailed`, `TimedOut` | The install failed or something did not get ready. Look at the pods: `kubectl get pods,events -n <project>` |
