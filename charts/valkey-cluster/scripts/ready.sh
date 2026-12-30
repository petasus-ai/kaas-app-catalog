#!/bin/sh
# Ready: the main server when it answers, a copy when it has caught up. A copy whose main server is
# down is ready too: it may be the next.
. /scripts/lib.sh

r=$(replication 127.0.0.1)
case "$r" in
  *role:master*|*master_link_status:up*) exit 0 ;;
  *role:slave*) [ -z "$(replication "$(echo "$r" | field master_host)")" ] ;;
  *) exit 1 ;;
esac
