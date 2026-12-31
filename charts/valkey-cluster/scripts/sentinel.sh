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

# Sentinel can run in circles for ever, with a whole core, while it answers and does its work. It happens after it
# connects to a pod that its Service does not know yet: kube-proxy refuses the first packet with an ICMP error and
# lets the second through. Linux keeps the error on the connection, epoll reports it without end, and Sentinel
# (libvalkey, in 9.2.2) neither reads it nor gives the connection up. It needs 1 % of a core, so from 20 % on it is
# told its passwords again: that closes its connections, to the servers and to the other Sentinels, and it makes
# new ones within a second or two. It does not start again, and forgets nothing. While a Service has no pod at
# all it may not help, so the next time is a minute later.
# A release of Valkey with a newer libvalkey needs none of this (valkey-io/valkey#4766).
ticks() { awk '{print $14 + $15}' /proc/1/stat; } # Sentinel is process 1; 100 ticks are a second of a core
unstick() {
  wait=10 before=$(ticks)
  while sleep $wait; do
    now=$(ticks)
    if [ $((now - before)) -lt $((20 * wait)) ]; then
      wait=10
    else
      echo "Sentinel used $(((now - before) / wait)) % of a core: it connects anew"
      timeout 5 valkey-cli -p 26379 >/dev/null <<EOF || true
sentinel config set sentinel-pass $VALKEYCLI_AUTH
sentinel set main auth-pass $VALKEYCLI_AUTH
EOF
      wait=60 now=$(ticks)
    fi
    before=$now
  done
}

echo "watching the main server $primary"
unstick &
exec valkey-sentinel "$CONF"
