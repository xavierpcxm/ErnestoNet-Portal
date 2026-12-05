#!/bin/sh
set -eu

cd "$(dirname "$0")/.."

if [ ! -f .env.local ]; then
  echo "Missing .env.local; configure local ErnestoNet environment first." >&2
  exit 1
fi

set -a
. ./.env.local
set +a

exec go run ./backend
