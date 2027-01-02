# Backup and Restore

The console backs up the projects of a cluster, their PostgreSQL databases and the settings of the platform to an S3 storage outside the
cluster, and restores them from there: into the same cluster, or into a new one when the old one is lost.

It is in **Cluster Settings** > **Backup**. An older platform does not have the page:

```sh
kubectl get crd backuppolicies.backup.petasus.io
```

You need the role `cluster-admin` to make backups and to restore. Whoever may see the settings of the cluster sees the page without its
buttons. The storages are the platform administrator's to set.

## What is backed up with what

| What | With | When | Lost at worst |
|---|---|---|---|
| Projects: their Kubernetes objects, and the files of their volumes | The app `velero` | At the times of the schedule, at most once an hour | What changed since the last backup |
| What belongs to no project: roles, CRDs, the users, and the settings of the model service | The app `velero`, and the console itself | The same | The same |
| PostgreSQL databases | The app `cloudnative-pg`, and its plugin | All the time, and a whole copy at the times of the schedule | About 5 minutes |

A PostgreSQL database is not in the backup of its project. It needs a policy of its own, and the page says which databases have none.

Any other database, such as MariaDB or ClickHouse, is backed up as files, while it runs. It may have to repair itself after a restore, or
may not start from them at all. Use its own way of backing up as well.

## Before you begin

1. Install Velero. In **Backup** > **Protection Status**, a platform administrator clicks **Install Velero**. The console installs the newest
   version of the app `velero` into the project `velero` of the workspace `platform-services`, with the node agent that reads the volumes, and
   makes the project if it is missing. The page shows how far it is, and the notice disappears when Velero runs. Leave the bucket alone: the
   console sets it from the policy.

   **Velero can read and change everything in the cluster**, and so can the members of its project. Invite only administrators to it.

   If you install the app yourself, use a project of `platform-services`. If the page then says that Velero runs without its node agent, click
   **Turn On Node Agent**. If a stack or Helm installed Velero, set `velero.deployNodeAgent: true` there, and let the project run pods with root
   rights:

   ```sh
   kubectl label namespace <project> pod-security.kubernetes.io/enforce=privileged --overwrite
   ```

2. For databases, `cloudnative-pg` has to be there. It is, if a stack with a PostgreSQL database is.
3. Have a bucket in an S3 storage outside the cluster, with an access key that can read, write, list and delete. **A storage in the cluster is
   lost with it.**

## Set it up

1. In **Backup** > **Backup Storage**, add the storage. Several clusters can use one bucket, each with a directory of its own.
2. In **Backup Policies**, make a policy with the method **Projects and cluster**. For a cluster that you want back after it is lost, choose
   **All projects**, and back up the cluster-scoped objects too: the users, the workspaces and the settings are among them. The projects of the
   system, such as `petasus-system`, `kube-system` and `default`, are not in **All projects**, as every new platform has its own. If you keep
   something of yours in one, name the project in a policy.
3. Make a second one with the method **PostgreSQL databases**. For the databases of a stack, choose its project under **Projects with All
   Databases**, such as `llm-gateway`: databases that come later are in it too.
4. In **Backup Storage**, **download the recovery key**, and keep it outside the cluster. See below.
5. Wait until **Protection Status** says that the databases are protected, which takes some minutes as each of them restarts once. Then click
   **Back Up Now** for the policy of the projects: a backup from before that does not know where the databases are.
6. Restore something, before you need it.

A policy whose backup fails, or is late, raises an alert (`BackupFailed`, `BackupLate`), and so does a database whose changes do not reach the
storage (`DatabaseBackupProblem`).

### The recovery key

Passwords, access keys and certificates are Secrets in Kubernetes. The console encrypts them before they go to the storage, and has Velero encrypt
the files of volumes. The recovery key opens both.

**Without the recovery key, a lost cluster's Secrets and volumes cannot be restored**, not by us either. The LLM Gateway's keys, for example,
need the Secret `litellm`. The cluster keeps the key in the project `petasus-system`, which is lost with the cluster. The page says until you have
downloaded it, and then when it was last downloaded and by whom.

### Who can read the storage

| In the storage | Encrypted |
|---|---|
| Secrets, and the settings that only the platform may write | Yes, with the recovery key |
| The files of volumes | Yes, with a password made from the recovery key |
| **PostgreSQL databases** | **No** |
| **All other objects, such as ConfigMaps** | **No** |

Whoever can read the bucket can read what is not encrypted. Whoever can write into it can change what you restore. Keep its access key as you
keep the cluster's, and turn on the encryption of the storage itself if it has one.

## Restore

Every restore first shows a preview: what it makes, what is there already and is kept or replaced, and what is in its way. Nothing happens before
you confirm it. If the cluster changes in between, you see a new preview.

- **Existing objects are kept**, unless you choose **Replace**. Replacing changes objects to what the backup says. It deletes nothing that the
  backup does not have.
- **A volume that is there keeps its files in both cases.** To get back the files of a backup, restore the project under a new name, and copy
  them, or delete the volume first.
- **A database that is there is never changed.** Restore it under a new name.
- A project that has moved to another workspace since the backup is refused, as the members there would see what is restored. A new name helps: it is
  made in the workspace it was in.
- A project or a workspace that **only has the name** of the one in the backup is refused too: somebody has made it since. Restore the project under
  a new name, or choose another workspace for it. The members of that one see what is restored.

