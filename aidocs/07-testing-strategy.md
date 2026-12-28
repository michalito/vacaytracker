# 07 - Testing Strategy

> What is tested where, and how to write a test that finds bugs

## Table of Contents

1. [Running Tests](#running-tests)
2. [Backend](#backend)
3. [Frontend](#frontend)
4. [Deployment](#deployment)
5. [Rules](#rules)

---

## Running Tests

```bash
cd vacaytracker-api
make test                                            # Everything
go test ./internal/service/ -run TestVacation -v     # Some of it
make test-coverage                                   # Report in coverage.html
```

```bash
cd vacaytracker-frontend
npm test                                             # Everything
npm run test:watch                                   # Again after every change
npx vitest run src/lib/stores                        # Some of it
npm run test:coverage                                # Report in coverage/
```

CI also runs the Go tests in random order with the race detector. To do the same for the frontend, use `npx vitest run --sequence.shuffle.tests`.

---

## Backend

Tools: the standard library, `testify`, and `testing/synctest` where time matters.

| Level | Where | What for |
|-------|-------|----------|
| Whole application | `internal/server` | Real routes, middleware, services and database, over HTTP. The place for rules that several layers share: sessions, roles, limits, emails after a request. |
| Service with a database | `internal/service`, `testutil.SetupTestDB` | Business rules with transactions: balances, reviews, conflicts |
| Repository | `internal/repository/sqlite` | SQL, constraints, migrations, backup |
| Handler with mocks | `internal/handler`, `testutil.Mock*Repository` | Reading requests, status codes, errors that are hard to cause otherwise |
| Function | next to it | Calculations such as business days, or when the newsletter is due |

- `testutil.SetupTestDB` creates a database with all migrations in a temporary directory.
- `testutil.FailWrites` makes the database refuse one kind of write, to show that a transaction leaves nothing half done.
- `newApp` in `internal/server` starts the complete application. `withResend` replaces the email service with a local server, so no test sends a real email.
- A rule about balances or reviews needs the database. A mock would only repeat what the test expects.

---

## Frontend

Tools: Vitest with jsdom, Testing Library, `user-event`.

| Level | Where | What for |
|-------|-------|----------|
| Page | next to the page, e.g. `balances-page.test.ts` | What a person sees and does. Only the functions in `api/` are replaced; stores and components are the real ones. |
| Component | `__tests__/` next to it | Dialogs, forms, keyboard, accessible names |
| Store | `stores/*.test.ts` | Caching, overlapping requests, failures, what is reloaded after a change |
| Function | next to it | Dates, colours |

- Find elements the way people do: `getByRole`, `getByLabelText`. A test that needs a CSS class often points to missing semantics.
- SvelteKit's `$app` modules have doubles in `src/lib/__mocks__`. `mockBalance` there makes balances that add up.
- Stores live as long as the test file. Get a fresh one with `vi.resetModules()`, or give the scenario its own file.
- jsdom has no layout and only part of the browser's form handling. Look at such things in a browser.

---

## Deployment

The CI job "Deployment" builds the images, installs nginx, follows [the deployment guide](./09-deployment-guide.md) and runs `.github/check-deployment.sh`: signing in, an update, backup and restore (also of a copy that does not work), the login limit behind the proxy, the security headers.

There is no suite of end-to-end tests in a browser.

---

## Rules

1. **Fix a bug, add a test** that fails without the fix. Undo the fix once to see it fail.
2. **Test behaviour**, not how it is achieved. A test that has to change with every refactoring protects nothing.
3. **One reason to fail.** Prefer one scenario that tells a story over ten copies that differ in a value; use a table for those.
4. **No sleeping.** Use `synctest` in Go, and fake timers or `findBy...` in the frontend.
5. **No dependence on the day, time zone or order** in which tests run.

---

## Related Documents

- [10-development-workflow.md](./10-development-workflow.md) - What CI checks
