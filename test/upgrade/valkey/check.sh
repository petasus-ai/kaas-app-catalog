v() { in_pod valkey-0 env REDISCLI_AUTH="$(secret valkey password)" valkey-cli "$@"; }
pong() { v PING | grep -q PONG; }
retry pong
v GET kept | expect "by the upgrade"
v ZSCORE kept-set member | expect 7
v INFO server | expect "valkey_version:$APP_VERSION"
v SET "new-$PHASE" 1 | expect OK
# Without the password there is no way in.
in_pod valkey-0 env -u VALKEYCLI_AUTH valkey-cli GET kept 2>&1 | expect NOAUTH
