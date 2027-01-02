#!/bin/sh
# Whether each commit since another one has the line "Signed-off-by" of its author, as CONTRIBUTING.md asks of who sends a
# change from outside the project: hack/check-signoff.sh <base> [<head>]
set -eu
base=$1
head=${2:-HEAD}

commits=$(git rev-list --no-merges "$base..$head")
missing=0
for commit in $commits; do
  author=$(git show -s --format='%ae' "$commit")
  if ! git show -s --format='%(trailers:key=Signed-off-by,valueonly)' "$commit" | grep -qiF "<$author>"; then
    echo "Not signed off by its author: $(git show -s --format='%h %s' "$commit")"
    missing=1
  fi
done
if [ "$missing" = 1 ]; then
  echo "Add the lines with 'git rebase --signoff main', and push again. Why: CONTRIBUTING.md, \"Sign your commits off\"."
  exit 1
fi
