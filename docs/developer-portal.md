# Developer Portal

The stack template `developer-portal` gives a team one page that shows what software it has, who owns it and where its code is, and
the Git server that the code lives in:

- **Backstage** is the portal: a catalog of your software, and templates that start new projects. It is on a route of the
  cluster's shared gateway.
- **Gitea** is the Git server, at the same hostname under `/git`. Backstage reads one organization of it: every repository
  there with a file `catalog-info.yaml` appears in the catalog by itself, and a template in Backstage makes a new repository there.
- **PostgreSQL**, on three servers for each of the two, holds the catalog, and Gitea's accounts, issues and settings.

People sign in to both with their account in Gitea. A cluster takes one, in the project `developer-portal`.

**What it is not.** It installs the image that the Backstage project publishes for trying Backstage. In that image there are
no accounts: everybody who has signed in is the same user, `Guest`, and may do the same things. For a few teams that trust
each other that is enough. For more, see [Your own Backstage](#your-own-backstage).

This page is for the user who installs the stack, and for those who put their software into the portal.

For a Git server alone, see [Git Server](git-server.md). For one that runs workflows too, see [CI/CD Suite](cicd-suite.md): it has a Gitea of
its own, and Backstage does not read that one.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 0.8 CPU and 2.3 GiB requested; the memory limits add up to 9.8 GiB. The six database servers are most of both. |
| Storage | 80 GiB by default, from the default storage class: 20 for the repositories, and 10 for each of the six servers of the two databases |
| Disk of a node | 0.5 GB of images, compressed, and more once unpacked |
| HTTPS | The shared gateway serves it for the hostname. Without it nobody can sign in to Backstage. |
| Operator | The app `cloudnative-pg`, see [The database of a stack](postgresql.md#before-the-first-of-these-stacks) |
| Pod Security | Nothing: it runs in a project of the level `restricted` |
| Internet | For nothing but the images |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster administrator first assigns a
hostname to the project `developer-portal`, as [the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain)
says for `git-server`, and sets up HTTPS for it on the gateway.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the stack's
PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Developer Portal (Backstage, Gitea)**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `developer-portal` does not exist, the stack
   creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough for a start:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `developer-portal.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `organization` | Gitea organization | `apps` by default. The stack makes it. Its name is in the address of every repository, so choose it now. |
   | `repoStorage` | Repository volume capacity | `20Gi` by default. It counts at the first install only. |
   | `dbStorage` | Database volume capacity | `10Gi` by default, for each server of the two databases. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for each of the two databases. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its five tasks, `gitdb`, `portaldb`, `gitea`, `backstage` and `route`, are **Healthy**. That takes a few
minutes, most of them for the images.

The outputs:

| Output | What it is |
|---|---|
| `url` | Backstage's address |
| `giteaURL` | Gitea's address, the same with `/git/`, for browsers and for Git |
| `adminSecret` | The Secret with the username and password of Gitea's administrator |
| `clusterURL` | Gitea's address inside the cluster |
| `apiURL`, `apiTokenSecret` | Backstage's API, see [From programs](#from-programs) |

## Sign in

Read the administrator's password:

```sh
kubectl -n developer-portal get secret gitea-admin -o go-template='{{.data.username | base64decode}} {{.data.password | base64decode}}{{"\n"}}'
```

Open `url`. It takes you to Gitea's sign-in page. The first time, Gitea asks whether Backstage may know who you are: click the button
that authorizes it. Then Backstage opens, and has a button of its own the first time, **Enter**.

The Secret holds the first password only: one changed in Gitea is not written back.

**Accounts for others.** Nobody can register, as an account in Gitea opens Backstage too. The administrator makes the accounts, in
Gitea's **Site Administration**. To let a person push to the repositories, add the account to a team of the organization, at
`https://developer-portal.<domain>/git/org/apps/teams`.

**A sign-in to Backstage lasts four hours.** After that, reload the page: whoever is still signed in to Gitea sees no difference. An
account that was disabled in Gitea is turned away then. To end all sessions in Backstage at once:

```sh
kubectl -n developer-portal patch secret backstage-gitea -p "{\"stringData\":{\"cookieKey\":\"$(openssl rand -hex 24)\"}}"
kubectl -n developer-portal rollout restart deployment backstage
```

To sign out yourself, sign out in Gitea first, and then open `/oauth2/sign-out` at Backstage's address.

## A new project from the portal

1. In Backstage, click **Create** in the menu, and **Choose** at the template **New service**.
2. Enter the name `hello`, a description, and the owner `developers`. Click **Review**, then **Create**.
3. Click **The repository**. Gitea shows it: a `README.md`, and the `catalog-info.yaml` that names it for the catalog.
4. Within two minutes `hello` is in Backstage's catalog, with its owner and a link to its source. The catalog opens with what
   the team `developers` owns; **All** shows the rest.

The template is a file in Gitea, and yours to change. The stack made a first repository in the organization, `portal`:

| File in `portal` | What it is |
|---|---|
| `catalog-info.yaml` | The list of the files below. Add yours to it. |
| `teams.yaml` | The teams that own software. At first there is one, `developers`. |
| `new-service/template.yaml` | The template: what it asks, and its steps |
| `new-service/skeleton/` | The files of a new repository. `${{ values.name }}` becomes what was entered. |

Change a file there, in Gitea or with Git, and Backstage has it within a few minutes. For another template, copy the
directory `new-service`, and name the new `template.yaml` in `catalog-info.yaml`. How to write more, with the steps that
there are, is in [Backstage's documentation](https://backstage.io/docs/features/software-templates/writing-templates).

## A repository you have

Any repository of the organization gets into the catalog with one file, `catalog-info.yaml`, at its top on the branch `main`. For
an example, make the empty repository `orders` in the organization `apps`, public or private, and then the following. Git asks for your name in Gitea, and
for your password or an access token that may write to repositories:

```sh
git clone https://developer-portal.c1.example.org/git/apps/orders.git
cd orders
git switch -c main
cat > catalog-info.yaml <<'EOF'
apiVersion: backstage.io/v1alpha1
kind: Component
metadata:
  name: orders
  description: Takes the orders of the shop
spec:
  type: service
  lifecycle: production
  owner: developers
  dependsOn: [component:hello]
EOF
git add catalog-info.yaml
git commit -m "An entry in the catalog"
git push -u origin main
```

Within two minutes `orders` is in the catalog, and its page shows that it depends on `hello`. Delete a
repository, and it goes from the catalog the same way. The search finds a new entry later, after up to ten minutes.

## From programs

Pipelines ask Backstage's API by its address inside the cluster, with the token of the Secret in `apiTokenSecret`. It does not go
through the route, where the sign-in is. If your cluster's network enforces policies, only pods of the project
`developer-portal` reach it:

```sh
kubectl -n developer-portal port-forward svc/backstage 7007 &
TOKEN=$(kubectl -n developer-portal get secret backstage-api -o jsonpath='{.data.token}' | base64 -d)
curl -s -H "Authorization: Bearer $TOKEN" "http://localhost:7007/api/catalog/entities?filter=kind=component&fields=metadata.name,spec.owner"
```

**Never give the port 7007 a route**: it lets in everybody, without a password.

Git tasks of stacks and Git-based apps take the repositories by `clusterURL`, such as
`http://gitea-http.developer-portal.svc:3000/git/apps/hello.git`, with an account of Gitea.

## Your own Backstage

Backstage's plugins and its ways to sign in are built into its image. For names, rights and more plugins, build an image as
[Backstage's documentation](https://backstage.io/docs/deployment/docker) says, and name it in a copy of the template, in the values of the
task `backstage`:

```yaml
image: {registry: registry.example.com, repository: team/backstage, tag: "1.0"}
# With an image that has Backstage's two modules for Gitea itself. Without them, the chart adds its own, which fit Backstage 1.55.
gitea: {modules: false}
```

An image with a sign-in of its own takes the place of the one in front: set `guest.enabled`, `signIn.enabled` and
`networkPolicy.enabled` to `false`, and lead the route to the port 7007. We have not tried such an image with the stack.

The database, the account in Gitea and the repositories stay as they are.

## A cluster without the Internet

It works, as nothing is downloaded but images. Some links on Backstage's pages lead to its documentation on the Internet.

## When you delete the stack

The repositories, both databases, their volumes and the passwords stay in the project. Installing the stack again picks them up. The
databases run on until you delete them: see [After you delete the stack](postgresql.md#after-you-delete-the-stack).

To delete the data for good, delete both databases, the PVCs and the Secrets in the project `developer-portal`, all of them together.

**A backup** needs the repositories' volume `gitea-shared-storage` and the database `gitea-db`, from the same time. Backstage reads its
catalog from the repositories again: of its own it holds little, such as the history of the templates that ran.

## Limits

- **One user in Backstage.** It does not know who you are: everybody owns what the team `developers` owns, and may do everything there. A
  repository that a template makes is written by `Scaffolder`, whoever asked for it.
- **Whoever signs in can read the whole organization.** Backstage reads Gitea with an account of its own, `backstage`, which owns the
  organization. A person without rights in Gitea can read through Backstage what is there, private repositories too, and make new
  ones with a template. Keep what others may not see in another organization.
- **One organization**, and repositories whose main branch is `main`.
- **No TechDocs.** Backstage shows no documentation pages: they need a pipeline that builds them, and a store.
- **One replica** of Backstage and of Gitea. When the node of one is lost, it is away until its pod runs elsewhere, and Gitea's
  repositories are lost if the volume was on that node.
- SSH is off in Gitea: clone over HTTPS.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The browser does not connect at `url`, or warns of the certificate | The gateway serves no HTTPS for the hostname, or not with a certificate your browser trusts | Have the administrator set it up. The stack does not work over HTTP. |
| Backstage's page shows errors after hours open | The sign-in has ended | Reload the page |
| Gitea says that the sign-in is prohibited | The account is disabled in Gitea | The administrator enables it |
| A template stops with `409 Conflict`, `The repository with the same name already exists` | The organization has a repository of that name | Take another name |
| A repository does not appear in the catalog | It is in another organization, its branch is not `main`, or the file is not at its top. Backstage says so, or what is wrong in the file, in its log | `kubectl -n developer-portal logs deploy/backstage -c backstage \| grep -i gitea` |
| The pod of `backstage` waits in `Init`, and the log of its container `gitea` says that Gitea refuses the administrator | Backstage's account in Gitea was deleted or got another password, and the administrator's password is no longer the one in the Secret `gitea-admin` | Put the present password into that Secret, and delete the pod |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
