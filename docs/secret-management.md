# Secret Management

The stack template `secret-management` gives a cluster one place for its secrets: OpenBao keeps
passwords, keys and certificates encrypted, with their earlier versions, and External Secrets
Operator copies them as Kubernetes Secrets into the projects you allow. OpenBao is an open source
fork of HashiCorp Vault, with much the same commands and API.

A cluster takes one, in the project `secret-management`.

This page is for the user who installs the stack and for the cluster administrator who decides
which projects may read the secrets.

## Install

You need the `cluster-admin` role in the cluster. If the cluster has no domain, the cluster
administrator first assigns a hostname to the project `secret-management`, as
[the Git server's guide](git-server.md#prepare-a-cluster-without-a-domain) says for `git-server`.

The cluster must not have External Secrets Operator yet, from the App Store or elsewhere: a cluster
takes one, and this stack brings its own.

1. In the top bar, click **App Store**, then the **Stacks** tab, and open **Secret Management**.
2. Click **Install Stack**, and enter a name and a workspace. If the project `secret-management`
   does not exist, the stack creates it in that workspace.
3. Check the parameters:

   | Parameter | Label | Value |
   |---|---|---|
   | `host` | Hostname | `secret-management.<domain>`, locked, on a cluster with a domain. Otherwise the assigned hostname. See [Which hostname it gets](git-server.md#which-hostname-it-gets). |
   | `scheme` | Protocol | Keep the default, unless you entered a hostname yourself: then use `http`, unless the administrator set up HTTPS for it. |
   | `storage` | Volume capacity | `5Gi` by default. It counts at the first install only: a later change does not resize the volume. |

4. Click **Next**, check the summary, and click **Install**.

The stack is ready when its four tasks, `openbao`, `external-secrets`, `store` and `route`, are
**Healthy**. `external-secrets` may take two minutes, as it waits for its own certificate. `store` is
healthy only once External Secrets has signed in to OpenBao.

Then [keep a copy of the unseal key](#keep-a-copy-of-the-unseal-key).

The outputs:

| Output | What it is |
|---|---|
| `url` | OpenBao's address |
| `adminSecret` | `secret-management/openbao-admin`, the Secret with the administrator's username and password |
| `unsealSecret` | `secret-management/openbao-unseal`, the Secret with the unseal key |
| `clusterURL` | `http://openbao.secret-management.svc:8200`, the address inside the cluster |
| `store` | `openbao`, the ClusterSecretStore that an ExternalSecret names |

## Sign in

Read the administrator's password:

```sh
kubectl get secret openbao-admin -n secret-management -o jsonpath='{.data.password}' | base64 -d; echo
```

Open `url`, choose the method **Username**, and sign in as `admin`. The administrator may do everything.
No one has a root token: OpenBao revoked its own after it set itself up.

The Secret holds the first password only: a password changed in OpenBao is not written back to it.

## Bring a secret into a project

This example takes a password from OpenBao to the project `shop`.

1. In OpenBao, open the secrets engine `secret`, and create a secret with the path `shop/db` and the
   keys `username` and `password`.
2. As the cluster administrator, allow the project:

   ```sh
   kubectl label namespace shop secret-management.petasus.io/allowed=true
   ```

3. In the project, create an ExternalSecret:

   ```yaml
   apiVersion: external-secrets.io/v1
   kind: ExternalSecret
   metadata:
     name: shop-db
     namespace: shop
   spec:
     refreshInterval: 1m
     secretStoreRef: {kind: ClusterSecretStore, name: openbao}
     target: {name: shop-db}
     dataFrom:
     - extract: {key: shop/db}
   ```

4. The Secret `shop-db` is there, with the keys `username` and `password`:

   ```sh
   kubectl get externalsecret,secret shop-db -n shop
   ```

Change the password in OpenBao, and the Secret follows within `refreshInterval`. A pod that takes it
as an environment variable gets the new value only when it restarts.

Deleting the ExternalSecret deletes its Secret.

## Who can read what

**An allowed project can read every secret in OpenBao's `secret`**, not only its own: all allowed
projects share one store. So allow only projects whose members may see them all. Whoever may change a
project's labels can allow it, and whoever may read a project's Secrets reads the copies there.

To give a project its own secrets and no others, do not label it. Give it a store of its own. For the
project `shop`, whose secrets are under `secret/shop/`:

1. Open a shell in OpenBao's pod, and sign in. It asks for the password.

   ```sh
   kubectl exec -it openbao-0 -n secret-management -- sh
   bao login -method=userpass username=admin
   ```

2. Make a policy, and a role that gives it to one service account of the project. Then forget the
   sign-in and leave.

   ```sh
   echo 'path "secret/data/shop/*" { capabilities = ["read"] }' | bao policy write shop -
   bao write auth/kubernetes/role/shop \
     bound_service_account_names=secret-reader bound_service_account_namespaces=shop \
     audience=openbao token_policies=shop token_ttl=1h
   rm ~/.vault-token
   exit
   ```

3. In the project, create the service account and a SecretStore:

   ```yaml
   apiVersion: v1
   kind: ServiceAccount
   metadata: {name: secret-reader, namespace: shop}
   ---
   apiVersion: external-secrets.io/v1
   kind: SecretStore
   metadata: {name: openbao, namespace: shop}
   spec:
     provider:
       vault:
         server: http://openbao.secret-management.svc:8200
         path: secret
         version: v2
         auth:
           kubernetes:
             mountPath: kubernetes
             role: shop
             serviceAccountRef: {name: secret-reader, audiences: [openbao]}
   ```

4. In the ExternalSecret, write `secretStoreRef: {kind: SecretStore, name: openbao}`.

## What the unseal key in the cluster means

OpenBao encrypts all it stores. After a restart it is sealed: it cannot read its own data until it
gets the unseal key. This stack keeps that key in the Secret `openbao-unseal`, beside OpenBao, so
that a restart needs no one. The price:

| | Protected? |
|---|---|
| The volume, its snapshots and OpenBao's own backups, without the Secret | Yes: they are of no use without the key |
| Someone who can read the Secrets of the project `secret-management` | **No.** The administrator's password is there too. |
| Someone who can read the cluster's etcd or its backups, or is root on a node that runs OpenBao | **No** |
| A backup that holds both the volume and the project's Secrets | **No**: it holds the lock and its key |

So give no one a role in the project `secret-management` who may not read all the secrets. For
production secrets, or where a rule asks for the key to be kept apart from the data,
[move the key to a key management service](#move-the-key-to-a-key-management-service).

### Keep a copy of the unseal key

**Without the key the data is lost**, and no one can make the key again. Save it once, after the first
install, in a safe place outside the cluster and apart from OpenBao's backups:

```sh
kubectl get secret openbao-unseal -n secret-management -o jsonpath='{.data.key}'; echo
```

This prints the key in base64. To put it back, before you install the stack again (the last two
commands let the stack take the Secret as its own):

```sh
kubectl create secret generic openbao-unseal -n secret-management \
  --from-file=key=<(printf %s '<the copy>' | base64 -d)
kubectl label secret openbao-unseal -n secret-management app.kubernetes.io/managed-by=Helm
kubectl annotate secret openbao-unseal -n secret-management \
  meta.helm.sh/release-name=openbao meta.helm.sh/release-namespace=secret-management
```

## Move the key to a key management service

OpenBao can ask a service outside the cluster to open its data, and no key stays in the cluster: the
transit engine of another OpenBao, or the service of a cloud (`awskms`, `azurekeyvault`, `gcpckms`,
`ocikms`), an HSM (`pkcs11`) or KMIP. OpenBao then needs the service at every start. If its key is
deleted, the data is lost.

These steps take the transit engine of another OpenBao, which must not run in this cluster. For the
others only the `seal` block and the credentials differ: see
[OpenBao's documentation](https://openbao.org/docs/configuration/seal/). OpenBao is down from step 5
to step 6. The Secrets in the projects stay.

1. On the other OpenBao, make a key and a token that may use only that key. The token has no parent and
   renews itself.

   ```sh
   bao secrets enable transit
   bao write -f transit/keys/secret-management
   bao policy write unseal-secret-management - <<'END'
   path "transit/encrypt/secret-management" { capabilities = ["update"] }
   path "transit/decrypt/secret-management" { capabilities = ["update"] }
   END
   bao token create -orphan -period=768h -policy=unseal-secret-management
   ```

2. Put the token in a Secret of the project:

   ```sh
   kubectl create secret generic openbao-transit -n secret-management --from-literal=token='<token>'
   ```

3. In a shell in OpenBao's pod, signed in as [above](#who-can-read-what), make recovery keys, which
   the move asks for. OpenBao has none yet, and shows them only once. With this command any three of
   the five are enough: give them to different people.

   ```sh
   bao operator rotate-keys -target=recovery -init -key-shares=5 -key-threshold=3
   ```

   Then [take a backup](#backup).

4. Make a template of your own: export `secret-management` from **App Store Management > Stack
   Templates**, delete `metadata.labels` and `metadata.annotations`, change `spec.name`, and replace
   the values of the task `openbao` with these. The old seal stays, disabled, for the move.

   ```yaml
   initialize:
     externalSecrets: {enabled: true}
   openbao:
     server:
       dataStorage: {size: "{{ .Values.storage }}"}
       extraSecretEnvironmentVars:
       - {envName: BAO_TOKEN, secretName: openbao-transit, secretKey: token}
       standalone:
         config: |
           ui = true
           listener "tcp" {
             tls_disable = 1
             address = "[::]:8200"
             cluster_address = "[::]:8201"
           }
           storage "raft" {
             path = "/openbao/data"
             node_id = "openbao-0"
           }
           seal "static" {
             disabled = "true"
             current_key_id = "1"
             current_key = "file:///openbao/unseal/key"
           }
           seal "transit" {
             address = "https://openbao.example.com"
             mount_path = "transit/"
             key_name = "secret-management"
           }
   ```

   Import the template and release it.

5. Delete the stack, and install one from your template. Its task `openbao` waits: OpenBao is sealed
   until the next step. If that takes more than 15 minutes, the task fails: retry it afterwards.
6. Give OpenBao three of the recovery keys, one with each command. After the last, `Sealed` is
   `false`, and the tasks become healthy.

   ```sh
   kubectl exec -it openbao-0 -n secret-management -- bao operator unseal -migrate
   ```

7. Make version `1.1.0` of your template: delete the block `seal "static"`, and add this at the top of
   the same values. Change the stack to that version.

   ```yaml
   unsealKey: {create: false}
   ```

8. Restart OpenBao, and check that it says `transit` and that `Sealed` is `false`:

   ```sh
   kubectl delete pod openbao-0 -n secret-management
   kubectl exec openbao-0 -n secret-management -- bao status
   ```

9. Delete the old key:

   ```sh
   kubectl delete secret openbao-unseal -n secret-management
   ```

   Backups from before the move still open with the old key, and only with it. Delete them, or keep a
   copy of the key for them outside the cluster.

From then on, a shell in the pod has the variable `BAO_TOKEN`, the token of the transit engine: run
`unset BAO_TOKEN` before you sign in.

## Backup

Take a snapshot of the data while OpenBao runs. In a shell in OpenBao's pod, signed in as
[above](#who-can-read-what):

```sh
bao operator raft snapshot save /tmp/openbao.snap
```

Then copy it out of the cluster, and delete it from the pod:

```sh
kubectl cp secret-management/openbao-0:/tmp/openbao.snap openbao.snap
kubectl exec openbao-0 -n secret-management -- rm /tmp/openbao.snap
```

To go back to it, copy it into the pod, sign in, and run `bao operator raft snapshot restore <file>`.
All that changed since is lost. The snapshot is encrypted: it opens only with the unseal key, or the
key management service, that OpenBao had when it was taken.

## When you delete the stack

These stay, and a new install under the same project picks them up:

- OpenBao's volume `data-openbao-0`, with all secrets, users and policies.
- The Secrets `openbao-unseal` and `openbao-admin`.
- The Secrets that External Secrets made in the projects, and the ExternalSecrets. They are no longer
  brought up to date until the stack is back.

To delete everything, delete the PVC and the two Secrets in the project `secret-management`. **This
cannot be undone.** To remove External Secrets wholly, delete its CRDs too: this deletes every
ExternalSecret in the cluster, and the Secrets made from them.

## Limits

- **One OpenBao server.** While it restarts, secrets cannot be read from it for some seconds. The
  Secrets in the projects stay.
- **Plain HTTP inside the cluster**, from the gateway and External Secrets to OpenBao. HTTPS ends at the
  gateway. Where the network inside the cluster is not trusted, encrypt it with the cluster's
  network plugin.
- **No audit log.** To keep one, add an `audit` block to OpenBao's settings in a template of your own.
- **OpenBao sets itself up once**, at its first start. Users, policies and roles are then changed in
  OpenBao, not in the stack.

## Troubleshooting

| What you see | Cause | What to do |
|---|---|---|
| The task `external-secrets` fails, and the error says that a CustomResourceDefinition `exists and cannot be imported` | The cluster has External Secrets Operator already, or the CRDs that an earlier install left | Delete the other operator, then [let the stack take over the CRDs](#take-over-the-crds-of-an-earlier-install). |
| An ExternalSecret says `SecretSyncedError` | The project has no label, or the path or the key does not exist in OpenBao | Run `kubectl describe externalsecret <name> -n <project>`. Check the project's label, and the path without `secret/` before it. |
| The task `store` is not healthy | External Secrets cannot sign in to OpenBao | See the pod `openbao-0`, and run `kubectl describe clustersecretstore openbao`. |
| `openbao-0` runs but is not ready, and `bao status` says `Sealed true` | The key in `openbao-unseal` is missing or not the one the data was made with, or the key management service does not answer | Put the copy of the key back, or see the pod's log. |
| `openbao-0` stops at the first install | A step of its own setup failed | Read its log. As there is no data yet, delete the stack and the PVC `data-openbao-0`, correct the values, and install again. |

### Take over the CRDs of an earlier install

The CRDs of External Secrets stay when its app or stack is deleted, and with them the stores, the
ExternalSecrets and their Secrets. Do not delete the CRDs, as that deletes all of these. Once the other
operator is gone, give the CRDs to this stack, and retry the task:

```sh
kubectl get crd -o name | grep 'external-secrets\.io$' | xargs -I{} kubectl annotate --overwrite {} \
  meta.helm.sh/release-name=external-secrets meta.helm.sh/release-namespace=secret-management
```

For the hostname, DNS, HTTPS and a change of the cluster's domain, see
[the Git server's guide](git-server.md#troubleshooting): the two templates handle them the same way.
