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
users ──┬───────< vacation_requests ───────< vacation_days
  id    │           id, user_id                request_id
        │           reviewed_by (admin)
        └───────< balance_corrections
                    user_id

settings            schema_migrations
  one row             applied migrations
```

- Deleting a user deletes their requests and corrections, and deleting a request its days (`ON DELETE CASCADE`).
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
| `email` | Used to sign in, in any case. The API refuses a second one that only differs in case, the database does not. |
| `password_hash` | bcrypt |
| `role` | `admin` or `employee` |
| `yearly_days` | Days per vacation year. `NULL`: `default_vacation_days` from the settings |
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
| `reason` | From the employee, optional |
| `status` | `pending`, then `approved` or `rejected` for good. Cancelling deletes a pending request. |
| `reviewed_by`, `reviewed_at`, `rejection_reason` | The decision |

### vacation_days

The days that a request takes, one row each: those that counted under the weekend policy at the time of the request. Later changes of the policy do not change them. Weekends and the like have no row.

Requests from before this table only had a number of days:
- The migration always keeps this number.
- Which days they are is certain if the weekend policy has not changed since the request, and otherwise a guess. Days of a vacation in two vacation years can then count in the wrong one. An admin can make up for it by correcting the balance, once the vacation year in question has begun.

### balance_corrections

| Column | Meaning |
|--------|---------|
| `day` | When an admin corrected the balance. The correction counts in the vacation year of this day. |
| `days` | How many days it added, or took away. Several corrections on one day are added up. |

### Balances

No column contains a balance. `internal/repository/sqlite/balance.go` computes it for a vacation year:

```
total     = yearly days (or the default) + corrections in this vacation year
left      = total - days of approved requests in this vacation year
available = left  - days of pending requests in this vacation year
```

### settings

A single row with the ID `settings`.

| Column | Meaning |
|--------|---------|
| `weekend_policy` | `excludeWeekends`: whether `excludedDays` apply. `excludedDays`: weekdays that do not count, 0 (Sunday) to 6 (Saturday). |
| `newsletter` | `enabled`, `frequency` (`weekly`: every Monday, `monthly`: on `dayOfMonth`), `lastSentAt` |
| `default_vacation_days` | Days per vacation year for everybody without `yearly_days` |
| `vacation_reset_month` | The vacation year begins on the first day of this month |

---

## Migrations

The files are part of the program. At startup the API runs those that are not in `schema_migrations` yet, in the order of their names, each in its own transaction. If one fails, the API does not start. A database that has tables, but not from the first migration, belongs to another application and is refused.

To change the schema, add a file such as `003_add_departments.sql`. Never edit one that has been released: databases that already ran it would stay as they are.

The statements can use the parameter `:today`, the day of the server (`TZ`). `date('now')` is the day in UTC, which can be in another vacation year.

| Migration | What it changes |
|-----------|-----------------|
| `001_init.sql` | The first tables |
| `002_vacation_years.sql` | Replaces the stored balances. Everybody keeps the days they had left, through a correction. Days that were already deducted for a vacation in the next vacation year come back, because they count there now. |

There are no migrations back. Before an update, [make a backup](./09-deployment-guide.md#update).

---

## First Start

A new database has the default settings and no users. While there is no admin, the API creates one at startup from `ADMIN_EMAIL`, `ADMIN_PASSWORD` and `ADMIN_NAME`. After that it ignores these settings.
