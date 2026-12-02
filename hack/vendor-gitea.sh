#!/usr/bin/env bash
# Vendors Gitea's official chart, unpacked, as the subchart charts/petasus-gitea/charts/gitea,
# without the four Bitnami charts it bundles (postgresql, postgresql-ha, valkey,
# valkey-cluster): the catalog redistributes no Bitnami chart (README, "Licenses"). Turned off
# by values they would still be in the package, and taken out of charts/ alone they would
# stop Helm, which installs no chart whose listed dependencies are missing; so the
# dependencies go from Chart.yaml too, with Chart.lock.
#
# To move to another version: set VERSION, and SHA256 to the digest the chart index gives it
# (https://dl.gitea.com/charts/index.yaml), run this, read the chart's changes, and set the
# new version in charts/petasus-gitea (Chart.yaml's dependency and appVersion, values.yaml's
# image tag, a new chart version) and a new version of the stack templates that install it.
# go test ./... checks the rest: no Bitnami file, and the templates' values render.
set -euo pipefail

VERSION=12.7.0
SHA256=5881ef9c59400bee2d5547e77c4cd0efb925143c2f5d93fb4f38446db76b0167
URL="https://dl.gitea.com/charts/gitea-${VERSION}.tgz"

root=$(cd "$(dirname "$0")/.." && pwd)
dest="$root/charts/petasus-gitea/charts/gitea"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

curl -fsSL -o "$work/gitea.tgz" "$URL"
if command -v sha256sum >/dev/null; then
  echo "$SHA256  $work/gitea.tgz" | sha256sum -c -
else
  echo "$SHA256  $work/gitea.tgz" | shasum -a 256 -c -
fi

mkdir "$work/chart"
tar -xzf "$work/gitea.tgz" -C "$work/chart"
chart="$work/chart/gitea"
rm -rf "$chart/charts" "$chart/Chart.lock"
# Chart.yaml's dependencies, a top-level list, up to the next top-level key.
awk '
  /^dependencies:/ { skip = 1; next }
  skip && /^[^[:space:]-]/ { skip = 0 }
  !skip { print }
' "$chart/Chart.yaml" >"$work/Chart.yaml"
mv "$work/Chart.yaml" "$chart/Chart.yaml"
if grep -rqi bitnami "$chart/Chart.yaml"; then
  echo "Chart.yaml still names Bitnami" >&2
  exit 1
fi

rm -rf "$dest"
mkdir -p "$(dirname "$dest")"
mv "$chart" "$dest"
echo "Vendored gitea $VERSION into ${dest#"$root"/}"
