api=http://kagent-controller:8083
up $api/health
kubectl apply -n "$NAMESPACE" -f - <<'Y'
apiVersion: kagent.dev/v1alpha2
kind: Agent
metadata: {name: kept}
spec:
  type: Declarative
  description: Kept by the upgrade
  declarative:
    modelConfig: default-model-config
    systemMessage: You are here to be kept.
Y
retry kubectl wait -n "$NAMESPACE" agent/kept --for=condition=Ready --timeout=10s
probe curl -fsS -H 'X-User-ID: try@example.com' -H 'Content-Type: application/json' $api/api/sessions \
  -d "{\"agent_ref\":\"$NAMESPACE/kept\",\"name\":\"A talk that stays\"}" | expect 'A talk that stays'
