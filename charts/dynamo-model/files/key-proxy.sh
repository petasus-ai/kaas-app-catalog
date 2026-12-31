#!/bin/sh
# Starts HAProxy with the SHA-256 of the keys it lets in, and gives it those of new keys while it runs: no
# connection ends for that. The keys themselves are in no argument, no variable and no setting.
#   /keys/api-key            the key
#   /keys/api-key-previous   one more that is let in, for the time of a change; may be missing
set -eu
keys=/keys
run=/run/key-proxy

say() { echo "key-proxy: $*"; }

# As HAProxy's converter hex writes it. A key of nothing, or a short one, is none.
sum() {
  tr -d '\r\n' < "$keys/$1" | grep -Eq '^[!-~]{8,}$' || return 1
  tr -d '\r\n' < "$keys/$1" | sha256sum | cut -c1-64 | tr a-f A-F
}

sums() {
  key=$(sum api-key) || return 1
  previous=none
  if [ -e "$keys/api-key-previous" ]; then
    previous=$(sum api-key-previous) || previous=none
  fi
  echo "$key $previous"
}

if ! now=$(sums); then
  say "the Secret has no api-key of 8 characters or more: nobody would get in, so this stops"
  exit 1
fi
printf 'key %s\nprevious %s\n' $now > "$run/keys.map"

ask() { printf '%s\n' "$1" | socat - "UNIX-CONNECT:$run/admin.sock"; }

# Both at once: there is no moment in which only one of them is new.
give() {
  version=$(ask "prepare map $run/keys.map" | tr -dc 0-9)
  [ -n "$version" ] || return 1
  said=$(ask "add map @$version $run/keys.map key ${1% *}; add map @$version $run/keys.map previous ${1#* }; commit map @$version $run/keys.map" | tr -d '[:space:]')
  [ -z "$said" ]
}

# The kubelet writes a changed Secret here within about a minute.
follow() {
  warned=
  while sleep 5; do
    if ! next=$(sums 2>/dev/null); then
      [ -n "$warned" ] || say "the Secret has no api-key of 8 characters or more: the last one stays"
      warned=yes
      continue
    fi
    warned=
    [ "$next" != "$now" ] || continue
    if give "$next"; then
      now=$next
      say "the keys have changed"
    else
      say "the keys have changed, and HAProxy did not take them: this is tried again"
    fi
  done
}
follow &

exec haproxy -db -f /etc/key-proxy/haproxy.cfg
