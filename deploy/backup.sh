#!/bin/sh
# Saves a copy of the production database, also while people are using it, and deletes old copies.
# Usage: deploy/backup.sh <directory> [days to keep a copy, default 30]
set -eu

if [ $# -lt 1 ]; then
	echo "usage: $0 <directory> [days]" >&2
	exit 2
fi
days=${2:-30}

# The copies contain the password hashes, so they are only for the user who makes them
umask 077
mkdir -p "$1"
directory=$(cd "$1" && pwd)
name=vacaytracker-$(date +%Y-%m-%d-%H%M%S).db
# Another backup may run at the same time
partial=$name.$$

cd "$(dirname "$0")/.."
compose() { docker compose -f docker-compose.prod.yml "$@"; }

trap 'rm -f "$directory/$partial"; compose exec -T api rm -f "/tmp/$partial"' EXIT
compose exec -T api ./server backup "/tmp/$partial"
compose cp "api:/tmp/$partial" "$directory/$partial"
mv "$directory/$partial" "$directory/$name"

# Only now, so that the old copies stay if this one failed
find "$directory" -maxdepth 1 -name 'vacaytracker-*.db' -mtime "+$days" -delete
echo "$directory/$name"
