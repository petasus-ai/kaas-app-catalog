# Runs in Mattermost's image before Mattermost, with the shell of database.sh: makes the first
# administrator, on a server that only this container reaches.
set -eu
if [ -e /tools/admin-is-there ]; then
  echo "the administrator is there"
  exit 0
fi
sleep() { /tools/ld.so /tools/busybox sleep "$1"; }

mattermost &
server=$!
until mmctl --local system version >/dev/null 2>&1; do
  kill -0 $server || exit 1
  sleep 2
done
# The user is there without the role when an earlier try stopped between the two.
mmctl --local user create --system-admin --email-verified --disable-welcome-email \
  --username "$ADMIN_USERNAME" --email "$ADMIN_EMAIL" --password "$ADMIN_PASSWORD" >/dev/null ||
  mmctl --local roles system-admin "$ADMIN_USERNAME"
mmctl --local config patch /setup/config.json >/dev/null
echo "made the administrator"
kill $server
wait $server || true
