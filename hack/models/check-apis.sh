#!/usr/bin/env bash
# Asks every model of catalog/models through the gateway, and prints catalog/apis/vllm-<version>.yaml: what is asked
# and what it shows is in check-apis.py. It needs Docker, 14 GB of memory and Hugging Face, and no GPU. A model that
# does not run on this processor is left out of the table, and named at the end of what it says.
#
#   go run ./hack/models -apis | hack/models/check-apis.sh > catalog/apis/vllm-<version>.yaml
#
# Its first line of input has the engine's version and the gateway's image, and each other one a model. The images may
# come from a mirror: VLLM_CPU_IMAGE, LITELLM_IMAGE and POSTGRES_IMAGE. NAME is before each name it gives in Docker.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
name=${NAME:-check-apis}
read -r engine version gateway
vllm=${VLLM_CPU_IMAGE:-docker.io/vllm/vllm-openai-cpu:v$version}
litellm=${LITELLM_IMAGE:-$gateway}
postgres=${POSTGRES_IMAGE:-docker.io/library/postgres:17-alpine}
export LITELLM_MASTER_KEY="sk-$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"

clean() {
  docker rm -f "$name-db" "$name-gateway" "$name-model" "$name-ask" >/dev/null 2>&1 || true
  docker network rm "$name" >/dev/null 2>&1 || true
  rm -rf "$config"
}
config=$(mktemp -d)
chmod 755 "$config"
trap clean EXIT

# As charts/litellm has it, but for what these calls have nothing to do with.
cat > "$config/config.yaml" <<'YAML'
general_settings:
  master_key: os.environ/LITELLM_MASTER_KEY
  store_model_in_db: true
model_list: []
YAML
chmod 644 "$config/config.yaml"

wait_for() { # container, port, path, seconds
  for _ in $(seq "$4"); do
    if docker exec "$1" python3 -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:$2$3', timeout=5)" >/dev/null 2>&1; then return; fi
    if [ "$(docker inspect -f '{{.State.Running}}' "$1")" != true ]; then break; fi
    sleep 1
  done
  docker logs --tail 200 "$1" >&2
  return 1
}

docker network create "$name" >/dev/null
docker run -d --name "$name-db" --cpus 1 --memory 1g --network "$name" --network-alias db -e POSTGRES_USER=litellm -e POSTGRES_DB=litellm \
  -e POSTGRES_HOST_AUTH_METHOD=trust "$postgres" >/dev/null
until docker exec "$name-db" pg_isready -h 127.0.0.1 -U litellm >/dev/null 2>&1; do sleep 1; done
of_gateway=(-e LITELLM_MASTER_KEY -e DATABASE_HOST=db -e DATABASE_PORT=5432 -e DATABASE_NAME=litellm -e DATABASE_USER=litellm
  -e DATABASE_PASSWORD=none -e LITELLM_OFFLINE_MODE=true -e LITELLM_TELEMETRY_DISABLED=true)
docker run --rm --name "$name-gateway" --cpus 2 --memory 3g --network "$name" "${of_gateway[@]}" "$litellm" migrations >&2
docker run -d --name "$name-gateway" --cpus 2 --memory 3g --network "$name" --network-alias gateway "${of_gateway[@]}" -e DISABLE_SCHEMA_UPDATE=true \
  -v "$config:/etc/litellm:ro" "$litellm" proxy --port 4000 --config /etc/litellm/config.yaml >/dev/null
wait_for "$name-gateway" 4000 /health/readiness 180

echo "# Which of the gateway's APIs each model of catalog/models answers to: make check-apis. Do not edit it."
echo "# The models had random weights and a small part of their size, on a processor. hack/models/check-apis.py says"
echo "# what that shows, and what only the test on a GPU does."
printf 'engine: %s\nversion: %s\ngateway: %s\ndate: "%s"\nchecks:\n' "$engine" "$version" "${gateway##*:}" "$(date -u +%F)"
left=
while read -r REQUEST; do
  export REQUEST
  alias=$(printf '%s' "$REQUEST" | sed 's/.*"name":"\([^"]*\)".*/\1/')
  echo "== $alias" >&2
  docker run -d --name "$name-model" --network "$name" --network-alias "$alias" --cpus "${CPUS:-4}" --memory "${MEMORY:-8g}" --shm-size 1g \
    -e REQUEST -e VLLM_CPU_OMP_THREADS_BIND=nobind -e OMP_NUM_THREADS="${CPUS:-4}" -e VLLM_NO_USAGE_STATS=1 \
    -v "$here/check-apis.py:/check-apis.py:ro" \
    --entrypoint python3 "$vllm" -P /check-apis.py serve >/dev/null
  if wait_for "$name-model" 8000 /health 900; then
    docker run --rm --name "$name-ask" --cpus 1 --memory 1g --network "$name" -e LITELLM_MASTER_KEY -e REQUEST -v "$here/check-apis.py:/check-apis.py:ro" \
      --entrypoint python3 "$litellm" -P /check-apis.py ask || { left="$left $alias"; docker logs --tail 200 "$name-model" >&2; }
  else
    left="$left $alias"
  fi
  docker rm -f "$name-model" >/dev/null
done
if [ -n "$left" ]; then echo "not in the table, as they do not run here:$left" >&2; fi
