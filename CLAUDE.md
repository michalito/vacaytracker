# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

VacayTracker is an employee vacation tracking application with role-based access control (Admin/Employee), email notifications via Resend, and team calendar visualization. Uses a beach/vacation theme throughout the UI.

## Tech Stack

**Frontend (`vacaytracker-frontend/`):**
- Svelte 5 with Runes (`$state`, `$derived`, `$effect`, `$props`)
- SvelteKit 3.x for routing and SSR, built with `@sveltejs/adapter-node` (Node 22.17+ required)
- Vite 8 (Rolldown) with `@sveltejs/vite-plugin-svelte` 7
- Bits UI v2.x for headless accessible components (compound component API, no preprocessor)
- Tailwind CSS v4 with CSS-native `@theme` configuration
- TypeScript 6.0.x
- Lucide Svelte for icons

**Dependency pins to keep** (in `package.json`, which can't hold comments):
- `typescript` is `~6.0.x` because `typescript-eslint` supports TypeScript < 6.1.
- `overrides.runed` forces runed ^0.38: bits-ui 2.24.x pins `runed ^0.35`, whose optional SvelteKit peer is `^2`. runed 0.38's only breaking change is `runed/kit`, which bits-ui doesn't use. Drop the override once bits-ui depends on runed ≥ 0.38.

**Backend (`vacaytracker-api/`):**
- Go 1.27+
- Gin web framework
- SQLite with modernc.org/sqlite (CGo-free, `CGO_ENABLED=0`)
- golang-jwt/jwt v5 for authentication
- Resend API for email, with a small client of our own (`internal/resend`): the official SDK hides the status codes that retries depend on

## Development Commands

**Frontend:**
```bash
cd vacaytracker-frontend
npm run dev                # Vite dev server at localhost:5173
npm run check              # svelte-check type checking
npm run check:watch        # Watch mode
npm run build              # Production build
npm run lint               # ESLint (flat config: eslint.config.js)
npm run format             # Prettier (.prettierrc: tabs, single quotes, width 100)
npm test                   # Vitest unit + component tests
```

**Backend:**
```bash
cd vacaytracker-api
make run                   # Run server (or: go run ./cmd/server)
make build                 # CGO_ENABLED=0 go build
make test                  # go test -v ./...
make test-coverage         # Test with coverage report
make lint                  # gofmt, go vet, staticcheck (the same in CI)

# Run tests for a specific package
go test -v ./internal/service/...

# Run specific test function
go test -v -run TestFunctionName ./internal/service/...
```

**Docker (from project root):**
```bash
docker compose up --build          # Start full stack (API: localhost:32804, Frontend: localhost:32805)
docker compose down                # Stop containers
docker compose logs -f frontend    # Follow frontend logs
docker compose logs -f api         # Follow API logs
docker compose -f docker-compose.prod.yml up -d --build --wait   # Production setup, needs a filled in .env
```

### Deployment

`aidocs/09-deployment-guide.md` leads from an empty server to a running installation. CI follows it with every pull request (`.github/workflows/ci.yml` and `.github/check-deployment.sh`), so change them together.

- Production serves the frontend with `node build` (adapter-node). There is no `/api` proxy in that server: nginx on the Docker host (`deploy/nginx.conf`) sends `/api` to the Go service. The browser therefore sees one origin, and the API has no CORS headers.
- adapter-node no longer reads `ORIGIN`; behind a TLS proxy it needs `PROTOCOL_HEADER=x-forwarded-proto`.
- Both images run as a user without privileges. Only the development setup runs the API as root, because of volumes from before that.
- Never copy the database file of a running API (WAL). `deploy/backup.sh` uses `server backup <file>` (`internal/repository/sqlite/backup.go`), and `deploy/restore.sh` puts a copy back. It checks and migrates the copy (`server migrate`) before it stops the API.

## Architecture

### Frontend

**Routing** uses SvelteKit file-based routing with a `(app)` group for authenticated pages:
- `/` — Login page
- `/(app)/dashboard` — Employee dashboard
- `/(app)/calendar` — Team calendar
- `/(app)/settings` — User settings
- `/admin/*` — Admin routes (users, balances, settings)

The `(app)/+layout.svelte` enforces authentication (redirects to `/` if not authenticated) and renders the shared shell (UnifiedHeader, DecorativeBackground, Footer).

**SvelteKit config** lives in `vite.config.ts` as `sveltekit({ ... })` plugin options (SvelteKit 3 has no `svelte.config.js`; ESLint reads it through `@sveltejs/load-config`). `tsconfig.json` extends `$app/tsconfig`, which `svelte-kit sync` generates into `node_modules/$app`.

**Imports** use Node subpath imports instead of the old `$lib` alias: `#lib/*` → `./src/lib/*` (`package.json` `imports`). Always include the extension: `#lib/stores/auth.svelte.js`, `#lib/api/admin.js`, `#lib/types/index.js`, `#lib/components/ui/Button.svelte`.

**Bits UI** provides headless accessible components via a compound component API (e.g., `<Dialog.Root>`, `<Dialog.Content>`). No preprocessor needed. Components use data attributes for styling (`data-[state=open]`, `data-[highlighted]`, etc.) and `bind:open`/`bind:value` for state management. A `<Tooltip.Provider>` wraps the app in the root `+layout.svelte` (component tests wrap tooltip users in `ui/__tests__/TooltipHarness.svelte`).

**Dialogs** use the shared `ui/Modal.svelte` (Dialog) or `ui/ConfirmDialog.svelte` (AlertDialog) rather than raw Bits parts, which gives every dialog the labelled close button, enter/exit transitions and the close contract below:
- Bits calls `onOpenChange` **only for its own closes** (Escape, overlay, close button), never when code sets `open = false`. Don't put cleanup there.
- Initialise form state when the dialog **opens** (`$effect.pre(() => { if (open) untrack(reset) })`, or in the function that opens it).
- Put post-close cleanup in `onClosed`, which wraps Bits `onOpenChangeComplete` and fires after **every** close.
- A dialog is `inert` from the moment it starts closing, so the second click of a double click cannot repeat its action.
- While the dialog's action runs, pass `isSubmitting` (`Modal`) or `isLoading` (`ConfirmDialog`) and disable the Cancel button, so the dialog cannot be dismissed before the outcome is known. `Modal` also locks its fields then (`ui/LockableFields.svelte`, which forms outside of dialogs can use too).

**Other Bits UI conventions:**
- `ui/Tooltip.svelte` takes a `child` snippet: spread its `props` onto a single element instead of nesting a button inside Bits' trigger button.
- To combine two triggers on one element (tooltip + popover), render `<Popover.Trigger {...tooltipProps}>` inside `<Tooltip.Trigger>`'s `child` snippet.
- Floating content inside a dialog (e.g. the date range calendar) must be portalled (`<Portal>`). The dialog's transform and `backdrop-filter` create a containing block that would clip it.
- Enter/exit transitions use the `presence-pop` (content) and `presence-fade` (overlays) utilities from `app.css`. Bits sets `data-starting-style`/`data-ending-style` and waits for the transition before unmounting.

**Navigation** uses `page` from `$app/state` (`$app/stores` was removed in SvelteKit 3) and wraps internal hrefs and `goto()` targets in `resolve()` from `$app/paths` (enforced by ESLint):
- Paths have **no leading slash**: `resolve('dashboard')`, `resolve('admin/users')`, `asset('logo.webp')`. Only route IDs start with `/` (`resolve('/')`).
- `resolve()` is typed to real page routes. To ask "is the user inside a section" (e.g. `/admin`, a layout without its own page), match `page.route.id` instead of building a path.
- `goto()` rejects destinations that aren't app routes; use `window.location.href` for external URLs.

**Security headers**: The content security policy is in `vite.config.ts` (`csp`), the other headers in `src/hooks.server.ts`. Scripts, fonts, images and requests may only use the application's own origin, so add packages (`@fontsource-variable/nunito`) or files in `static/` instead of links to other sites. The emails link to `static/logo.png`; pages use the sharper `logo.webp`. The originals are in `assets/`.

**Secure contexts**: Over plain `http` browsers lack APIs such as `crypto.randomUUID()` and the clipboard. Use `$props.id()` for element IDs.

**API proxy** in `vite.config.ts`: `/api` requests proxy to `VITE_API_URL || 'http://localhost:3000'`.

**Stores** (`src/lib/stores/*.svelte.ts`) are module-level singletons using runes, not context-based providers:
```typescript
function createSomeStore() {
  let value = $state(initialValue);
  const computed = $derived(/* ... */);
  return { get value() { return value; }, get computed() { return computed; } };
}
export const someStore = createSomeStore();
```

**API client** (`src/lib/api/client.ts`) provides a generic `request<T>()` function with automatic JWT Bearer token injection. Errors throw `ApiException` with `code`, `message`, `status`, and optional `details`. Each domain has its own API module (auth.ts, vacation.ts, admin.ts, calendar.ts, settings.ts).
- When the server refuses a token (`AUTH_TOKEN_*`), the client forgets it and the auth store loads the login page, unless a new token is on its way (`replaceAuthToken`). Any other failure leaves the session alone.

**Vacation data in the stores** (cached for up to 5 minutes: `isFresh()`, `#lib/utils/cache.js`):
- `vacation.balances` has the user's balances of this vacation year and the next, as the API computed them. Never derive them from the requests. `GET /api/vacation/requests` returns both, and `vacation.fetchRequests()` updates both. If that fails, `vacation.error` is set and the next fetch skips the cache.
- `available` is what new requests can take, `left` what approvals can take (without the pending days). Employees see `available`, admins see and correct `left`.
- Change requests, balances and users through the stores, not the API modules: each change reloads what depends on it (requests, balance, users, pending list, team calendar). The answer to a change may be shown at once, but only a fetch that started after it is final: something else can have changed in the meantime. When the server refuses because the data was out of date (`isStateConflict`), the store reloads it and rethrows, so show the server's message.
- Send only what an admin changed in a form (`changesBetween()`, `#lib/utils/changes.js`): sending the rest would take back what another admin has changed since the form was loaded.
- Fetches overlap. Use `createSequence()` (`#lib/utils/sequence.js`) to drop the answer to any fetch but the latest.
- A failed refresh keeps the old data visible. Pages say so with `ui/LoadError.svelte` (`vacation.error`, `admin.errors`, `calendar.overviewError`).
- `admin.users` is one page of a filtered list. Figures about the whole team come from the API (`admin.pagination.total`, `admin.totalBalance`).
- Stores outlive navigation, so signing out does a full page load (`restartAtLogin()`).
- Stores also outlive a test, but not a test file: reset them with `vi.resetModules()` or give the scenario its own file. `npx vitest run --sequence.shuffle.tests` finds tests that depend on their order.

### Backend

**Dependency injection** wiring in `internal/server/server.go` (`server_test.go` tests the complete application on a database of its own):
```
DB → Repositories (user, vacation, balance, settings)
  → Services (auth, vacation, user, settings, email, newsletter)
    → Handlers (health, auth, vacation, admin, settings)
```

**Middleware chain** (`internal/server/router.go`): Logger → Recovery → SecurityHeaders → SecurityLogging → (per-group: AuthMiddleware, AdminMiddleware)

**Route groups**:
- `/health` — Public health check
- `/api/auth/login` — Public, 5 failed logins per minute and client address
- `/api/auth/*`, `/api/vacation/*`, `/api/settings/*` — Authenticated (AuthMiddleware), 100 requests per minute and user
- `/api/admin/*` — Authenticated + admin role (AuthMiddleware + AdminMiddleware)

**Sessions**: The JWT only names the user (`sub`) and the password it was issued for (`pwk`). `AuthMiddleware` loads the user for every request, so handlers get the current role and a deleted user or changed password ends the session at once. Never put permissions into the token.

**Passwords**: New ones need 8 characters (`dto/request.go`, `HashPassword`, `getPasswordError()` in the frontend). The login takes shorter ones, or people with an older password would be locked out. Admins set a new password for others, never for themselves; `server reset-password <email>` is for the only admin.

**Request bodies** with a field that the DTO doesn't have are refused (`dto/validation.go`), so change both sides of the API together.

**Error handling**: Services return `*dto.AppError` (`internal/dto/errors.go`: code, message, HTTP status) for broken business rules and pass unexpected errors on unchanged. Handlers hand every service error to `respondError` (`internal/handler/respond.go`; middleware uses `AbortWithError`), which logs unexpected ones and answers 500.

**Transactions**: Work that reads and then writes runs in `Transactor.WithinTx`, which hands out repositories bound to the transaction. So does reading things that must fit together, such as a user's requests and balance. The database has one connection, so using any other repository inside the function deadlocks. Write transaction bodies as plain functions (`approveRequest(ctx, tx, ...)`), not service methods, so that the service's own repositories are out of reach.

**Vacation balance**: No column stores a balance. `BalanceRepository` computes it for a vacation year (`domain/balance.go`), which begins on the first day of the month `vacationResetMonth`: yearly days (`users.yearly_days`, or the default for everybody with `NULL`) plus corrections, minus the days of the requests (`vacation_days`, one row per day that counts).
- A day counts in the vacation year it is in, so a request can take days from two years. Nothing carries over and nothing runs when a year begins.
- Pending requests reserve their days: creating one needs `Available()`, approving one `Left()` (`requireDays` in `service/balance.go`).
- Reviewed requests cannot be cancelled or reviewed again. `Review` and `DeletePending` check that in SQL.
- An admin's correction says how many days are left, and only the difference is stored. It carries the balance the admin saw (`expectedFrom`, `expectedDaysLeft`) and is refused with `BALANCE_CHANGED` if that is no longer the current one. The days left of a new user carry `expectedFrom` as well.
- Test these rules against `testutil.SetupTestDB`, not mocks.

**Email**: Handlers tell the `EmailService` what happened (`RequestCreated`, `RequestReviewed`, `UserCreated`, `PasswordReset`); it decides who gets which email and puts it in the outbox (`internal/service/outbox.go`), so sending never blocks or fails a request.
- The outbox is one goroutine with a queue in memory: one email at a time, retries only for temporary errors, and one idempotency key per email so that a retry cannot deliver it twice. `Server.Run` empties it on shutdown, after the requests and the newsletter have ended. Whatever could not be sent is logged as `[EMAIL ERROR]` with its recipient.
- Templates are the files in `internal/service/emails/`: per email an `.html` and a `.txt` that fill in the blocks of `layout.html` and `layout.txt`. A template that only contains white space does not replace a block's default. Emails, previews and test emails share `emailTemplate.render`.
- Tests replace Resend: `newTestEmailService` in `internal/service`, `withResend` (via `RESEND_BASE_URL`) in `internal/server`.

**Newsletter**: `NewsletterService.RunSchedule` checks every hour whether the newsletter is due; it runs as long as the server does. "Today" follows `TZ`. The sending date is saved before the emails are queued, so a failure can lose a newsletter but not send it every hour. A lock keeps the schedule and an admin from sending it at the same time. An admin sends the newsletter with the frequency they have seen (`expectedFrequency`), and is refused with `FREQUENCY_CHANGED` if that is no longer the saved one. Everything in it, the recipients and the frequency included, is read in one transaction (`edition`). The numbers are those of the last complete week or month, depending on the frequency. Only admins get the list of low balances (`renderFor`).

**Migrations**: SQL files in `migrations/`, embedded in the program and run at server startup. They get the server's day as `:today`; SQLite's `date('now')` is in UTC.

## Svelte 5 Patterns

Use runes for reactivity:
```svelte
<script lang="ts">
  let count = $state(0);                    // Reactive state
  let doubled = $derived(count * 2);         // Computed value
  let { name, onclick }: Props = $props();   // Component props
  let { open = $bindable(false) } = $props(); // Two-way bindable prop
  $effect(() => { /* side effects */ });
</script>
```

For runes in `.ts` files, use `.svelte.ts` extension:
```typescript
// auth.svelte.ts
function createAuthStore() {
  let user = $state<User | null>(null);
  const isAuthenticated = $derived(user !== null);

  return {
    get user() { return user; },
    get isAuthenticated() { return isAuthenticated; },
  };
}
export const auth = createAuthStore();
```

**Toast notifications**: `import { toast } from '#lib/stores/toast.svelte.js'` then `toast.success('Title')`, `toast.error('Title', 'Description')`, or `toast.add('info', 'Title', 'Desc', duration)`.

## Tailwind v4

Configure theme in CSS (no `tailwind.config.js`):
```css
@import "tailwindcss";

@theme {
  --color-ocean-500: oklch(0.55 0.18 220);
  --color-sand-200: oklch(0.9 0.04 80);
  --color-success: oklch(0.65 0.20 145);
}
```

Theme colors: `ocean-*` (primary blue), `sand-*` (neutral warm), semantic (`success`, `warning`, `error`, `pending`, `approved`, `rejected`).

Custom animations are defined in `app.css` (fadeIn, slideUp, scaleIn, wave, float, shimmer, etc.).

## User Roles

- **Admin (Captain)**: Full access, approve/reject requests, manage users
- **Employee (Crew)**: Submit requests, view balance and team calendar

## Date Handling

- **API input format**: DD/MM/YYYY (EU) for vacation requests — the backend `parseDDMMYYYY` parses this. The start date of a user is YYYY-MM-DD.
- **Storage/display format**: YYYY-MM-DD (ISO) in database and frontend state
- Business days calculation respects the weekend policy (`excludeWeekends` + `excludedDays`). The frontend preview (`calculateBusinessDays`) mirrors the API and gets the policy from `GET /api/settings/public`, which employees can read (`/api/admin/settings` is admin-only).
- Parse `YYYY-MM-DD` strings with `parseISODate()` (local), compare them as strings, or count days with `daysBetween()`. `new Date('YYYY-MM-DD')` is UTC midnight and shifts the day in non-UTC timezones.
- Vacation views take the current day from `clock.today` (`#lib/stores/clock.svelte.js`, `YYYY-MM-DD`), not from `new Date()`: it is reactive, so a page left open overnight moves on. The API goes by the day of the server, which can be in another time zone. Pages reload what depends on it with `everyQuarterHour()` (same file), because a day begins at a quarter of an hour everywhere.
- Bits UI date pickers use `@internationalized/date` `DateValue` — converted to the API's format via `dateValueToApiFormat()`

## Environment Variables

Required:
- `JWT_SECRET` — Token signing key (32+ bytes, enforced)
- `ADMIN_PASSWORD` — Initial admin password

Email (optional):
- `RESEND_API_KEY`, `EMAIL_FROM_ADDRESS`, `EMAIL_FROM_NAME`; without the first two nobody gets emails
- `RESEND_BASE_URL` (default: `https://api.resend.com`), for a stand-in during tests

Server:
- `PORT` (default: 3000), `ENV`, `APP_URL`
- `TRUSTED_PROXIES` (default: none; `docker-compose.prod.yml`: the gateway of its network, for a proxy on the Docker host) — comma-separated addresses or CIDR ranges of the reverse proxies whose `X-Forwarded-For` is believed. The login limit and the logs identify clients by it (`c.ClientIP()`)
- `TZ` (default: UTC in Docker) — decides which day is "today" when a request is checked for past dates and when the newsletter is due

Database:
- `DB_PATH` (default: ./data/vacaytracker.db)

## API Reference

- Backend runs on `http://localhost:3000` (dev) with `/api/` prefix
- Frontend proxies API requests in dev mode via Vite
- Auth: JWT Bearer token in `Authorization` header, stored in localStorage
- Auth middleware stores the user's ID and role in the Gin context (`middleware.GetUserID`, `middleware.GetUserRole`)
- See `aidocs/02-api-specification.md` for full endpoint documentation

## aidocs/ Reference

The `aidocs/` directory describes the application as it is. Update it together with the code:
- `00-architecture-overview.md` — The parts, how they work together, design decisions
- `01-database-schema.md` — Meaning of the tables, migrations
- `02-api-specification.md` — Complete REST API documentation
- `06-component-inventory.md` — What exists where: services, handlers, components, stores
- `07-testing-strategy.md` — Which kind of test for what, helpers
- `08-security-checklist.md` — What protects what, known limitations
- `09-deployment-guide.md` — Installation, settings, update, backup
- `10-development-workflow.md` — Branches, commits, CI

## Important Guidelines

- If uncertain about Svelte implementation, read the latest Svelte 5 docs first
- If uncertain about Go implementation, research the latest Go docs first
- Always ensure our approach aligns with the documentation in `aidocs/`
- Bits UI uses compound component patterns — no preprocessor or build transforms needed
- After changes, ensure to rebuild the containers
