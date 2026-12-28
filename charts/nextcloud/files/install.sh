# Installs Nextcloud at the first start, and upgrades it with a newer image.
set -eu
cd /var/www/html
occ() { php occ --no-interaction "$@"; }
installed() { occ status --output=json 2>/dev/null | grep -q '"installed":true'; }

# The files would be gone from everybody's sight, not moved.
storage=config/.catalog-storage
if [ -f $storage ] && [ "$(cat $storage)" != "$STORAGE" ]; then
  echo "Nextcloud was installed with its files in: $(cat $storage). It cannot change to: $STORAGE." \
    "Set objectStorage back to what it was." >&2
  exit 1
fi
php /setup/wait.php

# The image's entrypoint copies Nextcloud to the volume, and upgrades the one there, when it is to
# start PHP-FPM, whose version is asked for here.
/entrypoint.sh php-fpm -v
cp /setup/config.php config/catalog.config.php

if ! installed; then
  echo "Installing Nextcloud"
  occ maintenance:install --database pgsql --database-host "$DATABASE_HOST" \
    --database-name "$DATABASE_NAME" --database-user "$DATABASE_USER" --database-pass "$DATABASE_PASSWORD" \
    --admin-user "$ADMIN_USERNAME" --admin-pass "$ADMIN_PASSWORD"
  # They ask nextcloud.com by themselves.
  occ app:disable nextcloud_announcements survey_client
fi
printf %s "$STORAGE" > $storage

# An upgrade that was cut off goes on here.
if occ status --output=json | grep -q '"needsDbUpgrade":true'; then occ upgrade; fi
occ maintenance:mode --off
occ db:add-missing-indices
# Nextcloud writes all settings to its config.php, and a list there would keep the names that the
# chart's no longer has.
occ config:system:delete trusted_domains
occ config:system:delete trusted_proxies

if [ -n "$OFFICE_URL" ] && ! sh /setup/office.sh; then
  echo "Nextcloud starts without office documents, and tries again every 5 minutes." >&2
fi
