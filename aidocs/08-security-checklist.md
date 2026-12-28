# 08 - Security

> What protects what, where it is implemented, and which risks remain

## Table of Contents

1. [Sign-in and Sessions](#sign-in-and-sessions)
2. [Who May Do What](#who-may-do-what)
3. [Limits](#limits)
4. [Input and Output](#input-and-output)
5. [Browser](#browser)
6. [Secrets and Data](#secrets-and-data)
7. [Logs](#logs)
8. [Known Limitations](#known-limitations)
9. [Checklists](#checklists)

---

## Sign-in and Sessions

`internal/service/auth.go`, `internal/middleware/auth.go`

| Topic | What happens |
|-------|--------------|
| Passwords | bcrypt with cost 10. New ones have 8 to 72 characters, and at most 72 bytes, because bcrypt takes no more. |
| Wrong email address or password | The same answer in the same time, so nobody learns who has an account. |
| Token | JWT, HS256, valid for 24 hours. Other algorithms, issuers and tokens without an expiry are refused. |
| Content of the token | The user's ID and a fingerprint of the password it was issued for. No role: that comes from the database with every request. |
| End of a session | At once if the user is deleted or gets another password, for everybody if `JWT_SECRET` changes. Signing out makes the browser forget the token. |
| Changing the password | Needs the current one. |
| Forgotten passwords | An admin sets a new one, but not for themselves: that would work without the current one. `server reset-password` does it for the only admin, on the server. |

---

## Who May Do What

`internal/server/router.go`, `internal/service/`

- Everything below `/api` needs a session, except for the login. Everything below `/api/admin` needs an admin. This is decided for the group of routes, so a new route cannot forget it.
- Employees only see and cancel their own requests.
- Everybody signed in sees the approved vacations of the team: names and dates, but no reasons and no balances. The same goes for the newsletter, which lists low balances only for admins.
- Admins cannot delete themselves or change their own role, and the last admin cannot be deleted or demoted.
- The frontend hides what someone may not do. That is a convenience and protects nothing.

---

## Limits

`internal/middleware/ratelimit.go`

| Limit | Counted per | Purpose |
|-------|-------------|---------|
| 5 failed logins per minute | Client address (IPv6: network, /64) | Guessing passwords |
| 100 requests per minute | User | Runaway scripts |

The client address comes from `X-Forwarded-For`, but only if the request came from an address in `TRUSTED_PROXIES`. Otherwise anybody could make up a new address for each attempt. The [deployment guide](./09-deployment-guide.md#the-proxy) explains the setting.

---

## Input and Output

- **Validation**: Every request has a type with rules in `internal/dto/request.go`. Fields it does not have are refused. The services check rules that need the database.
- **SQL**: Only with placeholders. Text from users never becomes part of a statement.
- **Emails**: `html/template` escapes everything that users enter.
- **Errors**: The API hides the text of unexpected errors and logs it instead.
- **Requests from other sites**: The API sends no CORS headers, so browsers do not let other sites read its answers. The session is not a cookie, so other sites cannot use it either (CSRF).

---

## Browser

| Header | Pages (`vite.config.ts`, `src/hooks.server.ts`) | API (`internal/middleware/security.go`) |
|--------|-------|-----|
| `Content-Security-Policy` | Scripts, fonts, images and requests only from and to the own site. Inline scripts only if SvelteKit wrote them. | Nothing is allowed, the answers are data |
| `X-Frame-Options`, `frame-ancestors` | No other site may show the application in a frame | The same |
| `X-Content-Type-Options` | `nosniff` | The same |
| `Referrer-Policy` | `same-origin` | `no-referrer` |
| `Cache-Control` | | `no-store` |
| `Strict-Transport-Security` | Added by certbot | Yes |

The token is in `localStorage`, where every script of the page can read it. That is why no foreign script may run: Svelte escapes what it shows, `{@html}` is not used, and the content security policy is the second line of defence. Previews of emails are shown in a frame with `sandbox`, which runs no scripts at all.

---

## Secrets and Data

- Secrets are in `.env`, which Git ignores. `docker-compose.prod.yml` does not start without `JWT_SECRET` and `ADMIN_PASSWORD`, and the API refuses a `JWT_SECRET` with fewer than 32 bytes.
- The development setup has passwords that everybody can read in this repository. Its ports are only published on the own computer.
- Both containers run as users without privileges. The production ports are only published on the server itself, for the proxy.
- The database and its backups contain names, email addresses and password hashes. The backup script makes its files readable for their owner only.
- The welcome email and the one about a new password contain it in plain text. People should change it.

---

## Logs

`internal/middleware/logging.go` writes a line with `[SECURITY]` for successful and failed logins, refused requests, exceeded limits and every change by an admin, with the client address and the user. Passwords, tokens and request bodies are never logged.

---

## Known Limitations

| Limitation | What helps |
|------------|------------|
| Nobody has to change a password that an admin gave them | The email asks them to |
| The login limit is per address, not per account | Watch the log for `LOGIN_FAILED` |
| No second factor | |

---

## Checklists

### When you change the code

- [ ] New routes are in the right group in `router.go`.
- [ ] A user cannot reach other people's data by changing an ID.
- [ ] Requests have validation rules, including maximum lengths.
- [ ] SQL uses placeholders.
- [ ] Nothing secret is in answers, logs or the repository.
- [ ] Nothing is loaded from other sites.

CI looks for known vulnerabilities in the dependencies (`govulncheck`, `npm audit`).

### When you install it

Follow the [deployment guide](./09-deployment-guide.md), and in particular:

- [ ] `JWT_SECRET` and `ADMIN_PASSWORD` are random, and `.env` is only readable for its owner.
- [ ] The address uses https, and http leads there.
- [ ] The access log shows the addresses of clients, not of the proxy.
- [ ] The first admin has changed their password.
- [ ] Backups are made, copied to another machine, and one has been restored as a test.
