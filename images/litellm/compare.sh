#!/bin/sh
# compare.sh <image>: the image is LiteLLM's official one, of images/litellm/Dockerfile, but for the
# enterprise code and the change of no_redirects.py: the same settings and one more, and the same files with
# the same owners, modes and contents, once no_redirects.py has changed the official ones too. It compares
# the images of this machine's platform.
set -eu
image=$1
here=$(cd "$(dirname "$0")" && pwd)
official=$(sed -n 's/^ARG OFFICIAL=//p' "$here/Dockerfile")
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
docker image inspect --format "$settings" "$official" > "$tmp/official.settings"
docker image inspect --format "$settings" "$image" > "$tmp/image.all"
docker run --rm -i --network none --user 0 --entrypoint sh "$official" -c "python - && { $list; }" \
  < "$here/no_redirects.py" > "$tmp/official.files" &
docker run --rm --network none --user 0 --entrypoint sh "$image" -c "$list" > "$tmp/image.files" &
wait
test -s "$tmp/official.files" && test -s "$tmp/image.files"
own='"WEBSOCKETS_MAX_REDIRECTS=1",'
if ! grep -qF "$own" "$tmp/image.all"; then
  echo "WEBSOCKETS_MAX_REDIRECTS is not 1" >&2
  exit 1
fi
sed "s/$own//" "$tmp/image.all" > "$tmp/image.settings"
diff "$tmp/official.settings" "$tmp/image.settings"

enterprise='/site-packages/(litellm/enterprise|litellm_enterprise(-[^/]*\.dist-info)?)(/|\||$)'
if grep -E "$enterprise" "$tmp/image.files"; then
  echo "the enterprise code is still there" >&2
  exit 1
fi
grep -vE "$enterprise" "$tmp/official.files" > "$tmp/want.files"
diff "$tmp/want.files" "$tmp/image.files"
echo "$image: the official image without $(($(wc -l < "$tmp/official.files") - $(wc -l < "$tmp/want.files"))) lines of enterprise files and with the change of no_redirects.py, and nothing else changed"
