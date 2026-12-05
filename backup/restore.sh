#!/bin/sh
set -eu

DB="${ERNESTONET_DB:-/var/lib/ernestonet/ernestonet.db}"
SOURCE="${1:-}"

if [ -z "$SOURCE" ] || [ ! -f "$SOURCE" ]; then
  echo "Usage: $0 /path/to/ernestonet-backup.db" >&2
  exit 1
fi
mkdir -p "$(dirname "$DB")"
cp "$DB" "$DB.before-restore.$(date -u +%Y%m%dT%H%M%SZ)"
cp "$SOURCE" "$DB"
