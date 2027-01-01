# The runner that tries the apps

The workflow [try.yml](../../.github/workflows/try.yml) upgrades apps on a KaaS cluster that is there for nothing else
([how](../../test/upgrade/README.md)). Its runner is a pod of that cluster, so GitHub holds no key of the cluster, and nothing has to
reach it from outside: the runner asks GitHub for its work.

**Keep nothing of worth in the cluster.** The code of a pull request runs there with all rights. So the workflow runs only for the
branches of Renovate and when somebody starts it. [runner.yaml](runner.yaml) keeps the runner and the apps from the private
networks around the cluster. That stops a mistake, not somebody who means it: the runner could take the rule away.

To set it up, in a new KaaS cluster with Cilium (3 nodes of 8 vCPUs and 16 GB or more, amd64, as some images have no other kind):

```sh
export KUBECONFIG=<the cluster's file>
kubectl annotate namespace kube-system catalog.petasus.io/try-upgrade=true
kubectl create namespace try-runner
gh api -X POST repos/petasus-ai/kaas-app-catalog/actions/runners/registration-token -q .token |
  tr -d '\n' | kubectl create secret generic registration -n try-runner --from-file=token=/dev/stdin
kubectl apply -f deploy/try-runner/runner.yaml
kubectl rollout status deployment/runner -n try-runner
kubectl delete secret registration -n try-runner    # once it is Idle in Settings, Actions, Runners
```

It keeps its registration on its volume. GitHub removes a runner that it has not heard of for 14 days: then delete the
volume's claim and the Deployment, and do it again.
