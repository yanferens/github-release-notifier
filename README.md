# GitHub Release Notifier

[![CI](https://github.com/yanferens/github-release-notifier/actions/workflows/ci.yml/badge.svg)](https://github.com/yanferens/github-release-notifier/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-15-4169E1?logo=postgresql&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-cache-DC382D?logo=redis&logoColor=white)

A Go service that emails you when a GitHub repository publishes a new release. Subscribe with an email and `owner/repo`, confirm the link, and the service watches the repository for you.

<p align="center">
  <img src="docs/images/subscribe.png" alt="Subscription page" width="720">
</p>

## Features

- **Double opt-in.** A subscription becomes active only after the link with a random 128-bit token is opened. The same token unsubscribes.
- **Background scanner.** Every 10 minutes it compares the latest release of each repository with the last tag it has seen and notifies confirmed subscribers.
- **One request per repository.** Repositories are stored separately from subscriptions, so a thousand subscribers of `golang/go` still cost one GitHub API call per scan.
- **Redis cache.** Release tags are cached for 10 minutes and repository checks for an hour. The service also starts and works without Redis.
- **Clear API errors.** An unknown repository returns `404`, an exhausted GitHub limit returns `429`, a repeated subscription returns `409`.
- **Prometheus metrics** at `/metrics`, and an admin endpoint protected with an API key.
- **Migrations on startup** with `golang-migrate`, so an empty database is ready after the first run.

## How it works

```mermaid
flowchart LR
    U([User]) -->|subscribe, confirm| H[HTTP handlers]
    H --> R[(PostgreSQL)]
    H --> G[GitHub client]
    S[Scanner<br/>every 10 min] --> R
    S --> G
    G <--> C[(Redis cache)]
    G --> API[GitHub API]
    H -->|confirmation| N[Email notifier]
    S -->|new release| N
    N -->|SMTP| U
```

The scanner depends on three interfaces: the repository, the GitHub client and the notifier. They are replaced with mocks in tests, so the release logic is checked without a database, network or mail server.

## Quick start

You need Docker with Compose.

```bash
git clone https://github.com/yanferens/github-release-notifier.git
cd github-release-notifier
docker compose up --build
```

Open <http://localhost:8080>. No mail server is needed: until SMTP is configured, emails are printed to the application log, including the confirmation link.

## API

| Method | Path | Description |
|---|---|---|
| `POST` | `/api/subscribe` | Create a subscription |
| `GET` | `/api/confirm/{token}` | Confirm a subscription |
| `GET` | `/api/unsubscribe/{token}` | Delete a subscription |
| `GET` | `/api/subscriptions?email=` | Active subscriptions of an email, protected with `ADMIN_API_KEY` |
| `GET` | `/metrics` | Prometheus metrics |

```bash
curl -X POST http://localhost:8080/api/subscribe \
  -H "Content-Type: application/json" \
  -d '{"email": "you@example.com", "repo": "golang/go"}'
```

The OpenAPI description is in [`docs/swagger.yaml`](docs/swagger.yaml).

## Configuration

Settings are read from the environment. With Docker Compose or `go run`, put them in a `.env` file in the project root.

| Variable | Description |
|---|---|
| `DATABASE_URL` | PostgreSQL connection string, required |
| `PORT` | HTTP port, `8080` by default |
| `REDIS_URL` | Redis connection string, enables the cache; already set in Docker Compose |
| `GITHUB_TOKEN` | GitHub token, raises the API limit from 60 to 5,000 requests per hour |
| `ADMIN_API_KEY` | Protects `/api/subscriptions` with the `X-API-Key` header |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS` | Mail server, enables real emails |

## Project structure

```
cmd/api/               entry point: configuration, migrations, routes
internal/handler/      HTTP handlers
internal/scanner/      periodic release check and its tests
internal/service/      GitHub client with the cache, metrics
internal/repository/   PostgreSQL queries
internal/notifier/     SMTP emails
migrations/            SQL migrations
static/                subscription page
```

## Tests

```bash
go test ./...
```

GitHub Actions runs the scanner tests on every push and pull request to `main`.

## Roadmap

- [x] Subscriptions with email confirmation
- [x] Redis cache and Prometheus metrics
- [ ] Release notes in the email
- [ ] Telegram notifications next to email
- [ ] Integration tests with a real PostgreSQL
