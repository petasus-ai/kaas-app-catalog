#!/bin/sh
# Before a pod stops: when it has the main server, another takes over first, without losing a write.
. /scripts/lib.sh

case "$(replication 127.0.0.1)" in *role:master*) ;; *) exit 0 ;; esac
for h in $(peers); do
  [ "$(ask "$h" 26379 sentinel failover main coordinated)" = OK ] || continue
  for _ in $(seq 30); do
    sleep 1
    case "$(replication 127.0.0.1)" in *role:slave*) sleep 2; exit 0 ;; esac
  done
  exit 0
done
exit 0
