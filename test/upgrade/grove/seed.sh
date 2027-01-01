set_of() { kubectl apply -n "$NAMESPACE" -f - <<Y
apiVersion: grove.io/v1beta1
kind: PodCliqueSet
metadata: {name: $1}
spec:
  replicas: 1
  template:
    cliques:
    - name: worker
      spec:
        roleName: worker
        replicas: 2
        minAvailable: 2
        podSpec:
          containers:
          - name: worker
            image: $(kubectl get pod -n "$NAMESPACE" probe -o 'jsonpath={.spec.containers[0].image}')
            command: [sleep, "86400"]
            resources: {requests: {cpu: 10m, memory: 16Mi}}
Y
}
retry set_of kept
retry kubectl wait -n "$NAMESPACE" podcliqueset/kept --for=jsonpath='{.status.availableReplicas}'=1 --timeout=10s
kubectl create configmap pods -n "$NAMESPACE" --from-literal=uids="$(kubectl get pods -n "$NAMESPACE" -l app.kubernetes.io/part-of=kept -o 'jsonpath={.items[*].metadata.uid}')"
