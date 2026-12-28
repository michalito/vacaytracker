# VacayTracker

Employee vacation tracking application with role-based access control, email notifications, and team calendar visualization.

## Features

- **Role-based access**: Admin (Captain) and Employee (Crew) roles
- **Vacation requests**: Submit, approve, reject, and track vacation requests
- **Team calendar**: View team vacation schedules
- **Email notifications**: Emails about new and reviewed requests, sent with Resend
- **Newsletter**: Weekly or monthly summary of the team's vacations
- **Modern UI**: Beach/vacation themed interface built with Svelte 5

## Tech Stack

| Component | Technology |
|-----------|------------|
| Frontend | Svelte 5, SvelteKit, Tailwind CSS v4 |
| Backend | Go, Gin |
| Database | SQLite (embedded) |
| Email | Resend API |

## Quick Start

You need [Docker](https://docs.docker.com/get-docker/) with Docker Compose 2.20 or newer.

```bash
git clone https://github.com/michalito/vacaytracker.git
cd vacaytracker
docker compose up --build
```

Open http://localhost:32805 and sign in as `admin@company.com` with the password `password123`.

This is the development setup: it reloads the frontend when you change a file, uses passwords that everybody knows, and is only reachable from your own computer. **To run VacayTracker for a team, follow the [deployment guide](aidocs/09-deployment-guide.md)**, which also covers updates and backups.

### Settings

The development setup needs none. To change something, such as the admin's address or the email settings, copy `.env.example` to `.env` and edit it. The file explains each setting. `ADMIN_EMAIL` and `ADMIN_PASSWORD` only matter while there is no admin yet.

### Docker Commands

```bash
docker compose up --build        # Start, or rebuild after a change of the API
docker compose up --build -d     # The same in the background
docker compose logs -f api       # Follow the logs of the API (or: frontend)
docker compose ps                # Are the containers healthy?
docker compose down              # Stop
docker compose down -v           # Stop and DELETE THE DATABASE
```

| Service | Address | Port set in `docker-compose.yml` |
|---------|---------|----------------------------------|
| Frontend | http://localhost:32805 | `frontend.ports` |
| API | http://localhost:32804 | `api.ports` |

## Emails

VacayTracker sends emails with [Resend](https://resend.com). Without the settings below it works the same, but nobody gets emails.

| Email | Who gets it |
|-------|-------------|
| Welcome | A new user, with their temporary password |
| New password | A user whose password an admin has replaced |
| Request submitted | The employee who submitted it |
| Request approved, request rejected | The employee, once an admin has decided |
| New request | The admins |
| Newsletter | Everybody who subscribed to it |

Except for the two with a password, people choose in their settings which ones they want.

1. Create an account at [resend.com](https://resend.com) and an API key.
2. Verify your domain there. To try it out without a domain, use `onboarding@resend.dev` as the sender. Resend then only delivers to the address of your own account.
3. Set both in `.env` and start the containers again:
   ```env
   RESEND_API_KEY=re_...
   EMAIL_FROM_ADDRESS=vacation@example.com
   ```
4. Sign in as an admin and send yourself a test email under Settings, Email Templates. If Resend refuses it, the page shows the reason.

The API logs every email it could not send: `docker compose logs api | grep "EMAIL ERROR"`

## Development

### Without Docker

You need Go 1.27 and Node.js 22.17 or newer.

```bash
cd vacaytracker-api
cp .env.example .env
make run              # http://localhost:3000
```

```bash
cd vacaytracker-frontend
npm install
npm run dev           # http://localhost:5173, sends /api to the API
```

### Checks

CI runs these for every pull request, and also starts the production setup in Docker (`.github/workflows/ci.yml`).

```bash
cd vacaytracker-api
make lint             # gofmt, go vet and staticcheck
make test
```

```bash
cd vacaytracker-frontend
npm run check         # Types
npm run lint
npm run format        # Formats the code, CI only checks it
npm test
npm run build
```

### Project Structure

```
├── vacaytracker-api/         # Go backend
│   ├── cmd/server/           # Entry point
│   ├── internal/             # Application code
│   └── migrations/           # Database migrations
├── vacaytracker-frontend/    # Svelte frontend
│   ├── src/routes/           # Pages
│   ├── src/lib/              # Components, stores and API client
│   └── static/               # Files served as they are
├── deploy/                   # nginx configuration, backup and restore
├── aidocs/                   # Documentation
├── docker-compose.yml        # Development
└── docker-compose.prod.yml   # Production
```

## License

[MIT](LICENSE)
