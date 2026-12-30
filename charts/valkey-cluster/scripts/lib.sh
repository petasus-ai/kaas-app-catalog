# What the server, Sentinel and the hooks share. A server's name is the Service of its pod,
# <release>-0 to -2, whose address stays when the pod gets another.
SELF="$VALKEY_NAME-${HOSTNAME##*-}"
CONF=/data/sentinel.conf

peers() {
  for i in 0 1 2; do
    [ "$VALKEY_NAME-$i" = "$SELF" ] || echo "$VALKEY_NAME-$i"
  done
}
ask() { # host port command...: nothing, when there is no answer in time
  h=$1 p=$2; shift 2
  timeout 2 valkey-cli -h "$h" -p "$p" "$@" 2>/dev/null | tr -d '\r'
}
replication() { ask "$1" 6379 info replication; }
field() { sed -n "s/^$1://p"; }
# "<epoch> <host>" of what a pod's Sentinel holds as the main server.
sentinel_view() {
  ask "$1" 26379 sentinel primary main | awk '
    k == "ip" {h = $0} k == "config-epoch" {e = $0} {k = NR % 2 ? $0 : ""}
    END {if (h != "" && e != "") print e, h}'
}
# The same of the file this pod's Sentinel left on the volume.
own_view() {
  [ -f "$CONF" ] || return 0
  awk '$1 == "sentinel" && $2 == "monitor" {h = $4}
    $1 == "sentinel" && $2 == "config-epoch" {e = $4}
    END {if (h != "") print e + 0, h}' "$CONF"
}
# The main server, by name. In this order:
#  1. A server alone, of the app valkey or of replicas: 1. It is the one with the data, and gives no
#     name of its own, which a server of three does.
#  2. What the newest choice was, of the other Sentinels' and this volume's. Each choice has a
#     higher number (epoch) than the one before, so a pod that was away does not bring back an old one.
#  3. A server that says it is the main one.
#  4. The first, at the install.
find_primary() {
  main=
  for h in $(peers); do
    r=$(replication "$h")
    case "$r" in *role:master*) ;; *) continue ;; esac
    if [ -z "$(ask "$h" 6379 config get replica-announce-ip | sed -n 2p)" ]; then echo "$h"; return; fi
    main=${main:-$h}
  done
  view=$( { for h in $(peers); do sentinel_view "$h"; done; own_view; } | sort -rn | sed -n '1s/^[0-9]* //p')
  echo "${view:-${main:-$VALKEY_NAME-0}}"
}
