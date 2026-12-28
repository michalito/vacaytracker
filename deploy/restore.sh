#!/bin/sh
# Replaces the production database with a copy that backup.sh made. The API is not available
# meanwhile. The replaced database stays in the volume, in /app/data/replaced-<date>.
# Usage: deploy/restore.sh <file>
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

cd "$(dirname "$0")/.."
compose() { docker compose -f docker-compose.prod.yml "$@"; }

compose stop api
# As root, who may read the copy whoever it belongs to. The old database stays in place until the
# copy is complete. Its write-ahead log (-wal, -shm) has to go with it: SQLite would apply it to the
# restored one.
# shellcheck disable=SC2016 # the shell in the container expands the variables
compose run --rm --no-deps --user root --volume "$file:/copy.db:ro" api sh -euc '
	cd /app/data
	cp /copy.db restoring.db
	replaced=replaced-$(date +%Y-%m-%d-%H%M%S)
	mkdir "$replaced"
	find . -maxdepth 1 -name "vacaytracker.db*" -exec mv {} "$replaced/" \;
	mv restoring.db vacaytracker.db
	chown -R vacay:vacay vacaytracker.db "$replaced"
'
compose up -d --wait api
