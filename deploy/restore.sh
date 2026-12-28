#!/bin/sh
# Replaces the production database with a copy that backup.sh made. The API is not available for a
# few seconds. If the copy is damaged or the API does not start with it, the database stays as it
# was. The replaced one stays in the volume, in /app/data/replaced-<date>.
# Usage: deploy/restore.sh <file>
# shellcheck disable=SC2016 # the shell in the container expands the variables
set -eu

if [ $# -ne 1 ]; then
	echo "usage: $0 <file>" >&2
	exit 2
fi
if [ "$(head -c 15 "$1")" != "SQLite format 3" ]; then
	echo "$1 is not a database" >&2
	exit 1
fi
file=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
replaced=replaced-$(date +%Y-%m-%d-%H%M%S)

cd "$(dirname "$0")/.."
compose() { docker compose -f docker-compose.prod.yml "$@"; }

# Runs commands in the volume; $1 is the directory for the replaced database. They run as root, who
# may read the copy whoever it belongs to.
in_volume() {
	compose run --rm -T --no-deps --user root --volume "$file:/copy.db:ro" api \
		sh -euc "cd /app/data; $1" sh "$replaced"
}

# The API is still running. Making a backup of the copy checks it.
if ! in_volume '
	rm -f restoring.db restoring.db.partial
	cp /copy.db /tmp/copy.db
	DB_PATH=/tmp/copy.db /app/server backup restoring.db
	chown vacay:vacay restoring.db
'; then
	echo "$file cannot be restored. Nothing has changed." >&2
	exit 1
fi

# From here on it has to finish, even if the connection to the server breaks
trap '' HUP INT TERM
compose stop api

# The write-ahead log (-wal, -shm) of the old database has to go with it: SQLite would apply it to
# the restored one
if in_volume '
	mkdir "$1"
	for old in vacaytracker.db vacaytracker.db-wal vacaytracker.db-shm; do
		[ ! -e "$old" ] || mv "$old" "$1/"
	done
	mv restoring.db vacaytracker.db
' && compose up -d --wait --wait-timeout 60 api; then
	echo "Restored. The replaced database is in the volume: /app/data/$replaced"
	exit 0
fi

echo 'The API does not start with this copy. Going back to the database from before.' >&2
compose logs --no-color --tail 20 api >&2
compose stop api
in_volume '
	# If it is gone, it has become vacaytracker.db
	[ -e restoring.db ] || rm -f vacaytracker.db vacaytracker.db-wal vacaytracker.db-shm
	rm -f restoring.db
	[ -d "$1" ] || exit 0
	for old in "$1"/*; do
		[ ! -e "$old" ] || mv "$old" .
	done
	rmdir "$1"
'
compose up -d --wait api
exit 1
