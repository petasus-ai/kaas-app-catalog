# CI/CD Suite (Gitea, SonarQube)

The stack template `cicd-suite` installs a Git server that runs workflows and checks code: Gitea with
its PostgreSQL, a runner for Gitea Actions, SonarQube with its PostgreSQL, and a route on the
cluster's shared gateway. A push starts a workflow, each of its jobs runs in a pod of its own, and
the job can send the code to SonarQube without any setup.

A cluster takes one, in the project `cicd-suite`. It runs beside a `git-server` stack, which has a
project and a Gitea of its own. If you want pipelines, install this one alone.

This page is for the user who installs the stack and for those who write its workflows.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `cicd-suite`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The nodes need about 5.5 GiB of free memory, and up to 4 GiB more for each job that runs.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **CI/CD Suite (Gitea, SonarQube)**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `cicd-suite` does not
   exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `cicd-suite.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `dbStorage` | Database volume capacity | `10Gi` by default, for each server of the two databases. |
   | `repoStorage` | Repository volume capacity | `20Gi` by default. |
   | `actionsSource` | Source of actions | `github` by default. Without the Internet, `self`: see [Without the Internet](#without-the-internet). |
   | `concurrentJobs` | Concurrent jobs | `2` by default, from 1 to 20. You can change it later. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`, for each of the two databases. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks, `db`, `checksdb`, `sonarqube`, `gitea`, `runner` and `route`,
are **Healthy**. SonarQube's first start takes a few minutes.

## Sign in

| Output | What it is |
|---|---|
| `url` | Gitea's address |
| `sonarqubeURL` | SonarQube's address, the same with `/sonarqube` |
| `clusterURL` | `http://gitea-http.cicd-suite.svc:3000/`, Gitea's address inside the cluster |
| `adminSecret` | `cicd-suite/gitea-admin`, the Secret with the username and password of Gitea's administrator |
| `sonarqubeAdminSecret` | `cicd-suite/sonarqube-admin`, the same for SonarQube |

```sh
for s in gitea-admin sonarqube-admin; do
  kubectl get secret $s -n cicd-suite \
    -o go-template='{{.data.username | base64decode}} {{.data.password | base64decode}}{{"\n"}}'
done
```

The Secrets hold the first passwords only: a password changed on a page is not written back.
The two have users of their own: an account in Gitea is not one in SonarQube.

## The first workflow

1. In Gitea, make a repository named `hello`, with a README.
2. Add the file `app.py`. One of its lines has a fault:

   ```python
   def greet(name):
       if name == name:
           return "hello " + name
       return "hello"


   print(greet("world"))
   ```

3. Add the file `.gitea/workflows/check.yaml`:

   ```yaml
   name: check
   on:
     push:
       branches: [main]
   jobs:
     test:
       runs-on: ubuntu-latest
       steps:
       - uses: actions/checkout@v6
       - run: python3 app.py
     scan:
       needs: test
       runs-on: sonar-scanner
       steps:
       - uses: actions/checkout@v6
         with: {fetch-depth: 0}
       - run: sonar-scanner -Dsonar.projectKey=hello -Dsonar.sources=. -Dsonar.qualitygate.wait=true
   ```

4. Open the repository's **Actions** tab. `test` runs the program, then `scan` sends the code to
   SonarQube, waits for its verdict, and fails if the code does not pass the quality gate. The gate judges
   new code only, so the first scan passes, and later ones fail when they bring a new fault.
5. Open `sonarqubeURL`, sign in, and open the project `hello`, which the scan made. It shows
   the comparison of `name` with itself.

`runs-on` takes one of these:

| Label | For |
|---|---|
| `ubuntu-latest`, `ubuntu-24.04` | Ubuntu, with Node.js, Python and common tools |
| `sonar-scanner` | SonarQube's scanner. Its image is for amd64 only, so the cluster needs such a node. |

For other tools, name an image: `container: {image: docker.io/library/golang:1.26}`. An action
written in JavaScript, such as `actions/checkout`, needs Node.js in it.

Every job has the variables `SONAR_HOST_URL` and `SONAR_TOKEN`, which SonarQube's scanners read, also those
for Maven, Gradle and .NET. The token may only send analyses.

## Without the Internet

The cluster needs the catalog's images in its registry, as for every template. Workflows also need the
actions they use, which Gitea takes from github.com by default. Set `actionsSource` to `self`, and
Gitea takes them from its own repositories. Copy each action there once. For `actions/checkout`:

1. In Gitea, make the organization `actions`, and in it an empty repository `checkout`, both public.
   In the repository's settings, turn **Actions** off: else its own workflows run when you push it.
2. On a machine with the Internet:

   ```sh
   git clone --bare https://github.com/actions/checkout.git
   ```

3. Take the directory `checkout.git` to a machine that reaches Gitea, and there:

   ```sh
   git -C checkout.git push <url>actions/checkout.git --all
   git -C checkout.git push <url>actions/checkout.git --tags
   ```

A job without any action checks the code out itself:

```yaml
- run: |
    git init -q .
    git -c http.extraHeader="Authorization: Basic $(printf 'x:%s' '${{ secrets.GITHUB_TOKEN }}' | base64 | tr -d '\n')" \
      fetch -q --depth 1 ${{ gitea.server_url }}/${{ gitea.repository }}.git ${{ gitea.sha }}
    git checkout -q FETCH_HEAD
```

## Limits

- **No Docker in a job.** Jobs run as pods, without rights over the node. `docker build`, steps with
  `uses: docker://...` and actions that are Docker images do not work.
- **No root in a job.** `sudo` and `apt-get install` do not work. Put what a job needs into its image.
- **Anyone who may push a workflow can read `SONAR_TOKEN`**, and can reach what else runs in the project
  over the network. Give accounts to people you trust.
- **SonarQube Community Build checks one branch of a project.** Run the scan on `main` alone, as above.
- **A Gitea user or organization named `sonarqube` has no page:** SonarQube has that path.
- SSH is off in Gitea: clone over HTTP or HTTPS.

## What stays after deletion

Deleting the stack leaves the volumes and the Secrets with the passwords in the project
`cicd-suite`. A new stack picks them up: repositories, accounts, analyses and the runner's
registration are there again. To start afresh or to free the space, delete the PVCs and the Secrets
there, all of them together, and [the two databases](postgresql.md#after-you-delete-the-stack), which
run on until then.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| A job waits, and no pod starts | No runner has the label in `runs-on`, or as many jobs run as `concurrentJobs` allows | Use a label from the table above, or wait. |
| A job's pod stays `Pending` | No node has the memory for it, or for `sonar-scanner` no node is amd64 | See the pod's events in the project `cicd-suite`. |
| A job fails at `uses:` with a connection error | The cluster does not reach github.com | See [Without the Internet](#without-the-internet). |
| The runner's pod restarts, and its log says `unregistered runner` | The runner was deleted in Gitea, or Gitea's database was, and the runner's volume was not | Delete the runner's PVC `data-gitea-runner-0` and its pod: it registers again. |
| `scan` fails with a 401 | The token in the Secret `sonarqube-scanner` was revoked in SonarQube | Delete the pod `sonarqube-0`: its start makes a new token, and the next job gets it. |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
