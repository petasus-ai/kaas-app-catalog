# Git Server (Gitea)

The stack template `git-server` installs a Git server on a cluster: PostgreSQL, then
Gitea, then a route on the cluster's shared gateway. Use it for Git-based apps, for the Git tasks
of stacks, or as a Git server for your team.

A cluster takes one, in the project `git-server`.

This page is for the user who installs the stack and for the cluster administrator who prepares
the hostname.

## Which hostname it gets

The parameter `host` is the hostname users open in a browser and clone from. Whether you enter it
depends on the cluster's domain:

| The cluster | `host` | You |
|---|---|---|
| Has a domain | Set to `git-server.<domain>`, and locked | Leave it |
| Has no domain | Empty, and required | Enter the hostname the cluster administrator assigned |

A cluster gets its domain from its Service Hub: with ExternalDNS set up on the hub, the domain is
`<cluster>.<ExternalDNS domain>`. For the cluster `c1` and the ExternalDNS domain `example.org`,
the domain is `c1.example.org` and `host` is `git-server.c1.example.org`. The annotation
`addons.petasus.io/gateway-domain` on the Cluster object, if set, gives the domain instead.

To see the domain, open the cluster in the console, go to **Network > Gateways**, click `kubelb`,
and read **Project domain** on the **Project Hostnames** tab. Or run this; it prints nothing when
the cluster has no domain:

```sh
kubectl get gateway kubelb -n kubelb \
  -o jsonpath='{.metadata.annotations.routes\.kubesphere\.io/project-domain}'
```

## Prepare a cluster without a domain

Skip this section if the cluster has a domain.

The shared gateway takes only hostnames assigned to a project, and without a domain a project has
none. The cluster administrator does this once, before the install:

1. Create the project `git-server`, in the workspace the stack will use, if it does not exist.
2. Open the cluster, go to **Network > Gateways**, and click `kubelb`.
3. On the **Project Hostnames** tab, click **Add**, choose the project `git-server`, enter the
   hostname, such as `git.example.com`, and click **OK**.
4. In your DNS, point that hostname at the **Gateway Address** shown on the **Resource Status**
   tab. No ExternalDNS does it for you here.
5. Give the hostname to the user who installs the stack.

## Install

You need the `cluster-admin` role in the cluster.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Git Server (Gitea)**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `git-server` does
   not exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | Locked on a cluster with a domain. Otherwise the assigned hostname alone, with no `http://`, port or path. |
   | `scheme` | Protocol | Keep the default: `https` if the gateway served HTTPS when the template was made, otherwise `http`. With a hostname you entered yourself, use `http`, unless the administrator set up HTTPS for it. |
   | `dbStorage` | Database volume capacity | `10Gi` by default. |
   | `repoStorage` | Repository volume capacity | `20Gi` by default. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its three tasks, `db`, `gitea` and `route`, are **Healthy**. On a cluster
whose domain comes from ExternalDNS, the hub then publishes the DNS record; allow it several
minutes.

## Sign in and use it

The stack's page shows these outputs:

| Output | What it is |
|---|---|
| `url` | The address for browsers and for Git from outside the cluster |
| `clusterURL` | `http://gitea-http.git-server.svc:3000/`, the address inside the cluster |
| `adminSecret` | `git-server/gitea-admin`, the Secret with the administrator's username and password |

Read the administrator's password, and sign in at `url`:

```sh
kubectl get secret gitea-admin -n git-server -o jsonpath='{.data.username}' | base64 -d; echo
kubectl get secret gitea-admin -n git-server -o jsonpath='{.data.password}' | base64 -d; echo
```

The Secret holds the first password only: a password changed in Gitea is not written back to it.

Clone over HTTP or HTTPS, whichever `url` has. SSH is off, so `git@...` addresses do not work.

```sh
git clone https://git-server.c1.example.org/<owner>/<repository>.git
```

To use a repository in Git-based apps or in the Git tasks of stacks, register it with its address
under `clusterURL`, such as `http://gitea-http.git-server.svc:3000/<owner>/<repository>.git`. It
works without the route and without DNS.

## When the cluster's domain changes

The template takes the domain once, when it is made on the cluster, and a released template never
changes. If the cluster gets a domain later, or its domain changes, the template keeps what it
had: an empty `host`, or the old name, locked. `scheme` is taken at the same moment, and stays
`http` if HTTPS comes later.

To take the new values:

1. If the Git server is installed, delete its stack. The repositories, the database and their
   passwords stay in the project `git-server`. Do not delete the project or its volumes.
2. Delete the template with `kubectl` and an administrator's kubeconfig of the cluster itself:

   ```sh
   kubectl get stacks.stacks.petasus.io     # none may be of git-server
   kubectl delete stacktemplates.stacks.petasus.io git-server-1.0.1
   ```

   The console does not do this: it refuses to delete a released version. Never delete a version
   that a stack uses.
3. Wait up to 10 minutes: the add-on's CronJob makes the template again, with the present domain.
4. Install the stack again. It picks up the data that stayed.

The Git server is down from step 1 until the new stack is healthy, and clones made before need
the new address (`git remote set-url`).

## Move from petasus-git-server

Version 0.1.0 of the catalog had this template as `petasus-git-server` 1.0.0, with the apps
`petasus-postgresql` and `petasus-gitea`. A cluster that has them keeps them beside `git-server`,
`postgresql` and `gitea`, and a stack made from `petasus-git-server` keeps running. A stack cannot
change to a template of another name, and the two templates use the same project and release names,
so a cluster runs one of the two.

To move a Git server to the new template:

1. Delete its stack. The repositories, the database and their passwords stay in the project
   `git-server`. Do not delete the project or its volumes.
2. Install `git-server`. It picks up the data that stayed. On a cluster with a domain its `host` is
   `git-server.<domain>`; `petasus-git-server` took any. To keep another name, stay on the old
   template, or see [the next section](#use-another-hostname-on-a-cluster-with-a-domain).

Suspend `petasus-git-server` 1.0.0 under **App Store Management > Stack Templates** so that new
stacks use `git-server`; stacks that run on it keep running.

## Use another hostname on a cluster with a domain

The built-in template does not allow it. Make a template of your own from it, without the `enum`
of `host`. The cluster administrator then assigns the hostname to the project, as for a cluster
without a domain, and also adds a listener for that hostname to the shared gateway, whose own
listeners serve only names under the domain.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The template is not in the App Store | The cluster has no shared gateway yet, or the App Store does not have the apps yet | Read the log of the newest job of the CronJob `kaas-catalog-templates` in `petasus-system`: it says why it skipped the template. |
| `host` is empty | The cluster had no domain when the template was made | Enter the assigned hostname. If the cluster has a domain now, see [When the cluster's domain changes](#when-the-clusters-domain-changes). |
| The task `route` fails with `Project git-server may not use <hostname>` | The hostname is not assigned to the project | Have the cluster administrator assign it, then retry the task. If the name is under an old domain, see [When the cluster's domain changes](#when-the-clusters-domain-changes). |
| The stack is healthy, but the hostname does not resolve | There is no DNS record yet | With ExternalDNS, wait several minutes, then ask the operator of the Service Hub. Otherwise, add the record yourself. |
| The hostname resolves, but HTTPS does not connect | The gateway serves no HTTPS for it | Set `scheme` to `http` in the stack's parameters. |
