# 01 - Database Schema

> Tables, their rules, and how to change them

The schema itself is `vacaytracker-api/migrations/*.sql`. This document explains what the SQL does not say.

## Table of Contents

1. [Overview](#overview)
2. [Conventions](#conventions)
3. [Tables](#tables)
4. [Migrations](#migrations)
5. [First Start](#first-start)

---

## Overview

```
users ──────────< vacation_requests          settings            schema_migrations
  id                user_id                    one row             applied migrations
                    reviewed_by (admin)
```

- Deleting a user deletes their requests (`ON DELETE CASCADE`).
- Deleting an admin keeps the requests they reviewed, without the reviewer (`ON DELETE SET NULL`).

The API opens the database with one connection, WAL mode, foreign keys, and transactions that take the write lock when they begin (`internal/repository/sqlite/sqlite.go`).

---

## Conventions

| What | How |
|------|-----|
| IDs | UUIDs as text, created by the services |
| Dates | `YYYY-MM-DD` as text, so that comparing and sorting them works |
| Timestamps | UTC as text. SQLite writes `2026-12-28 09:00:00`, Go writes RFC 3339 (`reviewed_at`). The `timestamp` type reads both. |
| `updated_at` | Set by a trigger with every update |
| Nested values | JSON as text, see `email_preferences`, `weekend_policy` and `newsletter` |

---

## Tables

### users

| Column | Meaning |
|--------|---------|
| `email` | Unique, used to sign in |
| `password_hash` | bcrypt |
| `role` | `admin` or `employee` |
| `vacation_balance` | Days left. Approving a request deducts its days. **Not** a yearly allowance. |
| `start_date` | First day at work, optional |
| `email_preferences` | Which emails the user wants, see below |

```json
{ "vacationUpdates": true, "weeklyDigest": false, "teamNotifications": true }
```

| Field | Emails |
|-------|--------|
| `vacationUpdates` | About the user's own requests |
| `weeklyDigest` | The newsletter |
| `teamNotifications` | New requests to review, for admins |

### vacation_requests

| Column | Meaning |
|--------|---------|
| `start_date`, `end_date` | First and last day, both included |
| `total_days` | Days that count under the weekend policy at the time of the request. Later changes of the policy do not change it. |
| `reason` | From the employee, optional |
| `status` | `pending`, then `approved` or `rejected` for good. Cancelling deletes a pending request. |
| `reviewed_by`, `reviewed_at`, `rejection_reason` | The decision |

### settings

A single row with the ID `settings`.

| Column | Meaning |
|--------|---------|
| `weekend_policy` | `excludeWeekends`: whether `excludedDays` apply. `excludedDays`: weekdays that do not count, 0 (Sunday) to 6 (Saturday). |
| `newsletter` | `enabled`, `frequency` (`weekly`: every Monday, `monthly`: on `dayOfMonth`), `lastSentAt` |
| `default_vacation_days` | Balance of new users, and of all employees after a reset |
| `vacation_reset_month` | Stored and shown, but nothing happens in that month. Balances are only reset by an admin. |

---

## Migrations

The files are part of the program. At startup the API runs those that are not in `schema_migrations` yet, in the order of their names, each in its own transaction. If one fails, the API does not start. A database that has tables, but not from the first migration, belongs to another application and is refused.

To change the schema, add a file such as `002_add_departments.sql`. Never edit one that has been released: databases that already ran it would stay as they are.

There are no migrations back. Before an update, [make a backup](./09-deployment-guide.md#update).

---

## First Start

A new database has the default settings and no users. While there is no admin, the API creates one at startup from `ADMIN_EMAIL`, `ADMIN_PASSWORD` and `ADMIN_NAME`. After that it ignores these settings.
