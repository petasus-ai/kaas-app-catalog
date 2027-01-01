# The models' key, which the app expects to be there. No model is asked anything.
kubectl create secret generic kagent-models -n "$NAMESPACE" --from-literal=api-key=none
