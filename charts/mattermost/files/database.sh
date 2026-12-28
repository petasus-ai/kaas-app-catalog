# Runs in PostgreSQL's image before Mattermost: waits for the database, sees whether Mattermost has
# an administrator, and leaves a shell for admin.sh, as Mattermost's image has none.
set -eu
until psql -qtAc 'SELECT 1' >/dev/null; do
  echo "waiting for the database"
  sleep 2
done
cp /bin/busybox /lib/ld-musl-*.so.1 /tools/
mv /tools/ld-musl-*.so.1 /tools/ld.so
rm -f /tools/admin-is-there
if [ "$(psql -qtAc "SELECT to_regclass('users') IS NOT NULL AND to_regclass('bots') IS NOT NULL")" = t ]; then
  # The bots of Mattermost itself have a system administrator's role too.
  n=$(psql -v ON_ERROR_STOP=1 -qtAc "SELECT count(*) FROM users WHERE roles LIKE '%system_admin%' AND id NOT IN (SELECT userid FROM bots)")
  if [ "$n" != 0 ]; then
    touch /tools/admin-is-there
  fi
fi
