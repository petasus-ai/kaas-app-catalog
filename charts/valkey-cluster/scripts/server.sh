#!/bin/sh
# Starts the server, as the main one or as a copy of it.
set -eu
. /scripts/lib.sh

while :; do
  primary=$(find_primary)
  # A main server whose volume is gone must not start empty: the others would copy the emptiness. They
  # choose another in seconds; until then this one waits.
  if [ "$primary" = "$SELF" ] && [ ! -d /data/appendonlydir ]; then
    alive=
    for h in $(peers); do [ -z "$(replication "$h")" ] || alive=$h; done
    if [ -n "$alive" ]; then
      echo "$SELF is the main server and has no data, and $alive answers: waiting for the others to choose"
      sleep 2
      continue
    fi
  fi
  break
done

echo "the main server is $primary"
set --
[ "$primary" = "$SELF" ] || set -- --replicaof "$primary" 6379
exec valkey-server --dir /data --save "" --appendonly yes \
  --maxmemory "$VALKEY_MAXMEMORY" --maxmemory-policy "$VALKEY_MAXMEMORY_POLICY" \
  --requirepass "$VALKEYCLI_AUTH" --primaryauth "$VALKEYCLI_AUTH" \
  --replica-announce-ip "$SELF" --replica-announce-port 6379 \
  --min-replicas-to-write 1 --min-replicas-max-lag 10 "$@"
