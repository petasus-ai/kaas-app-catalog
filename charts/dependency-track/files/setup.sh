# Runs beside Dependency-Track, in its pod, at each start: the pod is ready, and its Service sends to it, only once
# this is done, so nobody finds it with the password admin of a new one. It ends in a wait, as a
# container has to run on.
set -u
# Process 1 ignores a signal it has no trap for.
trap 'exit 0' INT TERM
api=http://127.0.0.1:8080/api/v1
kube="https://kubernetes.default.svc/api/v1/namespaces/${NAMESPACE}/secrets/${KEY_SECRET}"
account=/var/run/secrets/kubernetes.io/serviceaccount
umask 077

# The curl of each call reads its secrets from files in memory: none shows in the list of processes.
form() { # form <file> <name=value>...
  file=$1; shift
  : >"$file"
  for field in "$@"; do printf 'data-urlencode = "%s"\n' "$field" >>"$file"; done
}
call() { curl -sS --max-time 60 "$@"; }
field() { sed -n "s/.*\"$1\" *: *\"\([^\"]*\)\".*/\1/p" | head -n 1; }

echo "waiting for Dependency-Track"
# Its health port says ready some seconds before the API answers, so this asks both.
until curl -sf --max-time 5 -o /dev/null http://127.0.0.1:9000/health/ready &&
  curl -sf --max-time 5 -o /dev/null http://127.0.0.1:8080/api/version; do sleep 3; done

login() {
  form /tmp/login "username=admin" "password=${ADMIN_PASSWORD}"
  token=$(call --fail --config /tmp/login "$api/user/login" 2>/dev/null) || return 1
  printf 'header = "Authorization: Bearer %s"\n' "$token" >/tmp/admin
}

# A new Dependency-Track asks for another password than admin at the first sign-in. This one does nothing to
# one that has another already.
form /tmp/change "username=admin" "password=admin" "newPassword=${ADMIN_PASSWORD}" "confirmPassword=${ADMIN_PASSWORD}"
if call --fail -o /dev/null --config /tmp/change "$api/user/forceChangePassword" 2>/dev/null; then
  echo "set the administrator's password"
fi

# The key for uploads. Dependency-Track makes it, so the chart cannot.
printf 'header = "X-Api-Key: %s"\n' "${API_KEY:-}" >/tmp/key
if [ -n "${API_KEY:-}" ] && call --fail -o /dev/null --config /tmp/key "$api/team/self" 2>/dev/null; then
  echo "the key for uploads is there"
elif login; then
  # The answer names the team, new or not.
  team=$(printf '{"name":"%s"}' "$TEAM" | call --config /tmp/admin -X PUT -H 'Content-Type: application/json' --data @- "$api/team")
  uuid=$(printf %s "$team" | field teamUuid)
  [ -n "$uuid" ] || uuid=$(printf %s "$team" | field uuid)
  [ -n "$uuid" ] || { echo "no team: $team"; exit 1; }
  # 304: it has them already.
  printf '{"team":"%s","permissions":%s}' "$uuid" "$PERMISSIONS" |
    call --fail -o /dev/null --config /tmp/admin -X PUT -H 'Content-Type: application/json' --data @- "$api/permission/team" || exit 1
  # A new one takes the vulnerabilities of OSV as well, and at once: by itself it has only those of the NVD, which
  # names software by CPE, as few SBOMs do. Later it is the administrator's to change.
  if [ -z "${API_KEY:-}" ] && [ -n "$OSV_CONFIG" ]; then
    v2=${api%/v1}/v2
    printf '{"config":%s}' "$OSV_CONFIG" |
      call --fail -o /dev/null --config /tmp/admin -X PUT -H 'Content-Type: application/json' --data @- \
        "$v2/extension-points/vuln-data-source/extensions/osv/config" &&
      call --fail -o /dev/null --config /tmp/admin -X POST "$v2/vuln-data-sources/osv/mirror-runs" &&
      echo "OSV is on, and its vulnerabilities are on their way" ||
      echo "OSV is not on: see Administration > Vulnerability Sources"
  fi
  key=$(call --fail --config /tmp/admin -X PUT "$api/team/$uuid/key" | field key)
  [ -n "$key" ] || { echo "no key for the team $TEAM"; exit 1; }
  printf 'header = "Authorization: Bearer %s"\n' "$(cat "$account/token")" >/tmp/kube
  printf '{"stringData":{"api-key":"%s"}}' "$key" |
    call --fail -o /dev/null --cacert "$account/ca.crt" --config /tmp/kube \
      -X PATCH -H 'Content-Type: application/merge-patch+json' --data @- "$kube" || exit 1
  echo "made the key for uploads"
elif [ "$(call -o /dev/null -w '%{http_code}' --config /tmp/login "$api/user/login")" != 401 ]; then
  echo "Dependency-Track does not answer. This starts again."
  exit 1
else
  # An administrator who changed the password can make a key by hand, in Administration > Teams.
  echo "no key for uploads: the administrator's password is no longer the Secret's"
fi

rm -f /tmp/login /tmp/change /tmp/key /tmp/admin /tmp/kube
touch /tmp/ready
sleep 2147483647 &
wait $!
