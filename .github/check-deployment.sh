#!/usr/bin/env bash
# Checks a new deployment through its reverse proxy. Only for CI: it changes the users, replaces the
# database and uses up the login limit.
set -euo pipefail
cd "$(dirname "$0")/.."

site=http://127.0.0.1
password=$(sed -n 's/^ADMIN_PASSWORD=//p' .env)
answer=$(mktemp)

step() { echo "--- $*"; }
fail() {
	echo "FAILED: $*" >&2
	cat "$answer" >&2
	exit 1
}
expect() { # <expected> <actual> <what>
	[ "$1" = "$2" ] || fail "$3: expected $1, got $2"
}

# Requests print the status and leave the body in $answer
request() { # <method> <path> [body]
	curl -sS -o "$answer" -w '%{http_code}' -X "$1" "$site$2" \
		-H 'Content-Type: application/json' -H "Authorization: Bearer ${token:-}" ${3:+-d "$3"}
}
login() { # <password> [made-up address]
	curl -sS -o "$answer" -w '%{http_code}' "$site/api/auth/login" \
		-H 'Content-Type: application/json' -H "X-Forwarded-For: ${2:-203.0.113.1}" \
		-d "{\"email\":\"admin@company.com\",\"password\":\"$1\"}"
}
users() {
	expect 200 "$(request GET /api/admin/users)" 'list users'
	jq -r '.users[].email' "$answer" | sort | paste -sd ' '
}

step 'The pages and the API are behind the proxy'
expect 200 "$(request GET /)" 'login page'
grep -q '/_app/immutable/entry/start' "$answer" || fail 'the login page is something else'
curl -sS -o /dev/null -D "$answer" "$site/"
grep -qi "^content-security-policy: .*script-src 'self'" "$answer" || fail 'no content security policy'
expect 200 "$(request GET /logo.png)" 'logo in the emails'
expect 200 "$(request GET /health)" 'health check'
expect 401 "$(request GET /api/auth/me)" 'API without a login'

step 'Only the proxy is reachable from outside'
if ss -ltnH | awk '{print $4}' | grep -E ':(3000|3001)$' | grep -v '^127\.0\.0\.1:'; then
	fail 'a container listens on a public address'
fi

step 'The first admin can sign in and create a user'
expect 200 "$(login "$password")" login
token=$(jq -r .token "$answer")
expect 201 "$(request POST /api/admin/users '{"email":"anna@example.com","password":"password123","name":"Anna","role":"employee"}')" 'create a user'
anna=$(jq -r .id "$answer")
everyone='admin@company.com anna@example.com'
expect "$everyone" "$(users)" users

step 'A new container keeps the data, and the old one ends in time'
api=$(docker compose ps -q api)
docker compose stop api
expect 0 "$(docker inspect -f '{{.State.ExitCode}}' "$api")" 'exit code'
docker compose up -d --force-recreate --wait
expect "$everyone" "$(users)" 'users after an update'

step 'A backup can be restored'
backup=$(deploy/backup.sh backups)
expect 600 "$(stat -c %a "$backup")" 'mode of the backup'
expect 200 "$(request DELETE "/api/admin/users/$anna")" 'delete a user'
expect admin@company.com "$(users)" 'users after the deletion'
# The deletion is only in the write-ahead log if the API does not end properly
docker compose kill api
replaced=$(deploy/restore.sh "$backup" | sed -n 's/^The replaced database is in the volume: //p')
expect "$everyone" "$(users)" 'users after the restore'

step 'The replaced database can be restored, too'
docker compose exec -T -u root -e "DB_PATH=$replaced/vacaytracker.db" api ./server backup /tmp/replaced.db
docker compose cp api:/tmp/replaced.db backups/replaced.db
deploy/restore.sh backups/replaced.db
expect admin@company.com "$(users)" 'users in the replaced database'
deploy/restore.sh "$backup"
expect "$everyone" "$(users)" 'users after the second restore'
expect 200 "$(request DELETE "/api/admin/users/$anna")" 'change the restored database'

step 'A copy that does not work changes nothing'
head -c 8192 "$backup" >backups/truncated.db
python3 - <<'EOF_PYTHON'
import sqlite3
with sqlite3.connect('backups/foreign.db') as database:
    database.execute('CREATE TABLE users (id, email, role)')
    database.execute("INSERT INTO users VALUES (1, 'someone@example.com', 'admin')")
EOF_PYTHON
for copy in truncated foreign; do
	if deploy/restore.sh "backups/$copy.db"; then fail "restored the $copy copy"; fi
	expect admin@company.com "$(users)" "users after the $copy copy"
done
if flock docker-compose.prod.yml deploy/restore.sh "$backup"; then fail 'two restores at the same time'; fi
expect admin@company.com "$(users)" 'users after the refused restore'

step 'Whoever runs the server can replace a forgotten password'
password=$(docker compose exec -T api ./server reset-password admin@company.com | sed -n 's/^New password: //p')
expect 401 "$(request GET /api/auth/me)" 'the session with the old password'
expect 200 "$(login "$password")" 'login with the new password'

step 'Made-up addresses do not get around the login limit'
for attempt in 1 2 3 4 5; do
	expect 401 "$(login wrong-password "198.51.100.$attempt")" "wrong password $attempt"
done
expect 429 "$(login "$password" 198.51.100.6)" 'sixth attempt'
docker compose logs --no-color api >"$answer"
grep -q '| *127\.0\.0\.1 |' "$answer" || fail 'the log does not show the address of the client'

echo 'The deployment works'
