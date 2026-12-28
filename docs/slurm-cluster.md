# Slurm Cluster

The stack template `slurm-cluster` installs Slurm, the scheduler for batch jobs: a login node to submit
jobs from, compute nodes that run them, and a MariaDB that keeps the records of past jobs. Every node is
a pod, run by Slinky's Slurm operator.

A cluster takes one, in the project `slurm-cluster`. It also takes one Slurm operator: if the app
`slurm-operator` is installed already, install the apps `mariadb` and `slurm` by themselves instead of the
stack.

This page is for the user who installs the stack or signs in to the login node.

## Install

You need the `cluster-admin` role in the cluster, and a default storage class.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Slurm Cluster**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `slurm-cluster` does not
   exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `username` | Username | The user who submits jobs. Not `root`, `slurm` or `nobody`. |
   | `sshPublicKey` | SSH public key | The user's public key, one line. Empty, nobody signs in over SSH. |
   | `access` | External access | How SSH reaches the login node: `ClusterIP` by default, `LoadBalancer` on a cluster with a Service Hub, or `NodePort`. |
   | `nodes` | Compute nodes | `1` by default. Each runs on a Kubernetes node of its own: one too many stays pending. You can change it later. |
   | `cpusPerNode`, `memoryPerNode` | CPUs, Memory per compute node | `2` and `4Gi` by default, reserved for the compute node. |
   | `gpusPerNode` | GPUs per compute node | `0` by default. See [GPUs](#gpus). |
   | `sharedStorageClass` | Storage class of shared home directories | See [Home directories](#home-directories). It cannot be changed after the install. |
   | `homeStorage` | Home volume capacity | `10Gi` by default. It counts at the first install only. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its three tasks, `db`, `operator` and `slurm`, are **Healthy**. The nodes need a
minute or two more.

If your administrator set the Pod Security level `restricted` on projects, the login and compute nodes
cannot start. They run as root, to start each job as its user, and need the level `baseline`:

```bash
kubectl label namespace slurm-cluster pod-security.kubernetes.io/enforce=baseline --overwrite
```

A cluster that sets no level needs nothing.

## Sign in

There are no passwords.

- **With kubectl**, run the command in the output `signIn`:

  ```bash
  kubectl -n slurm-cluster exec -it deploy/slurm-login-main -c login -- su - user
  ```

- **In the console**, open the terminal of the pod `slurm-login-main-...`, container `login`, and enter
  `su - user`. The terminal itself is root's.
- **Over SSH**, with your key. With `LoadBalancer`, the address is the external IP address of the Service
  `slurm-login-main`. With `NodePort`, it is a node's IP address and the Service's node port. With
  `ClusterIP`, forward a port first:

  ```bash
  kubectl -n slurm-cluster port-forward svc/slurm-login-main 2222:22
  ssh -p 2222 user@127.0.0.1
  ```

  When the stack is installed again, the login node has a new host key, and `ssh` warns of it: remove the
  old one with `ssh-keygen -R`.

## Run a first job

On the login node:

```bash
sinfo                       # the compute nodes: idle
srun hostname               # a command on a compute node: node-0
sbatch --wrap="sleep 20; hostname"
squeue                      # the job runs or waits
sacct -X                    # every job so far, from MariaDB
```

A script says what it needs in its first lines:

```bash
cat > hello.sh <<'END'
#!/bin/bash
#SBATCH --job-name=hello
#SBATCH --cpus-per-task=1
#SBATCH --mem=500M
#SBATCH --output=hello-%j.txt
echo "Job $SLURM_JOB_ID on $(hostname)"
END
sbatch hello.sh
```

With shared home directories, read the result with `cat hello-*.txt`. Without them, it is on the
compute node: `srun -w node-0 cat hello-2.txt`, with the job's own number.

A job that asks for no memory gets 1 GiB for each CPU. One that uses more memory than it asked for is
ended within half a minute.

To add compute nodes, change the parameter `nodes` of the stack. When you lower it, the
nodes without jobs go first, and a node with a job goes when the job has ended.

## Home directories

- **Shared**: set `sharedStorageClass` to a storage class that offers `ReadWriteMany`, such as NFS, VAST
  Data or DDN EXAScaler. The login node and every compute node then have the same `/home`. Use this for
  real work, and for any job on more than one node.
- **Not shared**: leave it empty. The login node keeps its `/home` on a volume. A compute node makes an
  empty home directory for a job's user, and loses it when its pod restarts. `sbatch` still works, as
  Slurm takes the script along, but a job does not see your files.

## GPUs

Set `gpusPerNode` to the number of GPUs of a Kubernetes node: all of them. Slurm finds the GPUs in the
driver's list, which may show those of the whole node. The cluster needs NVIDIA's DRA driver or device plugin. Then:

```bash
srun --gres=gpu:1 nvidia-smi -L
```

Slurm tells each job its GPUs in `CUDA_VISIBLE_DEVICES`. Nothing stops a job from using the others of the
node, see [Limits](#limits).

## More users

Users are made on the login node only, without LDAP or SSSD: Slurm carries the user's name and number with
each job. The stack has one user. For more, [export and import a copy of the template](three-tier-web-app.md#run-your-own-application)
with the users listed in the task `slurm`:

```yaml
users:
- {name: alice, uid: 10001, sshKeys: ["ssh-ed25519 AAAA..."]}
- {name: bob, uid: 10002, sshKeys: ["ssh-ed25519 AAAA..."]}
```

Give each a number of their own, 1000 or more, and never give it to someone else later: the files belong to
the number. A change reaches the login node in a minute or two, without ending sessions. A user who
is taken off the list cannot sign in any more, and their home directory stays.

There is no `sudo`. An administrator works from the pod's terminal, as root: `scontrol`, `sacctmgr`.

## The software of the nodes

The compute nodes run Slinky's image `slurmd`, Ubuntu 26.04 with Slurm and little else. Put software in
the shared home directories, or make your own image from it and set it in a copy of the template, as
`slurm.nodesetDefaults.slurmd.image`, and `slurm.loginsetDefaults.login.image` for the login node.

## REST API

The output `restURL` is the address of Slurm's REST API inside the cluster. It takes a token in the header
`X-SLURM-USER-TOKEN`. Only an administrator can make one, for Slurm's own user, who may do anything in the
Slurm cluster:

```bash
kubectl -n slurm-cluster exec slurm-controller-0 -c slurmctld -- scontrol token lifespan=3600
```

## What stays

Deleting the stack ends the jobs. These stay in the project `slurm-cluster`, and installing the stack again
picks them up:

| What | Where |
|---|---|
| The home directories of the login node | The PVC `slurm-home` |
| The records of past jobs | The PVC `data-slurm-db-0` and the Secret `slurm-db` |
| The controller's state, with the job numbers | The PVC `statesave-slurm-controller-0` |
| The keys the nodes trust each other by | The Secrets `slurm-auth-slurm` and `slurm-auth-jwt` |

Delete them there to free the space. The operator's CRDs stay in the cluster too. Files a job left on a
compute node, outside a shared `/home`, are gone.

## Limits

- **Jobs of one node are not walled off from each other.** Slurm hands out no more cores, memory and GPUs
  than a node has, but a job can use its neighbour's cores and see its GPUs. The kernel would enforce it if
  the compute nodes were privileged containers, which are as good as root on the Kubernetes node, so the stack
  does not do that. The app `slurm` says how, under "Limits of jobs" in its values.
- **One login node, one controller, one database.** When a Kubernetes node fails, its pods start elsewhere,
  if their volumes can follow. A restart of the controller does not end running jobs. A restart of a
  compute node does.
- **No InfiniBand or RDMA** is set up.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| A pod `slurm-worker-node-...` stays **Pending** | No Kubernetes node is left with the CPUs, memory or GPUs, or every node has a compute node already | Lower `nodes`, `cpusPerNode`, `memoryPerNode` or `gpusPerNode`. |
| The pods `slurm-login-main-...` and `slurm-worker-node-...` are never made | The project's Pod Security level is `restricted` | Set `baseline`, see [Install](#install). |
| A job stays in `squeue` with `(Resources)` | The nodes are taken | Wait, or raise `nodes`. |
| `Requested node configuration is not available` | The job asks for more than any node has | Ask for less, or raise the parameters. |
| `sinfo` shows a node `drain` or `down` | `sinfo -R` says why | After the cause is gone, as root: `scontrol update nodename=node-0 state=resume`. |
| `ssh` says `Permission denied (publickey)` | The key is not the one in `sshPublicKey`, or it was changed less than two minutes ago | Correct the parameter and wait. |
| The task `slurm` fails and says the volume `slurm-home` lacks an access mode | `sharedStorageClass` was changed after the install | Set it back, or copy your files out and delete the PVC `slurm-home`. |
