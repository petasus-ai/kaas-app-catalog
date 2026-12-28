# Nextcloud's timed work, every 5 minutes, and the office app when the start could not get it.
trap 'exit 0' TERM QUIT
office=${OFFICE_URL:+wanted}
while :; do
  if [ -n "$office" ] && sh /setup/office.sh; then office=; fi
  php -f /var/www/html/cron.php
  sleep 300 &
  wait $!
done
