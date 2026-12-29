# Waits for the databases, writes RAGFlow's configuration with the passwords of the Secrets, and starts
# the server. The image's own entrypoint writes into the image's directories, which takes root, and
# knows SeaweedFS only by MinIO's port.
set -euo pipefail

wait_for() {
  for _ in $(seq 120); do
    if (exec 3<>"/dev/tcp/$1/$2") 2>/dev/null; then return 0; fi
    echo "Waiting for $1:$2"
    sleep 5
  done
  echo "$1:$2 does not answer" >&2
  exit 1
}
wait_for "$DB_HOST" "$DB_PORT"
wait_for "$CACHE_HOST" "$CACHE_PORT"
wait_for 127.0.0.1 4222

address=${OPENSEARCH_URL#*://}
address=${address%%/*}
case $address in
  *:*) wait_for "${address%:*}" "${address##*:}" ;;
esac
if [ -n "$S3_WAIT" ]; then wait_for "${S3_WAIT%:*}" "${S3_WAIT##*:}"; fi

# A YAML string with whatever is in it.
q() { local s=${1//\'/\'\'}; printf "'%s'" "$s"; }

umask 077
cat > /run/ragflow/service_conf.yaml <<END
general:
  mode: release
  database: mysql
  doc_engine: opensearch
  storage_engine: s3
  cache_engine: kvrocks
  queue_engine: nats
api:
  host: 127.0.0.1
  http_port: 9380
admin:
  host: 127.0.0.1
  http_port: 9381
mysql:
  name: $(q "$DB_NAME")
  user: $(q "$DB_USER")
  password: $(q "$DB_PASSWORD")
  host: $(q "$DB_HOST")
  port: $DB_PORT
  max_connections: 100
  stale_timeout: 300
  max_allowed_packet: 1073741824
s3:
  access_key: $(q "$S3_ACCESS_KEY")
  secret_key: $(q "$S3_SECRET_KEY")
  region_name: $(q "$S3_REGION")
  endpoint_url: $(q "$S3_ENDPOINT")
  bucket: $(q "$S3_BUCKET")
  signature_version: v4
  addressing_style: path
os:
  hosts: $(q "$OPENSEARCH_URL")
  username: $(q "$OPENSEARCH_USERNAME")
  password: $(q "$OPENSEARCH_PASSWORD")
  insecure_skip_verify: $OPENSEARCH_INSECURE
kvrocks:
  db: 1
  username: ''
  password: $(q "$CACHE_PASSWORD")
  host: $(q "$CACHE_HOST:$CACHE_PORT")
nats:
  host: 127.0.0.1
  port: 4222
ingestor:
  host: 127.0.0.1
  port: 9383
  mq_type: nats
  concurrent_workers: $INGESTION_WORKERS
file_syncer:
  host: 127.0.0.1
  port: 9384
otel:
  enable: false
log:
  level: $LOG_LEVEL
END

cd /ragflow
exec bin/ragflow_server -f /run/ragflow/service_conf.yaml
