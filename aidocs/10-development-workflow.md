# 10 - Development Workflow

> From an idea to `main`

## Table of Contents

1. [Branches and Pull Requests](#branches-and-pull-requests)
2. [Commits](#commits)
3. [Before You Push](#before-you-push)
4. [CI](#ci)
5. [Dependencies](#dependencies)
6. [Releases](#releases)

How to set up a development environment is in the [README](../README.md#development), commands and conventions are in [CLAUDE.md](../CLAUDE.md).

---

## Branches and Pull Requests

`main` is what gets installed. Every change gets there through a pull request from a branch of its own.

```bash
git switch main
git pull
git switch -c feature/half-days
```

| Prefix | For |
|--------|-----|
| `feature/` | Something new |
| `fix/` | A bug |
| `refactor/` | The same behaviour in better code |
| `docs/`, `chore/` | Documentation, maintenance |

A pull request says what changes for the users, why, and how it was tested. If it depends on another open one, choose that branch as its base.

---

## Commits

One commit per change that makes sense on its own. The tests pass after each.

```
Stop clients from choosing the address they are rate limited under

The login limit believed the X-Forwarded-For header of every client. ...
```

- The first line says what the commit does, as an instruction and without a period.
- The text below explains the reason: what was wrong, and why this is the solution. The change itself is visible in the diff.

---

## Before You Push

```bash
cd vacaytracker-api
make lint
make test
```

```bash
cd vacaytracker-frontend
npm run check
npm run lint
npm run format
npm test
npm run build
```

Then rebuild the containers and try the change: `docker compose up --build`

Update the documents that describe what you changed: [02](./02-api-specification.md) for endpoints, [01](./01-database-schema.md) for the database, [09](./09-deployment-guide.md) for the operation, CLAUDE.md for conventions.

---

## CI

`.github/workflows/ci.yml` runs for every pull request and for `main`:

| Job | Checks |
|-----|--------|
| **API** | `make lint`, tests in random order with the race detector, known vulnerabilities |
| **Frontend** | Types, ESLint, Prettier, tests, build, known vulnerabilities |
| **Deployment** | Builds the images and follows the [deployment guide](./09-deployment-guide.md), including an update and restoring a backup. Then it starts the development setup. |

A check for known vulnerabilities can fail without a change of yours, because one was published. Update the dependency in a pull request of its own.

---

## Dependencies

```bash
cd vacaytracker-api
go get -u ./... && go mod tidy
```

```bash
cd vacaytracker-frontend
npm outdated
npm update
```

CLAUDE.md lists the versions that must stay as they are, with the reasons. The versions of Go, Node.js and Alpine are in the Dockerfiles, `go.mod` and `ci.yml`.

---

## Releases

There are no version numbers: a server runs the state of `main` that was last [installed on it](./09-deployment-guide.md#update). If a change needs more than the usual steps there, such as a new setting, the pull request says so.
