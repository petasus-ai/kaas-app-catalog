available() { kubectl wait -n "$NAMESPACE" podcliqueset/kept --for=jsonpath='{.status.availableReplicas}'="$1" --timeout=10s; }
pods() { kubectl get pods -n "$NAMESPACE" -l app.kubernetes.io/part-of=kept "$@"; }

retry available 1
if [ "$(pods -o 'jsonpath={.items[*].metadata.uid}')" != "$(kubectl get configmap pods -n "$NAMESPACE" -o 'jsonpath={.data.uids}')" ]; then
  echo "::warning::grove: the upgrade replaced the pods of a set that was running"
fi
# This version's operator makes pods, and takes them away.
kubectl scale -n "$NAMESPACE" podcliqueset/kept --replicas=2
retry available 2
pods -o name | wc -l | tr -d ' ' | expect 4
kubectl scale -n "$NAMESPACE" podcliqueset/kept --replicas=1
two() { [ "$(pods -o name | wc -l | tr -d ' ')" = 2 ]; }
retry two
# Its webhook refuses a set that cannot be.
if kubectl patch podcliqueset kept -n "$NAMESPACE" --type=json --dry-run=server \
  -p '[{"op":"replace","path":"/spec/template/cliques/0/spec/minAvailable","value":9}]' 2>&1; then
  echo "the webhook let a set with more pods needed than there are" >&2
  exit 1
fi
