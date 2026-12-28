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
	echo 'Another restore or a backup is running' >&2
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

# Whenever this is interrupted, one complete database is in place: the old one or the restored one
if ! in_volume '
	# There only is a write-ahead log (-wal, -shm) if the API did not end properly. Opening the old
	# database merges it. If that fails, the database is damaged, and the log is saved with it.
	if [ -e vacaytracker.db-wal ] && /app/server migrate; then
		[ ! -e vacaytracker.db-wal ]
	fi
	for old in vacaytracker.db vacaytracker.db-wal; do
		[ ! -e "$old" ] || cp -p "$old" "$1/"
	done
	# SQLite would apply an old log to the restored database
	rm -f vacaytracker.db-wal vacaytracker.db-shm
	mv -f restoring.db vacaytracker.db
	if [ -e "$1/vacaytracker.db" ]; then
		echo "The replaced database is in the volume: /app/data/$1"
	else
		rmdir "$1"
	fi
'; then
	echo 'The restore did not finish, and the API is stopped. Run this script again, or start the API without it: docker compose start api' >&2
	exit 1
fi

if ! compose up -d --wait api; then
	echo 'The database is restored, but the API does not start: docker compose logs api' >&2
	exit 1
fi
echo 'Restored'
