#!/bin/sh
# Starts Sentinel once the server beside it runs, with the main server that one follows. Sentinel writes
# what it learns to its file, on the volume: its own id and the number of the last choice are kept.
set -eu
. /scripts/lib.sh
umask 077

until r=$(replication 127.0.0.1) && [ -n "$r" ]; do sleep 1; done
case "$r" in
  *role:master*) primary=$SELF ;;
  *) primary=$(echo "$r" | field master_host) ;;
esac

keep=
if [ -f "$CONF" ]; then
  keep=$(grep '^sentinel myid ' "$CONF" || true)
  if [ "$(own_view | cut -d' ' -f2)" = "$primary" ]; then
    keep="$keep
$(grep -E '^sentinel (current-epoch|config-epoch|leader-epoch) ' "$CONF" || true)"
  fi
fi
cat > "$CONF.new" <<EOF
port 26379
dir /data
requirepass $VALKEYCLI_AUTH
sentinel sentinel-pass $VALKEYCLI_AUTH
sentinel resolve-hostnames yes
sentinel announce-hostnames yes
sentinel announce-ip $SELF
sentinel announce-port 26379
sentinel monitor main $primary 6379 2
sentinel auth-pass main $VALKEYCLI_AUTH
sentinel down-after-milliseconds main $DOWN_AFTER
sentinel failover-timeout main $FAILOVER_TIMEOUT
sentinel parallel-syncs main 1
$keep
EOF
mv "$CONF.new" "$CONF"
echo "watching the main server $primary"
exec valkey-sentinel "$CONF"
