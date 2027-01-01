#!/usr/bin/env bash
# Asks every model of catalog/models through the gateway, and prints catalog/apis/<engine>-<version>.yaml: what is asked
# and what it shows is in check-apis.py. It needs Docker, 14 GB of memory and Hugging Face, and no GPU. A model that
# does not run on this processor is left out of the table, and named at the end of what it says.
#
#   go run ./hack/models -apis | hack/models/check-apis.sh > catalog/apis/vllm-<version>.yaml
#   go run ./hack/models -apis -engine llama-cpp | hack/models/check-apis.sh > catalog/apis/llama-cpp-<version>.yaml
#
# The models that llama.cpp runs are small enough to come whole, with their weights.
#
# Its first line of input has the engine's version and the gateway's image, and each other one a model. The images may
# come from a mirror: VLLM_CPU_IMAGE, LLAMA_CPP_IMAGE, LITELLM_IMAGE and POSTGRES_IMAGE. NAME is before each name it gives in Docker.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
name=${NAME:-check-apis}
read -r engine version gateway
vllm=${VLLM_CPU_IMAGE:-docker.io/vllm/vllm-openai-cpu:v$version}
llama=${LLAMA_CPP_IMAGE:-ghcr.io/ggml-org/llama.cpp:server-$version}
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
    if docker exec "$1" sh -c "if command -v curl; then curl -sf -m 5 http://127.0.0.1:$2$3; else python3 -c \"import urllib.request
urllib.request.urlopen('http://127.0.0.1:$2$3', timeout=5)\"; fi" >/dev/null 2>&1; then return; fi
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
if [ "$engine" = llama-cpp ]; then
  echo "# The models were whole, on a processor. hack/models/check-apis.py says what is asked."
else
  echo "# The models had random weights and a small part of their size, on a processor. hack/models/check-apis.py says"
  echo "# what that shows, and what only the test on a GPU does."
fi
printf 'engine: %s\nversion: %s\ngateway: %s\ndate: "%s"\nchecks:\n' "$engine" "$version" "${gateway##*:}" "$(date -u +%F)"
of() { printf '%s' "$REQUEST" | sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p"; }
serve() {
  if [ "$engine" = llama-cpp ]; then
    # shellcheck disable=SC2046  # Each argument is one word: --name=value, which llama-server wants as two.
    docker run -d --name "$name-model" --network "$name" --network-alias "$alias" --cpus "${CPUS:-4}" --memory "${MEMORY:-8g}" \
      -e URL="https://huggingface.co/$(of id)/resolve/$(of revision)/$(of file)" --entrypoint bash "$llama" -euc \
      'curl -fsSL --retry 5 -o /tmp/model.gguf "$URL"; exec /app/llama-server -m /tmp/model.gguf --host 0.0.0.0 --port 8000 --ctx-size 8192 --parallel 4 --kv-unified "$@"' \
      serve --threads "${CPUS:-4}" --alias "$(of id)" $(printf '%s' "$REQUEST" | sed 's/.*"args":\[\([^]]*\)\].*/\1/; s/[",]/ /g; s/=/ /g') >/dev/null
    return
  fi
  docker run -d --name "$name-model" --network "$name" --network-alias "$alias" --cpus "${CPUS:-4}" --memory "${MEMORY:-8g}" --shm-size 1g \
    -e REQUEST -e VLLM_CPU_OMP_THREADS_BIND=nobind -e OMP_NUM_THREADS="${CPUS:-4}" -e VLLM_NO_USAGE_STATS=1 \
    -v "$here/check-apis.py:/check-apis.py:ro" \
    --entrypoint python3 "$vllm" -P /check-apis.py serve >/dev/null
}

left=
while read -r REQUEST; do
  export REQUEST
  alias=$(of name)
  echo "== $alias" >&2
  serve
  if wait_for "$name-model" 8000 /health 900; then
    docker run --rm --name "$name-ask" --cpus 1 --memory 1g --network "$name" -e LITELLM_MASTER_KEY -e REQUEST -v "$here/check-apis.py:/check-apis.py:ro" \
      --entrypoint python3 "$litellm" -P /check-apis.py ask || { left="$left $alias"; docker logs --tail 200 "$name-model" >&2; }
  else
    left="$left $alias"
  fi
  docker rm -f "$name-model" >/dev/null
done
if [ -n "$left" ]; then echo "not in the table, as they do not run here:$left" >&2; fi
