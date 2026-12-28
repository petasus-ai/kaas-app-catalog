# File Sharing and Office

The stack template `file-sharing` gives a team a place for its files, with office documents that
several people edit at once in the browser:

- **Nextcloud** has the files, calendars and contacts, and shares them, on a route of the cluster's
  shared gateway.
- **Collabora Online** opens text documents, spreadsheets and presentations in Nextcloud's page.
- **SeaweedFS**, an S3 object store, holds the content of all files.
- **PostgreSQL** holds everything else: names, folders, users, shares. **Valkey** has the sessions and
  the locks.

Collabora Online here is CODE, its free development edition. Its maker recommends it for tests, homes and
small teams, not for production, and gives no support for it. For more, buy Collabora Online from
its maker and set its image.

A cluster takes one, in the project `file-sharing`.

This page is for the user who installs the stack.

## What the cluster needs

| What | How much |
|---|---|
| CPU and memory | 0.6 CPUs and 1.8 GiB requested; the memory limits add up to 9.8 GiB. Each open document takes 100 to 300 MiB of Collabora's 2 GiB. |
| Storage | 90 GiB by default, from the default storage class: 50 for the files, 10 for each of the three database servers, 10 for Nextcloud itself. |
| Nodes | Linux 5.13 or later with Landlock on, as in Ubuntu 22.04, Debian and RHEL 9.6. Collabora keeps documents apart with it, and does not start without it. |
| Internet | `github.com`, once, for Nextcloud's app for Collabora. See [without the Internet](#a-cluster-without-the-internet). |

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `file-sharing`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The template is in the App Store once the cluster has the app `cloudnative-pg`, the operator that runs the
stack's PostgreSQL: see [The database of a stack](postgresql.md#before-the-first-of-these-stacks).

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **File Sharing and Office**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `file-sharing` does not
   exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `file-sharing.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. It must be what the browser uses. |
   | `filesStorage` | File volume capacity | `50Gi` by default. It counts at the first install only: a later change does not resize the volume. |
   | `offline` | Offline | Off by default. For a cluster without the Internet. |
   | `officeAppURL` | Office app download URL | Keep the default on a cluster with the Internet. |
   | `dbReplicas` | Database replicas | `3` by default, or `1`. You can change it later. See [One server or three](postgresql.md#one-server-or-three). |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its six tasks are **Healthy**: `db`, `cache`, `s3` and `collabora` start
together, then come `nextcloud` and `route`. The first start copies Nextcloud to its volume, which takes
some minutes on slow storage.

## Sign in

Open the output `url`, and sign in with the username and password of the administrator:

```sh
kubectl get secret nextcloud-admin -n file-sharing -o jsonpath='{.data.username}' | base64 -d; echo
kubectl get secret nextcloud-admin -n file-sharing -o jsonpath='{.data.password}' | base64 -d; echo
```

The Secret holds the first password only: one changed in Nextcloud is not written back to it.

Nobody can sign up. Add people under **Accounts** in the menu at the top right.

## See the parts work together

1. In **Files**, click **New**, choose a new document, and give it a name. Collabora opens it. Type
   something: it is saved as you go, and when you close it.
2. Share the file with a second account, or with a link that allows editing, and open it there in another
   browser. Both see each other's changes at once.
3. See the content in S3. Every file is an object with a number for a name:

   ```sh
   kubectl port-forward -n file-sharing svc/files-s3 8333 &
   KEY=$(kubectl get secret files-s3 -n file-sharing -o jsonpath='{.data.accessKey}' | base64 -d)
   SECRET=$(kubectl get secret files-s3 -n file-sharing -o jsonpath='{.data.secretKey}' | base64 -d)
   AWS_ACCESS_KEY_ID=$KEY AWS_SECRET_ACCESS_KEY=$SECRET AWS_DEFAULT_REGION=us-east-1 \
     aws s3 ls s3://nextcloud --endpoint-url http://localhost:8333
   ```

Programs reach the files over WebDAV, at the output `webdavURL` with the username in place of `USER`. Make
a password for each under **Personal settings > Security**:

```sh
curl -u ada:<app password> -T report.odt https://file-sharing.<domain>/remote.php/dav/files/ada/report.odt
```

Nextcloud's apps for the desktop and for phones ask for the address in `url`.

In the template itself, see how the tasks fit together. The route sends the paths `/browser`,
`/hosting` and `/cool` to Collabora and the rest to Nextcloud, so one hostname and one certificate serve
both. Collabora fetches and saves documents by Nextcloud's Service inside the cluster, not by the
hostname, and opens the files of no other server.

## The files are in S3 from the start

Nextcloud has its files in the bucket as its primary storage. This cannot change later, in either
direction, and these follow from it:

- The bucket is Nextcloud's alone. Change nothing in it by other means. For files that other
  programs put into S3, turn on the app **External storage support** in Nextcloud and add a bucket of
  their own.
- The names and folders are in the database, and the keys of Nextcloud on its volume. Back up all three
  together: the PVCs `data-files-s3-0` and `nextcloud-files`, and the database `files-db`
  ([how](postgresql.md#backups)). Any one alone is of no use.

## A cluster without the Internet

Nextcloud's app for Collabora is not in Nextcloud's image. Download it on a machine with the
Internet, from the address that `officeAppURL` has by default, and put the file on a web server that the
cluster reaches, unchanged. At the install, enter its address in `officeAppURL`, and turn on `offline`.

If Nextcloud does not get the file, it runs without office documents, and tries again every 5
minutes. It needs the file once: after that the app is on the volume.

With `offline` on, Nextcloud has no app store. Another app goes to the volume by hand: unpack its package
into `custom_apps` of the container `php` of the Deployment `nextcloud`, and turn it on with
`php occ app:enable <app>` there.

## Delete it

Deleting the stack leaves the files, the database, Nextcloud's settings and the passwords in the
project `file-sharing`, and installing it again picks them up. To free the space, delete all PVCs and
Secrets there, and [the database](postgresql.md#after-you-delete-the-stack), which runs on until then. Do not delete only some of them: the parts do not work without each other.

## Limits

- One replica of each part but the database. A restart of Nextcloud or Collabora takes a minute or less, and a restart of Valkey
  signs everybody out.
- Nextcloud sends no mail until you give it a mail server, under **Administration settings > Basic
  settings**.
- An upload in one piece, as `curl` sends it, may be 1 GiB. The page and Nextcloud's apps send larger
  files in pieces.
- Each user may take all the space there is. Set quotas under **Accounts**.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| Documents download, or open as plain text, and there is no new document under **New** | Nextcloud has not got its app for Collabora | See `kubectl logs -n file-sharing deploy/nextcloud -c cron`. Correct `officeAppURL`. |
| **Document loading failed** | Collabora does not answer, or `scheme` or `host` is not what the browser uses | See that the pod of `collabora` is ready. Open the address in `url` exactly, and correct `scheme`. |
| The pod of `collabora` restarts, and its log speaks of Landlock | The node's kernel has no Landlock | Use a node with a kernel that has it. |
| **Access through untrusted domain** | The page was opened at another address | Open the address in `url`. |
| **Too many requests** or slow sign-in | Many failed sign-ins from one address | Wait, or run `php occ security:bruteforce:reset <address>` in the container `php`. |
| The pod of `nextcloud` does not start, and the log of `install` says it cannot change the storage | The values name another bucket than at the first install | Set it back. |
| The hostname does not resolve, or `route` fails | As for the Git server | See [its guide](git-server.md#troubleshooting). |
