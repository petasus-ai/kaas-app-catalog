# Runs in PostgreSQL's image before Mattermost: waits for the database, sees whether Mattermost has
# an administrator, the team and its slash commands, and leaves a shell for admin.sh, as Mattermost's image
# has none.
set -eu
until psql -qtAc 'SELECT 1' >/dev/null; do
  echo "waiting for the database"
  sleep 2
done
cp /bin/busybox /lib/ld-musl-*.so.1 /tools/
mv /tools/ld-musl-*.so.1 /tools/ld.so
rm -f /tools/admin /tools/team /tools/commands
ask() { psql -v ON_ERROR_STOP=1 -v team="${TEAM_NAME:-}" -qtA; }
if [ "$(psql -qtAc "SELECT to_regclass('users') IS NOT NULL AND to_regclass('bots') IS NOT NULL")" = t ]; then
  # The bots of Mattermost itself have a system administrator's role too.
  echo "SELECT id FROM users WHERE roles LIKE '%system_admin%' AND id NOT IN (SELECT userid FROM bots) ORDER BY deleteat, createat LIMIT 1" | ask > /tools/admin
  if [ -n "${TEAM_NAME:-}" ]; then
    # A team or a command that somebody deleted is still here, with the time of it, and is not made again.
    echo "SELECT CASE deleteat WHEN 0 THEN 'there' ELSE 'deleted' END FROM teams WHERE name = :'team'" | ask > /tools/team
    echo "SELECT trigger FROM commands WHERE teamid IN (SELECT id FROM teams WHERE name = :'team')" | ask > /tools/commands
  fi
fi
