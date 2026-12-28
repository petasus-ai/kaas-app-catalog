# Puts in Nextcloud's app for Collabora Online, unless the volume or the image has it, and connects them.
set -eu
cd /var/www/html
occ() { php occ --no-interaction "$@"; }

if [ ! -d apps/richdocuments ]; then
  has=$(sed -n 's:.*<version>\(.*\)</version>.*:\1:p' custom_apps/richdocuments/appinfo/info.xml 2>/dev/null || true)
  # An administrator may have put in a newer one.
  if [ "$(printf '%s\n' "$OFFICE_APP_VERSION" "${has:-0}" | sort -V | tail -1)" != "${has:-0}" ]; then
    new=custom_apps/.richdocuments.new
    rm -rf $new
    mkdir $new
    echo "Downloading $OFFICE_APP_URL"
    curl -fsSL --connect-timeout 10 --max-time 600 --retry 2 -o /tmp/richdocuments.tar.gz "$OFFICE_APP_URL"
    echo "$OFFICE_APP_SHA256  /tmp/richdocuments.tar.gz" | sha256sum -c -
    tar -xzf /tmp/richdocuments.tar.gz -C $new
    rm -rf /tmp/richdocuments.tar.gz custom_apps/richdocuments
    mv $new/richdocuments custom_apps/richdocuments
    rm -rf $new
    if [ -n "$has" ]; then occ upgrade; fi
  fi
fi
occ app:enable richdocuments
occ richdocuments:activate-config --wopi-url "$OFFICE_URL" --callback-url "$CLUSTER_URL"
