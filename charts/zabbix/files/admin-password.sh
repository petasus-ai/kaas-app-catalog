#!/bin/sh
# Gives the first administrator, Admin, the password of the Secret <release>-admin, as long as he still has
# the one that every new Zabbix has. The server makes the tables: this waits for them.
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
