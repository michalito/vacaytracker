# 09 - Deployment Guide

> From an empty server to a running VacayTracker, and how to keep it running

CI follows this guide with every change (`.github/workflows/ci.yml`, job "Deployment"), except for the certificate. When you change how the application is deployed, change both.

## Table of Contents

1. [How It Runs](#how-it-runs)
2. [Install](#install)
3. [Settings](#settings)
4. [Update](#update)
5. [Backup and Restore](#backup-and-restore)
6. [Logs and Monitoring](#logs-and-monitoring)
7. [Other Setups](#other-setups)

For development see the [README](../README.md).

---

## How It Runs

```
              https                      http, only on this server
 Browser ───────────────► nginx ──┬──► 127.0.0.1:3000   frontend (Node)
                                  └──► 127.0.0.1:3001   API (Go) ──► SQLite in the volume
                                       for /api and /health      └─► Resend (emails)
```

| File | Purpose |
|------|---------|
| `docker-compose.prod.yml` | Runs the two containers |
| `.env` | Settings and secrets, not in Git |
| `deploy/nginx.conf` | The reverse proxy, which runs on the server itself |
| `deploy/backup.sh`, `deploy/restore.sh` | Copy the database out of the volume and back |

The proxy is required. The frontend container does not answer `/api`, and the login limit relies on the proxy to tell it who a request comes from.

---

## Install

You need a Linux server with [Docker](https://docs.docker.com/engine/install/) 28 or newer (which includes `docker compose`), nginx, and a domain name that points to the server.

### 1. Get the code

```bash
sudo git clone https://github.com/michalito/vacaytracker.git /opt/vacaytracker
sudo chown -R "$USER" /opt/vacaytracker
cd /opt/vacaytracker
```

### 2. Fill in the settings

```bash
cp .env.example .env
chmod 600 .env
nano .env
```

- Remove the `#` before `COMPOSE_FILE`, so that `docker compose` uses the production file.
- Remove the `#` before `APP_URL` and enter your address, e.g. `https://vacay.example.com`.
- Fill in `JWT_SECRET` (`openssl rand -hex 32`) and `ADMIN_PASSWORD` (`openssl rand -hex 12`).
- Set `ADMIN_EMAIL`, `ADMIN_NAME` and `TZ`, and the email settings if people should get emails.

See [Settings](#settings) for the details.

### 3. Start the containers

```bash
docker compose up -d --build --wait
```

This only returns without an error if both containers are healthy. The first start creates the database and the first admin.

### 4. Set up the proxy

```bash
sudo cp deploy/nginx.conf /etc/nginx/conf.d/vacaytracker.conf
sudo nano /etc/nginx/conf.d/vacaytracker.conf   # replace vacay.example.com
sudo nginx -t && sudo systemctl reload nginx
```

### 5. Add the certificate

```bash
sudo apt install certbot python3-certbot-nginx
sudo certbot --nginx --redirect --hsts -d vacay.example.com
```

certbot changes the nginx configuration: it adds the certificate and sends everybody from http to https. It also renews the certificate.

### 6. Check the result

1. Open the address, sign in as the admin and change the password.
2. Look at the API's access log while you do: `docker compose logs api`. It must show **your** address, not `172.30.0.1`. Otherwise all users share one login limit, five failures per minute for the whole company (see [Other Setups](#other-setups)).
3. If you configured email: under Settings, Email Templates, send yourself a test email. It says what is wrong if Resend refuses it.
4. Set up the [daily backup](#backup-and-restore).

---

## Settings

`docker-compose.prod.yml` passes these from `.env` to the API. After a change, run `docker compose up -d`.

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `COMPOSE_FILE` | Recommended | `docker-compose.yml`, for development | Read by `docker compose` itself |
| `APP_URL` | Yes | | The address people open. Emails link to it. |
| `JWT_SECRET` | Yes | | Signs the sessions, at least 32 bytes. Another value signs everybody out. |
| `ADMIN_PASSWORD` | Yes | | Password of the first admin, only used while there is no admin |
| `ADMIN_EMAIL` | No | `admin@company.com` | Email address of the first admin, only used while there is no admin |
| `ADMIN_NAME` | No | `Captain Admin` | Name of the first admin |
| `TZ` | No | `UTC` | Decides which day is "today", e.g. `Europe/Athens` |
| `RESEND_API_KEY` | No | | API key from [resend.com](https://resend.com). Without it, or without the next one, nobody gets emails. |
| `EMAIL_FROM_ADDRESS` | No | | Sender. Its domain must be verified at Resend. |
| `EMAIL_FROM_NAME` | No | `VacayTracker` | Name of the sender |
| `TRUSTED_PROXIES` | [Other setups](#other-setups) | `172.30.0.1`, a proxy on the server itself | Whose `X-Forwarded-For` header the API believes: addresses or CIDR ranges, comma-separated |

Without Docker, the API also reads `PORT` (`3000`), `DB_PATH` (`./data/vacaytracker.db`) and `ENV` (`development`).

---

## Update

```bash
cd /opt/vacaytracker
deploy/backup.sh /var/backups/vacaytracker   # see Backup and Restore
git pull
docker compose up -d --build --wait
```

The API changes the database to the new version when it starts. To go back to the old version, check out the old commit, start it and restore the backup.

The API gets 30 seconds to end: it finishes the requests that have begun and sends the emails that are waiting. It logs every email it could not send (`[EMAIL ERROR]`).

---

## Backup and Restore

The database is a single file in the Docker volume. Do not copy that file while the API is running: the newest changes are in a second file next to it, so the copy can be incomplete or damaged. `deploy/backup.sh` makes a complete copy without stopping the API, checks it and puts it into a directory of the server. Create the directory once, for the user who makes the backups:

```bash
sudo install -d -m 700 -o "$USER" /var/backups/vacaytracker
```

```bash
deploy/backup.sh /var/backups/vacaytracker      # keeps the copies of the last 30 days
deploy/backup.sh /var/backups/vacaytracker 90   # or of the last 90
```

For a daily backup, add a line like this with `crontab -e`, as that user, who also has to be allowed to use Docker:

```cron
0 2 * * * /opt/vacaytracker/deploy/backup.sh /var/backups/vacaytracker >/dev/null
```

The copies contain names, email addresses and password hashes. Copy them to another machine as well, or they are lost together with the server.

To go back to a copy:

```bash
deploy/restore.sh /var/backups/vacaytracker/vacaytracker-2026-12-28-020000.db
```

This first checks a copy of the copy and brings it to the current version, while the API is still running. If that does not work, the script says so and changes nothing. Then it stops the API, replaces the database and starts the API again. Should it not finish, run it again.

If that does not help because the old database is damaged, move it out of the way and run the script once more:

```bash
docker compose stop api
docker compose run --rm --no-deps -u root api sh -c 'cd /app/data && dir=damaged-$(date +%s) && mkdir $dir && mv vacaytracker.db* $dir/'
```

Changes made after the backup are gone, but the replaced database stays in the volume in case it was the wrong decision. The script prints its directory. To go back to it, make a copy of it and restore that:

```bash
docker compose exec -u root -e DB_PATH=/app/data/replaced-2026-12-28-093000/vacaytracker.db api ./server backup /tmp/replaced.db
docker compose cp api:/tmp/replaced.db /var/backups/vacaytracker/vacaytracker-replaced.db
docker compose exec -u root api rm /tmp/replaced.db
deploy/restore.sh /var/backups/vacaytracker/vacaytracker-replaced.db
```

---

## A Forgotten Password

An admin sets a new one under Users. If the only admin forgot theirs, run this on the server:

```bash
docker compose exec api ./server reset-password admin@company.com
```

It prints a random password for that user and signs them out everywhere. It works for every user.

---

## Logs and Monitoring

```bash
docker compose ps                  # are both containers healthy?
docker compose logs -f api
docker compose logs --since 24h api | grep -E 'ERROR|SECURITY'
```

`GET /health` answers 200 while the API runs. Let an uptime monitor ask for `https://vacay.example.com/health`.

Docker keeps up to 100 MB of logs per container (the `local` logging driver).

---

## Other Setups

### The proxy

The API limits failed logins per client address. Behind a proxy it only sees the proxy's address, so `TRUSTED_PROXIES` tells it which proxy may name the client in `X-Forwarded-For`.

- The default is the address of a proxy on the Docker host: the gateway of the containers' network, which `docker-compose.prod.yml` fixes for this purpose.
- A proxy that runs elsewhere needs two changes: a private connection to the two ports, which are only published on the Docker host itself, and its exact address in `TRUSTED_PROXIES`. Every address in a range could name any client.
- If the variable is wrong, the header is ignored and all users share one limit. The access log then shows the same address for everybody: the proxy's.
- The proxy must replace the header, not add to it, and the API must not be reachable past the proxy. Otherwise a client can make up a new address for every login attempt. Before Docker 28, computers in the same network segment could reach a port that is published on `127.0.0.1`.

Another proxy than nginx has to do what `deploy/nginx.conf` does: send `/api/` and `/health` to port 3001 and the rest to port 3000, and set `Host`, `X-Forwarded-For` and `X-Forwarded-Proto`.

### More than one API container

Not supported. SQLite, the limits, the waiting emails and the newsletter's schedule all belong to one process.

---

## Related Documents

- [08-security-checklist.md](./08-security-checklist.md) - Security configuration
- [10-development-workflow.md](./10-development-workflow.md) - Git workflow and CI