### One project, or a part of it

In **Backups and Restores**, click **Restore** in the menu of a backup, and choose the projects. With another name, a project is restored beside the
one that is there. The workloads then come without the app that made them: they run, but cannot be upgraded as an app. Look for what may
only run once, such as a consumer of a queue, before you do that.

### One database, to any moment

Click **Restore Database**. Choose the database, and the moment: the last one, or any after the end of its first whole copy. It becomes a new database
beside the old one, with the same passwords. Then change the app to the new address, `<new name>-rw.<project>.svc`.

### Into a new cluster

1. Install the platform, click **Install Velero** in **Backup**, and install `cloudnative-pg`, as above. **Make no workspaces and users by hand** that
   the lost cluster had: they would be others than those of the backup, and would get nothing of theirs.
2. In **Backup Storage**, add the storage with the directory of the lost cluster, and as **Read-only**, so that nothing there changes.
3. Click **Add Recovery Key**, and enter the lost cluster's key.
4. Wait a minute or two. Its backups come into **Backups and Restores**. Restore the last one, with all projects, volumes, databases and
   cluster-scoped objects.
5. See that all works, and do what a restore does not do ([below](#what-is-not-restored)). Then change the storage to be written, or add another
   one, and make policies.

If the new cluster is to go on with the backups of the old one in the same directory, tick **Use it for the backups of this cluster as well** when you
add the key. The old cluster must never run again then.

We measured this with the LLM Gateway, its database and one small volume, on a test cluster: the restore was done after about two minutes, and an API
key of the old cluster worked after about four. Large volumes and databases take as long as their files need to be copied.

### Whose things are whose

API keys, limits, usage and approved projects belong to a user, a workspace or a project itself, and not to its name. The restore makes these again,
and remembers which ones they were. So after a restore with the cluster-scoped objects:

- People see their old API keys, and the keys work. The limits hold, and the usage of the month goes on from where it was in the backup.
- The policies of the guardrails hold for the same workspaces, and what they found is in the database of the LLM Gateway, and comes back with it.
- An announced end of a model stays. If the model has ended, its callers may be told so once more.
- The projects that were approved for the gateway still are, and an approval of a model holds for the restored projects that it names.
- **A user, workspace or project that somebody has made under an old name gets nothing** of the old one's. The preview lists them.
- The user `admin` and the workspaces `system-workspace` and `platform-services` are in every cluster. Those of the new cluster take the place of those
  in the backup, once, and the preview says so. For this they need a mark that the installation gives them. One that was there before the platform
  gave the mark does not have it. If you are sure that it is the platform's own, give it the mark before you restore:

  ```sh
  kubectl annotate user.iam.kubesphere.io admin petasus.io/built-in=true
  kubectl annotate workspacetemplate platform-services petasus.io/built-in=true
  ```

**Restore the cluster-scoped objects with, or before, the LLM Gateway's database.** Without its users and workspaces, the gateway takes their API keys
for those of people who are gone, and deletes them within minutes. The preview warns of it.

A cluster that was restored can be lost and restored again: the people keep their keys. What does not work is to go **back** into the first cluster while
it still has its workspaces and users: they are not those of the second one's backup. Go back into a new cluster.

### What is not restored

| What | What to do |
|---|---|
| The storages for backups, records and usage, with their access keys, and the key that signs the exports of records | Set them up again. A new cluster must not write into the directory of the old one |
| Clusters that were joined | Join them again |
| The tokens of Slack apps, and other Secrets in projects of the system | Enter them again |
| Tokens of the console's own API | Make new ones |
| Requests to revoke somebody's keys, and starts of the model service: they are done once | **Revoke again** what was revoked after the last backup of the gateway's database: up to some minutes before the loss |
| Batch jobs, benchmarks, trials of models, and changes of a model's version that were under way | Start them again. A model whose version was being changed comes back as it was at the time, and the next change of its version cleans it up |
| The AI storage, with what it keeps of each workspace | Set it up again: the volume and its speed are others |
| Requests for a higher limit, open and decided | Ask again. The limits themselves are in the gateway's database, and come back |
| Incidents of GPUs | None: a new cluster finds its own |
| Approvals of models for projects that are not restored with them | Approve them again |
| Exports of records, health checks and support bundles | Make new ones |

The history of a model's versions is restored with its app, but not for an app that belongs to a stack.

## Good to know

- **What is not backed up:** the files of models, which are downloaded again, and volumes that are a directory of a node (`hostPath`, such as those of
  local-path-provisioner). The page says which projects have such volumes. To leave out another one, give its claim a label:

  ```sh
  kubectl label pvc <volume> -n <project> backup.petasus.io/volume=skip
  ```

- **Every restored volume is a new one.** One that was made by hand from a certain disk or share gets an empty volume of its storage class with the
  files of the backup, not the old disk.
- **The files are copied while the programs run.** No snapshot is taken of the volume.
- **Suspending** a policy stops its backups, and not the changes of its databases: without those, no moment after it could be restored.
- **Deleting** a policy ends the backups and removes the access key of the storage from the projects. What is in the storage stays until its retention
  period is over.
- **The access key of the storage is copied into the project of each database** that is backed up. The console refuses that where members of the project
  who are not administrators can read Secrets. Give such a project a storage with a key of its own.
- A database that has the app's own `backup` turned on ([Backups](../stacks/postgresql.md#backups)) keeps it, and a policy leaves it alone.
