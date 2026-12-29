# Starts OpenSearch with one user, admin. The image's own way adds more users, whose passwords everybody
# knows, and certificates everybody has: here the one is written over, and the port they are for, that
# between the servers of a cluster, answers inside the container alone.
set -euo pipefail
cd /usr/share/opensearch

export OPENSEARCH_INITIAL_ADMIN_PASSWORD=$ADMIN_PASSWORD
# It writes into config, once per container.
if ! grep -q plugins.security config/opensearch.yml; then
  bash plugins/opensearch-security/tools/install_demo_configuration.sh -y -i -s > /dev/null
fi
hash=$(bash plugins/opensearch-security/tools/hash.sh -env ADMIN_PASSWORD | tail -n 1)
case $hash in
  '$2'*) ;;
  *) echo "No hash of the password: $hash" >&2; exit 1 ;;
esac
cat > config/opensearch-security/internal_users.yml <<END
_meta:
  type: internalusers
  config_version: 2
admin:
  hash: "$hash"
  reserved: true
  backend_roles: [admin]
END

unset ADMIN_PASSWORD OPENSEARCH_INITIAL_ADMIN_PASSWORD
export DISABLE_INSTALL_DEMO_CONFIG=true
exec ./opensearch-docker-entrypoint.sh opensearch \
  -Ediscovery.type=single-node \
  -Enetwork.host=0.0.0.0 \
  -Ehttp.port=9200 \
  -Etransport.host=127.0.0.1 \
  -Eplugins.security.ssl.http.enabled=false \
  -Enode.store.allow_mmap=false \
  -Ecluster.routing.allocation.disk.watermark.low=5gb \
  -Ecluster.routing.allocation.disk.watermark.high=3gb \
  -Ecluster.routing.allocation.disk.watermark.flood_stage=1gb
