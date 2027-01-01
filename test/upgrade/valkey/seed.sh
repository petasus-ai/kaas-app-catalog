v() { in_pod valkey-0 env REDISCLI_AUTH="$(secret valkey password)" valkey-cli "$@"; }
pong() { v PING | grep -q PONG; }
retry pong
v SET kept "by the upgrade" | expect OK
v ZADD kept-set 7 member | expect 1
