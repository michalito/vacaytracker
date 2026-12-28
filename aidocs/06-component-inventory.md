# 06 - Component Inventory

> What exists where, so that nothing gets built twice

One line per part. Parameters, props and return types are in the files themselves.

## Table of Contents

1. [Backend](#backend)
2. [Frontend](#frontend)

---

## Backend

Paths are relative to `vacaytracker-api/internal/`.

### Services

| Service | File | Responsible for |
|---------|------|-----------------|
| **AuthService** | `service/auth.go` | Passwords, login, tokens, who a token belongs to, email preferences, the first admin, `server reset-password` |
| **UserService** | `service/user.go` | Users, corrections of their balances, new passwords for them |
| **VacationService** | `service/vacation.go` | Requests: create, cancel, approve, reject, list; counting business days |
| **SettingsService** | `service/settings.go` | Weekend policy, newsletter, defaults |
| **EmailService** | `service/email.go` | Who gets which email; previews and test emails |
| **NewsletterService** | `service/newsletter.go` | Content, recipients and schedule of the newsletter |

`service/balance.go` has what several services need to check and correct balances within their transactions. How a balance is made up is in `domain/balance.go`.

Behind the `EmailService`: `service/outbox.go` (queue, repeated attempts), `service/email_templates.go` with the files in `service/emails/`, and `resend/` (client for the API).

### Handlers

| Handler | File | Routes |
|---------|------|--------|
| **HealthHandler** | `handler/health.go` | `/health` |
| **AuthHandler** | `handler/auth.go` | `/api/auth/*` |
| **VacationHandler** | `handler/vacation.go` | `/api/vacation/*` |
| **SettingsHandler** | `handler/settings.go` | `/api/settings/public` |
| **AdminHandler** | `handler/admin.go` | `/api/admin/*` |

All routes are listed in `server/router.go` and described in [02-api-specification.md](./02-api-specification.md). `handler/respond.go` turns errors into answers.

### Middleware

| Middleware | File | Purpose |
|------------|------|---------|
| **AuthMiddleware** | `middleware/auth.go` | Checks the token, loads its user, counts the request for the limit |
| **AdminMiddleware** | `middleware/auth.go` | Lets only admins through |
| **RateLimiter** | `middleware/ratelimit.go` | Limits for failed logins and for requests per user |
| **SecurityHeaders** | `middleware/security.go` | Headers of every answer |
| **SecurityLogging** | `middleware/logging.go` | Logs logins, refusals and changes by admins |
| **RecoveryMiddleware**, **AbortWithError** | `middleware/error.go` | Turn panics and errors into answers |

### Repositories

The interfaces are in `repository/interfaces.go`, the SQLite versions in `repository/sqlite/`: **UserRepository**, **VacationRepository**, **BalanceRepository**, **SettingsRepository**, and **Transactor**, which runs a function with repositories that share a transaction. `migrate.go` runs the migrations, `backup.go` copies the database.

---

## Frontend

Paths are relative to `vacaytracker-frontend/src/lib/`.

### Building Blocks (`components/ui/`)

| Component | Use |
|-----------|-----|
| **Button**, **Input**, **Checkbox**, **Select** | Forms. `Input` and `Select` bring their label; `Input` shows its error. |
| **Modal** | Every dialog. Handles focus, transitions and closing. |
| **ConfirmDialog** | "Are you sure?" |
| **LockableFields** | Fields that cannot be edited while they are being sent; part of every **Modal** |
| **Tooltip** | Hint for one element |
| **Card**, **StatsCard** | Boxes for content and for a single figure |
| **Badge**, **StatusBadge**, **Avatar** | Labels, the status of a request, a user's initials |
| **MultiSegmentRing** | Ring chart of the balance |
| **Pagination** | Pages of a list |
| **Skeleton**, **ListSkeleton**, **StatsCardSkeleton** | Placeholders while loading |
| **EmptyState**, **LoadError** | Nothing there, or it could not be loaded |
| **Toaster** | Shows the notifications of the `toast` store |

### Layout (`components/layout/`)

**UnifiedHeader** (navigation for everybody) with **AdminDropdown** and **UserMenu**, **Footer**, **DecorativeBackground**.

### Features (`components/features/`)

| Component | Shows |
|-----------|-------|
| `dashboard/`**EmployeeSection** | Own balance and requests, and who else is away |
| `dashboard/`**AdminSection** | Figures about the team and the requests to review |
| `dashboard/`**VacationBalanceCard** | Days available, waiting for approval, upcoming and used, and what is available next year |
| `vacation/`**RequestModal** | The form for a new request, with a preview of the days it takes |
| `vacation/`**RequestTabs**, **EnhancedRequestCard** | Own requests: pending, upcoming, past |
| `vacation/`**TeamVacationList**, **TeamVacationSection**, **AvatarRow**, **VacationAvatarItem** | Who is away now and soon |
| `calendar/`**CalendarHeader**, **FilterPanel** | Navigation and filter of the calendar |
| `calendar/`**MonthView**, **WeekView**, **DayCell**, **VacationEvent** | The calendar itself |
| `admin/`**PendingRequests** | Requests to review, with the dialogs for it |
| `admin/`**UserTable**, **UserModal** | List of users, form for one user |
| `admin/`**PasswordModal** | Gives a user a new password |
| `admin/`**BalanceEditor** | Corrects how many days one user has left |
| `admin/`**WeekendPolicy**, **NewsletterSettings**, **EmailTestPanel** | Parts of the settings page |
| `auth/`**PasswordChange**, **EmailPreferences** | The user's own settings |

### Stores (`stores/`)

| Store | Holds |
|-------|-------|
| **auth** | The signed-in user |
| **vacation** | Their requests, and their balances of this vacation year and the next |
| **admin** | Users, pending requests and settings |
| **calendar** | The team's vacations by month, the view and the filter |
| **toast** | Notifications |
| **clock** | Today's date, which changes at midnight. `everyQuarterHour()` reloads what depends on the day of the server |

### API (`api/`)

`client.ts` sends requests, adds the token and turns failures into `ApiException`. One module per group of routes: **authApi**, **vacationApi**, **calendarApi**, **settingsApi**, **adminApi**.

### Helpers (`utils/`)

| File | For |
|------|-----|
| `date.ts` | Parsing, formatting, calendar days, counting business days |
| `changes.ts` | What an admin changed in a form, so that only that is sent |
| `cache.ts` | How long loaded data is shown without asking for it again |
| `sequence.ts` | Ignoring outdated answers of overlapping requests |
| `colors.ts` | A colour per user |
| `limits.ts` | Limits that the API also enforces |
| `restart.ts` | Back to the login page with a fresh page load |

---

## Related Documents

- [00-architecture-overview.md](./00-architecture-overview.md) - How the parts work together
- [02-api-specification.md](./02-api-specification.md) - Endpoints
