# WordPress

The stack template `wordpress` installs a WordPress site: MariaDB, then WordPress on nginx and
PHP-FPM. It needs no GPU, shared gateway, domain or Service Hub, only a default storage class and a
way to pull its three images. That also makes it a good first install on a new cluster.

A cluster takes one, in the project `wordpress`. For more sites, see
[More than one site](#more-than-one-site).

This page is for the user who installs the stack.

## Install

You need the `cluster-admin` role in the cluster.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open
   **WordPress (nginx, PHP, MariaDB)**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `wordpress` does not
   exist, the stack creates it in that workspace.
3. Check the parameters. The defaults work as they are:

   | Parameter | Label | Value |
   |---|---|---|
   | `access` | External access | `Auto` by default. See [Open the site](#open-the-site). |
   | `title` | Site title | The first install only. Change it later in WordPress. |
   | `adminEmail` | Administrator email | The first install only. Change it later in WordPress. |
   | `url` | Site URL | Leave it empty until the site has a name. See [Give the site a name](#give-the-site-a-name). |
   | `offline` | Offline | Turn it on if the cluster cannot reach the Internet. |
   | `siteStorage` | Site volume capacity | `10Gi` by default. The first install only: a later change does not resize the volume. |
   | `dbStorage` | Database volume capacity | `8Gi` by default. The first install only, as above. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its two tasks, `db` and `site`, are **Healthy**.

## Open the site

With `Auto`, the site takes the way that the cluster has:

| The cluster | The Service `wordpress` | Address |
|---|---|---|
| Is bound to a Service Hub | `LoadBalancer` | `http://<external IP address>/` |
| Is not | `NodePort` | `http://<IP address of any node>:<node port>/` |

Neither needs ExternalDNS or a DNS record. The output `access` says which one the site has. To see the
address, open the Service `wordpress` in the project `wordpress`, or run:

```sh
kubectl get service wordpress -n wordpress
kubectl get nodes -o wide
```

- `Auto` looks at each install and each change of the stack. On a cluster bound to a Service Hub
  later, the site keeps its node port until then.
- `LoadBalancer` without a Service Hub gets no address, and the stack does not become healthy.
- With `ClusterIP` the site is inside the cluster only. Open it with
  `kubectl port-forward -n wordpress service/wordpress 8080:80`, at `http://localhost:8080/`.

Read the administrator's password, and sign in at `/wp-admin/`:

```sh
kubectl get secret wordpress-admin -n wordpress -o jsonpath='{.data.username}' | base64 -d; echo
kubectl get secret wordpress-admin -n wordpress -o jsonpath='{.data.password}' | base64 -d; echo
```

The Secret holds the first password only: a password changed in WordPress is not written back to it.

These addresses are plain HTTP, so passwords cross the network unencrypted. For real use, give the
site a name with HTTPS.

## Give the site a name

On a cluster with the shared gateway `kubelb`:

1. In the project `wordpress`, create an HTTP route on that gateway, from the site's hostname to the
   Service `wordpress`, port 80. The hostname is `wordpress.<domain>` on a cluster with a domain, and
   otherwise one the cluster administrator assigned to the project, as
   [the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.
2. Open the site by that name.
3. In the stack's parameters, set `url` to that address, such as `https://wordpress.c1.example.org`,
   and `access` to `ClusterIP`, so that the route is the only way in.

## Know before you use it

- **nginx reads no `.htaccess`.** A plugin that writes its rules there, as some for caching, security
  and redirects do, works without those rules. Look for the plugin's instructions for nginx.
- **WordPress sends no mail by itself.** Install a plugin for SMTP and give it your mail server.
  Until then, a forgotten password cannot be reset by mail.
- **WordPress updates itself** on its volume. A new version of the catalog's app brings a new PHP and
  nginx, and leaves the site's WordPress as it is.
- **The site runs as one pod**, so a change of the stack or a restart stops it for a moment.

## Delete

Deleting the stack leaves the site's files, the database and the passwords in the project
`wordpress`, and installing the template again picks them up. To free the space, delete these there:

| What | Names |
|---|---|
| PVCs | `wordpress-site`, `data-wordpress-db-0` |
| Secrets | `wordpress-admin`, `wordpress-db` |

Delete all four or none. A site without its database's password does not start.

## More than one site

The template fixes its project, so a cluster takes one. For another site, install its two apps from the
App Store in a project of its own: first `mariadb`, then `wordpress`. In the values of `wordpress`, set
`database` to what the ConfigMap `<release>-connection` of `mariadb` says:

```yaml
database:
  host: <host>
  name: <database>
  username: <username>
  passwordSecret: {name: <passwordSecret>, key: password}
```
