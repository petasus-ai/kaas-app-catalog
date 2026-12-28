# Runs beside SonarQube, in its pod, at each start: SonarQube is ready, and its Service sends to it, only
# once this is done, so nobody finds it with the password admin of a new one. It ends in a wait, as a
# container has to run on.
set -u
# SonarQube's image asks for INT to stop, not TERM. Process 1 ignores a signal it has no trap for.
trap 'exit 0' INT TERM
sonar="http://127.0.0.1:9000${SONAR_WEB_CONTEXT}"
kube="https://kubernetes.default.svc/api/v1/namespaces/${NAMESPACE}/secrets/${TOKEN_SECRET}"
account=/var/run/secrets/kubernetes.io/serviceaccount

# api <user>:<password> <path> [curl's arguments]: neither shows in the list of processes.
api() {
  local user=$1 path=$2
  shift 2
  curl -sS --max-time 60 --config <(printf 'user = "%s"\n' "$user") "$@" "$sonar/api/$path"
}
valid() { api "$1" authentication/validate | grep -q '"valid":true'; }
field() { sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p"; }

echo "waiting for SonarQube"
while :; do
  status=$(curl -s --max-time 10 "$sonar/api/system/status" | field status)
  case "$status" in
    UP) break ;;
    # A new version of SonarQube on the database of an older one.
    DB_MIGRATION_NEEDED)
      echo "changing the database for the new version"
      curl -sS --max-time 60 -X POST "$sonar/api/system/migrate_db" >/dev/null ;;
  esac
  sleep 3
done

if valid "admin:admin"; then
  api "admin:admin" users/change_password --fail -X POST -d login=admin -d previousPassword=admin \
    --data-urlencode password@<(printf %s "$ADMIN_PASSWORD") || exit 1
  echo "set the administrator's password"
fi

# The pipelines' token, which may only send analyses. SonarQube makes it, so the chart cannot.
if [ -n "${SCANNER_TOKEN:-}" ] && valid "${SCANNER_TOKEN}:"; then
  echo "the pipelines' token is there"
elif valid "admin:${ADMIN_PASSWORD}"; then
  api "admin:${ADMIN_PASSWORD}" user_tokens/revoke -X POST -d name="${TOKEN_NAME}" >/dev/null
  token=$(api "admin:${ADMIN_PASSWORD}" user_tokens/generate --fail -X POST -d name="${TOKEN_NAME}" \
    -d type=GLOBAL_ANALYSIS_TOKEN | field token)
  [ -n "$token" ] || exit 1
  printf '{"stringData":{"token":"%s"}}' "$token" | curl -sS --fail -o /dev/null --max-time 30 \
    --cacert "$account/ca.crt" --config <(printf 'header = "Authorization: Bearer %s"\n' "$(cat "$account/token")") \
    -X PATCH -H 'Content-Type: application/merge-patch+json' --data @- "$kube" || exit 1
  echo "made the pipelines' token"
else
  # An administrator who changed the password can make a token by hand.
  echo "no token for pipelines: the administrator's password is no longer the Secret's"
fi

touch /tmp/ready
sleep infinity &
wait $!
