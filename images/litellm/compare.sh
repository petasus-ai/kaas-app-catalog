#!/bin/sh
# compare.sh <image>: the image is LiteLLM's official one, of images/litellm/Dockerfile, but for the
# enterprise code: the same settings, and the same files with the same owners, modes and contents. It
# compares the images of this machine's platform.
set -eu
image=$1
official=$(sed -n 's/^ARG OFFICIAL=//p' "$(dirname "$0")/Dockerfile")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Docker makes these itself in each container.
list='cd /; find . -xdev \( -path ./proc -o -path ./sys -o -path ./dev -o -path ./etc/hosts -o -path ./etc/hostname \
  -o -path ./etc/resolv.conf -o -path ./.dockerenv \) -prune -o -print0 | sort -z > /tmp/list
xargs -0 stat -c "%n|%F|%a|%u:%g|%N" < /tmp/list | grep -v "^\./tmp/list|"
find . -xdev \( -path ./proc -o -path ./sys -o -path ./dev -o -path ./etc/hosts -o -path ./etc/hostname \
  -o -path ./etc/resolv.conf -o -path ./.dockerenv -o -path ./tmp/list \) -prune -o -type f -print0 | sort -z | xargs -0 sha256sum'
settings='{{json .Config.Env}} {{json .Config.Entrypoint}} {{json .Config.Cmd}} {{json .Config.User}} {{json .Config.WorkingDir}} {{json .Config.ExposedPorts}}'

docker image inspect "$official" >/dev/null 2>&1 || docker pull -q "$official" >/dev/null
for i in official image; do
  eval "ref=\$$i"
  docker image inspect --format "$settings" "$ref" > "$tmp/$i.settings"
  docker run --rm --network none --user 0 --entrypoint sh "$ref" -c "$list" > "$tmp/$i.files" &
done
wait
test -s "$tmp/official.files" && test -s "$tmp/image.files"
diff "$tmp/official.settings" "$tmp/image.settings"

enterprise='/site-packages/(litellm/enterprise|litellm_enterprise(-[^/]*\.dist-info)?)(/|\||$)'
if grep -E "$enterprise" "$tmp/image.files"; then
  echo "the enterprise code is still there" >&2
  exit 1
fi
grep -vE "$enterprise" "$tmp/official.files" > "$tmp/want.files"
diff "$tmp/want.files" "$tmp/image.files"
echo "$image: the official image without $(($(wc -l < "$tmp/official.files") - $(wc -l < "$tmp/want.files"))) lines of enterprise files, and nothing else changed"
