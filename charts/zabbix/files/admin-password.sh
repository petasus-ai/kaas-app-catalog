#!/bin/sh
# Gives the first administrator, Admin, the password of the Secret <release>-admin, as long as he still has
# the one that every new Zabbix has. The server makes the tables: this waits for them. Then it gives the user of
# databaseReader, if there is one, his rights.
set -eu

n=0
until [ "$(psql -Atc "SELECT count(*) FROM users WHERE username = 'Admin'" 2>/dev/null || true)" = 1 ] &&
      [ "$(psql -Atc 'SELECT count(*) FROM dbversion WHERE mandatory > 0' 2>/dev/null || true)" = 1 ]; do
  if [ $((n % 12)) = 0 ]; then
    echo 'Waiting for the Zabbix server to make its tables, with the user Admin.'
  fi
  n=$((n + 1))
  sleep 5
done

# Zabbix takes passwords as bcrypt, which PostgreSQL's own extension pgcrypto makes. It goes again when it
# was not there before.
psql -v ON_ERROR_STOP=1 -At <<'SQL'
\getenv password ADMIN_PASSWORD
SELECT count(*) = 0 AS bring FROM pg_extension WHERE extname = 'pgcrypto' \gset
BEGIN;
\if :bring
CREATE EXTENSION pgcrypto;
\endif
UPDATE users SET passwd = crypt(:'password', gen_salt('bf', 10))
  WHERE username = 'Admin'
    AND crypt('zabbix', replace(passwd, '$2y$', '$2a$')) = replace(passwd, '$2y$', '$2a$')
  RETURNING 'Admin has the password of the Secret now.';
\if :bring
DROP EXTENSION pgcrypto;
\endif
COMMIT;
SQL

[ -n "${DATABASE_READER:-}" ] || exit 0
until [ "$(psql -At -v reader="$DATABASE_READER" <<'SQL'
SELECT count(*) FROM pg_roles WHERE rolname = :'reader';
SQL
)" = 1 ]; do
  echo "Waiting for the database's user $DATABASE_READER."
  sleep 5
done

# What Zabbix watches, measures and warns of. Not here: users, sessions, keys (PSK), passwords in items and
# macros, and what was measured as text, which may hold anything.
psql -v ON_ERROR_STOP=1 -v reader="$DATABASE_READER" -qAt <<'SQL'
BEGIN;
GRANT USAGE ON SCHEMA public TO :"reader";
GRANT SELECT ON history, history_uint, trends, trends_uint, problem, functions, host_tag, hstgrp, hosts_groups TO :"reader";
GRANT SELECT (hostid, host, name, status, flags) ON hosts TO :"reader";
GRANT SELECT (itemid, hostid, name, key_, value_type, units, status, flags) ON items TO :"reader";
GRANT SELECT (triggerid, description, status, priority, flags) ON triggers TO :"reader";
COMMIT;
SQL
echo "The database's user $DATABASE_READER may read hosts, problems and measurements."
