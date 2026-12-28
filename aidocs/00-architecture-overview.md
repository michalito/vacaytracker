# 00 - Architecture Overview

> What the parts of VacayTracker are, how they work together, and why

Conventions for writing code are in [CLAUDE.md](../CLAUDE.md). This document explains the design behind them.

## Table of Contents

1. [What It Does](#what-it-does)
2. [Technology](#technology)
3. [System](#system)
4. [Backend](#backend)
5. [Frontend](#frontend)
6. [What Happens When](#what-happens-when)
7. [Design Decisions](#design-decisions)
8. [Documentation](#documentation)

---

## What It Does

Employees request vacation, admins approve or reject it, and everybody sees who is away.

| | Employee (Crew) | Admin (Captain) |
|---|---|---|
| Request and cancel vacation, see the own balances | Yes | Yes |
| See the team calendar | Yes | Yes |
| Choose which emails to get, change the own password | Yes | Yes |
| Approve and reject requests | No | Yes |
| Manage users and balances | No | Yes |
| Change settings, send the newsletter | No | Yes |

---

## Technology

| Part | Technology |
|------|------------|
| Frontend | Svelte 5 (runes), SvelteKit 3 with adapter-node, Vite, TypeScript, Tailwind CSS 4, Bits UI |
| Backend | Go, Gin, SQLite through `modernc.org/sqlite` (no CGo), `golang-jwt/jwt`, bcrypt |
| Email | Resend |
| Operation | Docker Compose, nginx on the server |

Exact versions: `vacaytracker-api/go.mod` and `vacaytracker-frontend/package.json`.

---

## System

```
              https                      http, only on the server
 Browser ───────────────► nginx ──┬──► Frontend (Node)   pages, scripts, images
                                  │
                                  └──► API (Go) ──┬──► SQLite, one file in a Docker volume
                                     /api, /health└──► Resend (emails)
```

The browser loads the pages from the frontend and then talks to the API directly, under the same address. The frontend server does not call the API itself, and knows nothing about who is signed in. In development Vite takes the place of nginx and passes `/api` on.

There is one API process. It also sends the waiting emails and the newsletter, and counts requests for the limits, all in memory. A second process would send newsletters twice and count half.

---

## Backend

```
Request
  │
  ▼
middleware   logs, panics, security headers, session, role, limits
  ▼
handler      reads the request, calls services, writes the answer
  ▼
service      business rules, transactions, emails
  ▼
repository   SQL
  ▼
SQLite
```

| Package | Contains |
|---------|----------|
| `cmd/server` | Entry point: runs the API, `server migrate` or `server backup <file>` |
| `internal/server` | Puts everything together (`server.go`), routes (`router.go`), start and shutdown |
| `internal/config` | Settings from the environment |
| `internal/middleware` | Sessions, roles, limits, logs, security headers |
| `internal/handler` | One type per group of routes |
| `internal/service` | Business rules, emails and their templates, newsletter |
| `internal/repository` | Interfaces, and their implementation for SQLite |
| `internal/domain` | Users, requests, settings |
| `internal/dto` | Shapes of requests and answers, errors of the API |
| `internal/resend` | Client for the Resend API |
| `migrations` | SQL files, embedded in the program |

Every layer only knows the one below it. Services get repositories as interfaces, so that a transaction can hand them others that are bound to it.

---

## Frontend

```
routes       pages, layouts that check who may see them
  ▼
components   features/ (vacation, admin, calendar ...) built from ui/
  ▼
stores       data that several pages share, and every change to it
  ▼
api          one function per endpoint, session token, errors
```

| Route | Page | For |
|-------|------|-----|
| `/` | Login | Everybody |
| `/dashboard` | Balance, own requests, team; for admins also pending requests | Signed-in users |
| `/calendar` | Team calendar by week and month | Signed-in users |
| `/settings` | Password and email preferences | Signed-in users |
| `/admin/users`, `/admin/balances`, `/admin/settings` | Administration | Admins |

The layouts only decide what is shown. What someone may do is decided by the API, for every request.

---

## What Happens When

### Someone signs in

1. `POST /api/auth/login` checks the password and returns a token that is valid for 24 hours. It names the user and the password it was issued for, but no role.
2. The browser keeps the token in `localStorage` and sends it with every request.
3. For every request, `AuthMiddleware` loads the user from the database. A new role applies at once, and the session ends at once if the user was deleted or changed their password.
4. When the API refuses the token, the frontend forgets it and loads the login page.

### Someone requests vacation

1. `VacationService.Create` checks the dates, counts the days that the weekend policy does not exclude, and refuses the request if it overlaps with another one or takes more days than are available. A vacation over the turn of the vacation year takes days from both years.
2. The request is `pending`. It reserves its days, so that several requests together cannot take more than there is.
3. Requests of admins are approved at once.
4. The employee gets a confirmation, and the admins are asked for a decision.

### An admin decides

1. Approving changes the status, if enough days are left. Both happens in one transaction. Usually there are enough, because the request has reserved them, but an admin can have reduced the balance.
2. Only pending requests can be approved, rejected or cancelled. SQL checks this while it writes, so of two admins who click at the same time, one gets an error.
3. The employee gets an email.

### A new vacation year begins

Nothing has to happen. A vacation year starts on the first day of the month in the settings, and everybody has their yearly days in it: their own number, or the default. Vacations count in the year that their days are in, no matter when they were requested or approved. Days that are left do not carry over; an admin can add them with a correction.

### An email is sent

The handler tells the `EmailService` what happened and answers the request. The service decides who gets which email and puts it in the outbox, a queue in memory that sends one email after the other and repeats after temporary failures. What could not be sent is logged. On shutdown the outbox gets 15 seconds to finish.

### The newsletter is due

Every hour the API checks whether the newsletter is due today and has not been sent yet. It saves the sending date first and queues the emails second: a failure in between loses one newsletter, instead of sending it again every hour.

---

## Design Decisions

| Decision | Reason |
|----------|--------|
| SQLite with one connection | A team's data is small, and a single file needs no server, is easy to back up and makes transactions simple. |
| Balances are computed, not stored | A stored number has to be changed by every approval, reset every year, and is wrong for good after one mistake. A few hundred rows are quickly counted. |
| Admins correct the days left, but the difference is stored | "12 days left" is what an admin knows. The difference stays right when requests are approved later. |
| The API loads the user for every request | One indexed lookup in a local file. In exchange, the role is always current and sessions can be ended. |
| Repositories run inside `Transactor.WithinTx` | Checks and the writes that depend on them happen together or not at all. |
| The frontend changes data through stores | A change affects several places, e.g. an approval the pending list, the balance and the calendar. The store knows them all. |
| Emails do not block requests | Resend can be slow or down, but the request has been saved. |
| A client for Resend of our own | The official one hides the status codes that decide whether to try again. |
| Bits UI | Accessible behaviour without a look of its own. |

---

## Documentation

| Document | Content |
|----------|---------|
| [CLAUDE.md](../CLAUDE.md) | Commands and conventions |
| [01-database-schema.md](./01-database-schema.md) | Tables and migrations |
| [02-api-specification.md](./02-api-specification.md) | Endpoints and error codes |
| [06-component-inventory.md](./06-component-inventory.md) | What exists where |
| [07-testing-strategy.md](./07-testing-strategy.md) | How the code is tested |
| [08-security-checklist.md](./08-security-checklist.md) | What protects what |
| [09-deployment-guide.md](./09-deployment-guide.md) | Installation and operation |
| [10-development-workflow.md](./10-development-workflow.md) | Branches, commits, CI |
