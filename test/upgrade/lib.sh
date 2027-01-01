# What hack/try-upgrade puts before each script. NAMESPACE is the app's project, RELEASE its name, PHASE is old
# before the upgrade and new after it, and APP_VERSION is the appVersion of the chart that is installed then.
set -euo pipefail

# probe runs a command in the pod probe, which has curl and sh, in the app's project.
probe() { kubectl exec -i -n "$NAMESPACE" probe -- "$@"; }

# secret prints a key of a Secret of the project.
secret() { kubectl get secret -n "$NAMESPACE" "$1" -o "go-template={{index .data \"$2\" | base64decode}}"; }

# expect fails unless the text on its input has the words.
expect() {
  local text
  text=$(cat)
  if [[ "$text" != *"$1"* ]]; then
    echo "expected: $1" >&2
    echo "got: ${text:0:2000}" >&2
    return 1
  fi
  echo "ok: $1"
}

# retry runs a command until it succeeds, for two minutes.
retry() {
  for _ in $(seq 24); do
    "$@" && return 0
    sleep 5
  done
  echo "still fails after two minutes: $*" >&2
  return 1
}

# up waits until an address answers: a Service takes a moment to send to a pod that is ready.
up() { retry probe curl -fsS -o /dev/null --max-time 10 "$1"; }

# in_pod runs a command in a pod of the project, such as the app's own client.
in_pod() { local pod=$1; shift; kubectl exec -i -n "$NAMESPACE" "$pod" -- "$@"; }
