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

cd "$(dirname "$0")/.."
compose() { docker compose -f docker-compose.prod.yml "$@"; }

# Wait for another backup or a restore to finish
exec 9<docker-compose.prod.yml
flock 9
until
	name=vacaytracker-$(date +%Y-%m-%d-%H%M%S).db
	[ ! -e "$directory/$name" ]
do sleep 1; done

trap 'rm -f "$directory/$name.partial"; compose exec -T api rm -f "/tmp/$name"' EXIT
compose exec -T api ./server backup "/tmp/$name"
compose cp "api:/tmp/$name" "$directory/$name.partial"
mv "$directory/$name.partial" "$directory/$name"

# Only now, so that the old copies stay if this one failed
find "$directory" -maxdepth 1 -name 'vacaytracker-*.db' -mtime "+$days" -delete
echo "$directory/$name"
