#!/bin/sh
# Replaces the production database with a copy that backup.sh made. The API is not available for a
# few seconds. A copy that is damaged or does not belong to VacayTracker changes nothing. The
# replaced database stays in the volume, in /app/data/replaced-<date>.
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

exec 9<docker-compose.prod.yml
if ! flock -n 9; then
	echo 'Another restore is running' >&2
	exit 1
fi

# Runs commands in the volume; $1 is the directory for the replaced database. They run as root, who
# may read the copy whoever it belongs to.
in_volume() {
	compose run --rm -T --no-deps --user root --volume "$file:/copy.db:ro" api \
		sh -euc "cd /app/data; $1" sh "$replaced"
}

# Everything that can go wrong with the copy goes wrong here, while the API is still running with
# the old database: the copy gets the current tables, and making a backup of it checks it.
if ! in_volume '
	rm -f restoring.db restoring.db.partial
	cp /copy.db /tmp/copy.db
	export DB_PATH=/tmp/copy.db
	/app/server migrate
	/app/server backup restoring.db
	chown vacay:vacay restoring.db
	mkdir "$1"
'; then
	echo "$file cannot be restored. Nothing has changed." >&2
	exit 1
fi

# From here on it has to finish, even if the connection to the server breaks
trap '' HUP INT TERM
compose stop api

# The old write-ahead log (-wal, -shm) has to go: SQLite would apply it to the restored database.
# Nothing is removed before all three files are safe, and they come back if the last step fails.
if ! in_volume '
	for old in vacaytracker.db vacaytracker.db-wal vacaytracker.db-shm; do
		[ ! -e "$old" ] || cp -p "$old" "$1/"
	done
	if ! { rm -f vacaytracker.db-wal vacaytracker.db-shm && mv -f restoring.db vacaytracker.db; }; then
		cp -p "$1"/* .
		exit 1
	fi
'; then
	echo 'The old database could not be replaced' >&2
	compose up -d --wait api
	exit 1
fi

if ! compose up -d --wait api; then
	echo 'The database is restored, but the API does not start: docker compose logs api' >&2
	exit 1
fi
echo "Restored. The replaced database is in the volume: /app/data/$replaced"
