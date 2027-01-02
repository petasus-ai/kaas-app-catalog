# Supply Chain Security

The stack template `supply-chain-security` shows which packages are in the images that run in the cluster, and which of them have
known vulnerabilities. When a new vulnerability becomes known, it says which images have it, without looking at them again:

- **Trivy Operator** lists the packages of each image that runs. Such a list is an SBOM, a software bill of materials.
- A job sends new lists on, every ten minutes.
- **Dependency-Track** keeps them, compares them with the vulnerabilities each night, and shows them on a web page on a route of the
  cluster's shared gateway.
- **PostgreSQL** holds what Dependency-Track knows.

Your pipelines can send lists of their own, for software that is not in this cluster.

A cluster takes one, in the project `supply-chain-security`. It brings a Trivy Operator of its own. If the cluster has the app
`trivy-operator` already, delete that app first: a cluster takes one of those too.

This page is for the user who installs the stack, and for those who look after the software in the cluster.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `supply-chain-security`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the operator that runs the stack's PostgreSQL, the
Helm app `cloudnative-pg`: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

The cluster needs the Internet for the vulnerabilities, or mirrors: see
[A cluster without the Internet](#a-cluster-without-the-internet).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Supply Chain Security**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `supply-chain-security` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. On a cluster with a domain, the defaults are enough:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `supply-chain-security.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `excludedProjects` | Excluded projects | `kube-system` by default. Separate projects by commas; `dev-*` is all that begin with `dev-`. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its five tasks, `db`, `dependencytrack`, `trivy`, `uploader` and `route`, are **Healthy**.

**The page is empty for the first half hour.** Dependency-Track loads the known vulnerabilities, some hundred thousand. The lists wait until it has
them, as an image that came earlier would look as if it had none. Trivy Operator then goes on for a while: it looks at two images at a
time, which takes hours on a large cluster.

The outputs:

| Output | What it is |
|---|---|
| `url` | Dependency-Track's address |
| `adminSecret` | The Secret with the username and password of the administrator |
| `apiURL` | Dependency-Track's address inside the cluster, for pipelines |
| `apiKeySecret` | The Secret with the key for it |

## Look at the images

1. Get the password, and sign in at `url` as `admin`:

   ```sh
   kubectl -n supply-chain-security get secret dependency-track-admin -o jsonpath='{.data.password}' | base64 -d
   ```

2. Open **Projects**. A project here is an image, such as `quay.io/curl/curl`, and its version is the image's tag. It is
   not a project of the cluster.
3. Open one, and then the tab **Audit Vulnerabilities**. For each you see the package, the version that fixes it, and can note what
   you decided, for example that it does not concern you.
4. The other way round: open **Vulnerabilities**, search for one, such as `CVE-2021-44228`, and see under **Affected Projects** where it is.

To learn of new vulnerabilities by itself, set up an alert under **Administration > Notifications > Alerts**. Slack, email, a webhook
and others are there.

Make users under **Administration > Access Management**, rather than share the administrator's password.

## Send a list from a pipeline

Any tool that writes CycloneDX does. With Trivy, in a pipeline that runs in the cluster:

```sh
trivy image --format cyclonedx --output sbom.json registry.example.com/shop:1.4.0
curl -X POST http://dependency-track.supply-chain-security.svc/api/v1/bom -H "X-Api-Key: $DEPENDENCY_TRACK_KEY" \
  -F autoCreate=true -F projectName=shop -F projectVersion=1.4.0 -F bom=@sbom.json
```

The key is in the Secret `dependency-track-api-key`, under `api-key`. It can send lists and read what is there, and no more. Put
it into your pipelines' own Secret. From outside the cluster, use `url` in the place of the address above.

## What it does not see

- **An image that no longer runs stays** in Dependency-Track, so that you can still ask about it. Delete the version, or set it to
  inactive, when you no longer care.
- **A tag that gets another image**, such as `latest`, stays one version. It has the packages of the image that Trivy saw last.
- **Programs without a package**, such as one copied into an image, are often not in the list.
- **Projects under Excluded projects** are not looked at. What was sent before stays.
- **Images of a private registry** need the pull Secret of the workload that uses them. Trivy Operator takes that one.

## A cluster without the Internet

| Who | What it downloads | Where you set a mirror |
|---|---|---|
| Dependency-Track | Vulnerabilities, from `storage.googleapis.com/osv-vulnerabilities` and `nvd.nist.gov` | **Administration > Vulnerability Sources** |
| Dependency-Track | The newest versions of packages, from `pypi.org`, `registry.npmjs.org` and others | **Administration > Repositories**, where you can also turn them off |
| Trivy Operator | Its own list of vulnerabilities, two images of `mirror.gcr.io/aquasec` | The stack has no parameter for it. |

Trivy Operator does not start to look at images without its list. In such a cluster, use the app `dependency-track` by itself, and send it lists
from your pipelines.

## What stays when you delete the stack

The projects, their history, what you decided about each vulnerability, the users, the key and the passwords stay. Installing the
stack again picks them up.

To free the space, delete the PVCs and the Secrets in the project `supply-chain-security`, and
[the database](postgresql.md#after-you-delete-the-stack), which runs on until then.

## Limits

- **It shows, and does not stop anything.** To keep an image out of the cluster, use a policy engine, such as the app `kyverno`.
- **Trivy Operator reads much**: every workload of the cluster, and the pull Secrets of those it looks at.
- **One replica of each part but the database, and no backup.**
- **Dependency-Track's own scores can differ from Trivy's**, as the two use different sources. Trivy's are in the cluster as
  `kubectl get vulnerabilityreports -A`.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | The operator or the shared gateway is missing | Install `cloudnative-pg` |
| The task `trivy` fails, and says that something exists already | The app `trivy-operator` is in the cluster | Delete that app, then install the stack again |
| No projects, and the job says that Dependency-Track is loading vulnerabilities | It is, after the install | Wait |
| No projects | Trivy Operator has made no list yet, or the job fails | `kubectl get sbomreports -A`, then `kubectl -n supply-chain-security logs -l batch.kubernetes.io/job-name --tail=20` |
| Projects, but no vulnerabilities in any | They are not downloaded yet, or cannot be | See **Administration > Vulnerability Sources** |
| An image is missing | Its project is excluded, or Trivy Operator could not pull it | `kubectl -n supply-chain-security logs deployment/trivy-operator` |

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
