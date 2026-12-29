#!/usr/bin/env bash
# Writes charts/opensearch-cluster/files/exporter, the unpacked plugin that has OpenSearch give its
# metrics (https://github.com/opensearch-project/opensearch-prometheus-exporter, Apache-2.0), for the
# OpenSearch of the chart's image.tag. Run it after moving that tag: OpenSearch does not start with a
# plugin made for another version. The download is checked against the digest GitHub has of it.
set -euo pipefail

cd "$(dirname "$0")/../charts/opensearch-cluster"
version=$(awk '/^image:/ { i = 1 } i && $1 == "tag:" { gsub(/"/, "", $2); print $2; exit }' values.yaml).0
repo=opensearch-project/opensearch-prometheus-exporter
name=prometheus-exporter-$version.zip
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

digest=$(curl -fsSL "https://api.github.com/repos/$repo/releases/tags/$version" |
  jq -r --arg name "$name" '.assets[] | select(.name == $name) | .digest')
curl -fsSL -o "$tmp/$name" "https://github.com/$repo/releases/download/$version/$name"
echo "${digest#sha256:}  $tmp/$name" | shasum -a 256 -c - >/dev/null
rm -rf files/exporter
mkdir -p files
unzip -q "$tmp/$name" -d files/exporter
echo "files/exporter is $name ($digest)"
