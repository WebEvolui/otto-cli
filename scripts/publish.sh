#!/bin/sh
# Uploads dist/ to the site's /cli/ folder (run scripts/build.sh first).
# The server comes from scripts/publish.env (not in Git):
#   OTTO_PUBLISH_SSH=user@host
#   OTTO_PUBLISH_DIR=/path/to/site/cli
#   OTTO_PUBLISH_OWNER=site-user        (optional: chown after upload)
set -eu
cd "$(dirname "$0")/.."
[ -f scripts/publish.env ] && . scripts/publish.env
: "${OTTO_PUBLISH_SSH:?set it in scripts/publish.env}"
: "${OTTO_PUBLISH_DIR:?set it in scripts/publish.env}"
[ -f dist/latest.txt ] || { echo "run scripts/build.sh first"; exit 1; }
ver=$(cat dist/latest.txt)
tgz=$(mktemp)
COPYFILE_DISABLE=1 tar --no-xattrs -czf "$tgz" -C dist .
scp -q "$tgz" "$OTTO_PUBLISH_SSH:/tmp/otto-cli-dist.tgz"
own=""
[ -n "${OTTO_PUBLISH_OWNER:-}" ] && own="chown -R $OTTO_PUBLISH_OWNER:$OTTO_PUBLISH_OWNER '$OTTO_PUBLISH_DIR' &&"
ssh "$OTTO_PUBLISH_SSH" "mkdir -p '$OTTO_PUBLISH_DIR' && tar -xzf /tmp/otto-cli-dist.tgz -C '$OTTO_PUBLISH_DIR' && $own rm /tmp/otto-cli-dist.tgz && ls '$OTTO_PUBLISH_DIR/$ver'"
rm -f "$tgz"
echo "published $ver"
