# Before Redash starts: the tables, or the changes of a new version to them, and the first administrator.
set -eu
until (exec 3<>"/dev/tcp/$DB_HOST/$DB_PORT") 2>/dev/null; do
  echo "waiting for the database at $DB_HOST"
  sleep 2
done
cd /app
python manage.py database create_tables
python manage.py db upgrade
python /etc/redash/admin.py
