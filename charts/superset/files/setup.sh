# Before Superset starts: the drivers, the tables, the roles, the first administrator and the connections.
set -eu
if [ -n "$DRIVERS" ]; then
  # shellcheck disable=SC2086
  uv pip install --no-cache --target /drivers $DRIVERS
fi
until (exec 3<>"/dev/tcp/$DB_HOST/$DB_PORT") 2>/dev/null; do
  echo "waiting for the database at $DB_HOST"
  sleep 2
done
superset db upgrade
superset init
python /etc/superset/admin.py
if [ "$(cat /etc/superset/databases.json)" != "[]" ]; then
  python /etc/superset/databases.py
fi
