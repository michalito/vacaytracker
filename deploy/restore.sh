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

# Files are only renamed here, so none can end up incomplete. The write-ahead log (-wal, -shm) goes
# away with the old database, because SQLite would apply it to the restored one. If a step fails, it
# comes back, and status 10 says that the old database is complete.
status=0
in_volume '
	undo() {
		[ ! -e "$1/vacaytracker.db-wal" ] || mv "$1/vacaytracker.db-wal" . || exit 1
		rm -rf "$1" restoring.db || true
		exit 10
	}
	[ ! -e vacaytracker.db ] || ln vacaytracker.db "$1/" || undo "$1"
	[ ! -e vacaytracker.db-wal ] || mv vacaytracker.db-wal "$1/" || undo "$1"
	rm -f vacaytracker.db-shm || undo "$1"
	mv -f restoring.db vacaytracker.db || undo "$1"
' || status=$?
if [ "$status" -eq 10 ]; then
	echo 'The old database could not be replaced. It stays in use.' >&2
	compose up -d --wait api
	exit 1
elif [ "$status" -ne 0 ]; then
	echo 'The database may be incomplete, so the API stays stopped. Run this script again before you start it.' >&2
	exit 1
fi

if ! compose up -d --wait api; then
	echo 'The database is restored, but the API does not start: docker compose logs api' >&2
	exit 1
fi
echo "Restored. The replaced database is in the volume: /app/data/$replaced"
