#!/bin/bash
# Starts Metabase, with the authorities of the values trusted beside the public ones, and sets it
# up in the background: setup.sh.
set -e
shopt -s nullglob
options="-XX:MaxRAMPercentage=70"
authorities=(/etc/metabase-ca/*/ca.crt)
if [ ${#authorities[@]} -gt 0 ]; then
  # A keystore's password guards nothing here: it holds public certificates.
  cp "$JAVA_HOME/lib/security/cacerts" /tmp/cacerts
  chmod u+w /tmp/cacerts
  for ca in "${authorities[@]}"; do
    keytool -importcert -noprompt -keystore /tmp/cacerts -storepass changeit \
      -alias "catalog-$(basename "$(dirname "$ca")")" -file "$ca"
  done
  options="$options -Djavax.net.ssl.trustStore=/tmp/cacerts -Djavax.net.ssl.trustStorePassword=changeit"
fi
export JAVA_OPTS="$options $JAVA_OPTS"
rm -f /tmp/setup-done
bash /etc/metabase/setup.sh &
exec /app/run_metabase.sh
