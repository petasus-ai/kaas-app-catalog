#!/bin/bash
# Before each start: makes the site, once, and brings its tables to the version of the image. bench is
# Frappe's own command. The site's name is the same in each release, as no address has to match it.
set -euo pipefail
cd /home/frappe/frappe-bench
site=site

sql() { MYSQL_PWD=$FRAPPE_DB_PASSWORD mariadb -h "$FRAPPE_DB_HOST" -P "$FRAPPE_DB_PORT" -u "$FRAPPE_DB_USER" -N -e "$1" "${2:-$FRAPPE_DB_NAME}"; }
until sql 'SELECT 1' >/dev/null 2>&1; do
  echo 'Waiting for the database.'
  sleep 5
done

# What all sites share. The addresses and passwords of the database and of Valkey are in the environment.
# The browser that makes the PDFs is the image's: without its path Frappe looks for one of its own.
ls -1 apps > sites/apps.txt
[ -s sites/common_site_config.json ] || echo '{}' > sites/common_site_config.json
jq '. + {webserver_host: "127.0.0.1", webserver_port: 8000,
  socketio_port: 9000, default_site: "site",
  chromium_path: "/usr/lib/chromium/chromium-headless-shell"}' \
  sites/common_site_config.json > /tmp/common.json
cat /tmp/common.json > sites/common_site_config.json

# A first start that was cut off begins anew: only this file says that nothing of worth is there.
if [ -e sites/.creating ]; then
  echo 'The site was not finished: making it again.'
  rm -rf "sites/$site"
  sql "DROP DATABASE \`$FRAPPE_DB_NAME\`; CREATE DATABASE \`$FRAPPE_DB_NAME\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci" information_schema
  rm sites/.creating
fi
if [ ! -e "sites/$site/site_config.json" ]; then
  if [ "$(sql 'SHOW TABLES' | wc -l)" != 0 ]; then
    echo "The database $FRAPPE_DB_NAME has tables, but the volume has no site for them. Bring back the volume, or give an empty database." >&2
    exit 1
  fi
  touch sites/.creating
  bench new-site "$site" --no-setup-db --db-host "$FRAPPE_DB_HOST" --db-port "$FRAPPE_DB_PORT" \
    --db-name "$FRAPPE_DB_NAME" --db-user "$FRAPPE_DB_USER" --db-password "$FRAPPE_DB_PASSWORD" \
    --admin-password "$ADMIN_PASSWORD"
  for app in $APPS; do
    bench --site "$site" install-app "$app"
  done
  bench --site "$site" enable-scheduler
  cp app-revisions.json "sites/$site/.revisions.json"
  rm sites/.creating
fi

if ! cmp -s app-revisions.json "sites/$site/.revisions.json"; then
  echo 'A new version: changing the tables.'
  bench --site "$site" migrate
  cp app-revisions.json "sites/$site/.revisions.json"
fi
installed=$(bench --site "$site" list-apps -f json | jq -r '.[] | .[] | if type == "object" then .app_name else . end')
for app in $APPS; do
  grep -qx "$app" <<< "$installed" || bench --site "$site" install-app "$app"
done
bench --site "$site" set-config host_name "$ERPNEXT_URL" >/dev/null
echo 'The site is ready.'
