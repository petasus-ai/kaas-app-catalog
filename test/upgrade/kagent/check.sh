api=http://kagent-controller:8083
up $api/health
probe curl -fsS $api/version | expect "\"kagent_version\":\"$APP_VERSION\""
# The agents, the app's own and the one made by hand, run with the version's image.
for agent in k8s-agent kept; do
  retry kubectl wait -n "$NAMESPACE" "agent/$agent" --for=condition=Ready --timeout=10s
  kubectl rollout status -n "$NAMESPACE" "deployment/$agent" --timeout=3m
  kubectl get deployment -n "$NAMESPACE" "$agent" -o 'jsonpath={.spec.template.spec.containers[*].image}' | expect ":$APP_VERSION"
done
probe curl -fsS -H 'X-User-ID: try@example.com' $api/api/sessions | expect 'A talk that stays'
# The tools of the cluster answer the controller.
retry kubectl wait -n "$NAMESPACE" remotemcpserver/kagent-tool-server --for=condition=Accepted --timeout=10s
kubectl get remotemcpserver kagent-tool-server -n "$NAMESPACE" -o 'jsonpath={.status.discoveredTools[*].name}' | expect k8s_get_resources
probe curl -fsS http://kagent-ui:8080/ | expect '<html'
