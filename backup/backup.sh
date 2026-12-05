#!/bin/sh
set -eu

DB="${ERNESTONET_DB:-/var/lib/ernestonet/ernestonet.db}"
DEST="${BACKUP_DEST:-/run/media/usb1/ernestonet-backup}"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"

mkdir -p "$DEST"
cp "$DB" "$DEST/ernestonet-$STAMP.db"
