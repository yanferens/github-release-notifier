# GitHub Release Notifier

[![CI](https://github.com/yanferens/github-release-notifier/actions/workflows/ci.yml/badge.svg)](https://github.com/yanferens/github-release-notifier/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-15-4169E1?logo=postgresql&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-cache-DC382D?logo=redis&logoColor=white)

A Go service that emails you when a GitHub repository publishes a new release. Subscribe with an email and `owner/repo`, confirm the link, and the service watches the repository for you.

<p align="center">
  <img src="docs/images/subscribe.png" alt="Subscription page" width="49%">
  <img src="docs/images/email.png" alt="Email about a new release" width="49%">
</p>

## Features

- **Double opt-in.** A subscription becomes active only after the link with a random 128-bit token is opened. The same token unsubscribes, also with the "Unsubscribe" button of the mail client.
- **Reliable delivery.** The new tag and the emails about it are saved in one PostgreSQL transaction. If the mail server is down, an email waits in the queue and is sent again with growing pauses, up to 8 attempts.
- **Background scanner.** Every 10 minutes it compares the latest release of each repository with the last tag it has seen. A new repository starts from its current release, so the first email is always about something new.
- **One request per repository.** Repositories are stored separately from subscriptions, so a thousand subscribers of `golang/go` still cost one GitHub API call per scan.
- **Redis cache.** Release tags are cached for 10 minutes and repository checks for an hour. The service also starts and works without Redis.
- **Clear API errors.** An invalid email or repository name returns `400`, an unknown repository returns `404`, an exhausted GitHub limit returns `429`, a repeated subscription returns `409`.
- **Prometheus metrics** at `/metrics`, including sent and failed emails, and an admin endpoint protected with an API key.
- **Migrations on startup** with `golang-migrate`, so an empty database is ready after the first run.

## How it works

```mermaid
flowchart TB
    U([User]) --> H[HTTP handlers]
    T([Every 10 minutes]) --> S[Scanner]
    H --> G[GitHub client]
    S --> G
    G --> C[(Redis cache)]
    G --> A[GitHub API]
    H --> R[(PostgreSQL<br/>data and email queue)]
    S --> R
    R --> O[Outbox worker]
    O --> M[SMTP server]
```

The scanner and the API never send emails themselves, they only add them to the queue. The outbox worker claims due emails with `FOR UPDATE SKIP LOCKED` and a lease: several copies of the service can share the queue, and an email claimed by a stopped copy becomes available again. Queued emails disappear together with the subscription, so nothing arrives after unsubscribing.

## Quick start

You need Docker with Compose.

```bash
git clone https://github.com/yanferens/github-release-notifier.git
cd github-release-notifier
docker compose up --build
```

Open <http://localhost:8080> to subscribe and <http://localhost:8025> to read the emails: Compose starts [Mailpit](https://mailpit.axllent.org/), a local inbox that catches everything the service sends.

To send real emails, put the address of your mail server in `.env`. For Gmail, create an [app password](https://support.google.com/accounts/answer/185833):

```bash
BASE_URL=https://notifier.example.com
SMTP_HOST=smtp.gmail.com
SMTP_PORT=587
SMTP_USER=you@gmail.com
SMTP_PASS=your-app-password
```

## API

| Method | Path | Description |
|---|---|---|
| `POST` | `/api/subscribe` | Create a subscription |
| `GET` | `/api/confirm/{token}` | Confirm a subscription |
| `GET`, `POST` | `/api/unsubscribe/{token}` | Delete a subscription |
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
| `ADMIN_API_KEY` | Opens `/api/subscriptions` for requests with this `X-API-Key` header; closed by default |
| `BASE_URL` | Public address of the service, used for links in emails |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS` | Mail server: STARTTLS, or TLS on port 465. Without it emails are printed to the log |
| `SMTP_FROM` | Sender, `SMTP_USER` by default |

## Project structure

```
cmd/api/               entry point: configuration, migrations, routes
internal/handler/      HTTP handlers
internal/scanner/      periodic release check
internal/outbox/       email queue worker with retries
internal/service/      GitHub client with the cache, metrics
internal/repository/   PostgreSQL queries
internal/notifier/     email templates and SMTP
migrations/            SQL migrations
static/                subscription page
```

## Tests

```bash
go test ./...
```

The tests of the queries need an empty PostgreSQL database and are skipped without it:

```bash
TEST_DATABASE_URL="postgres://user:password@localhost:5432/test?sslmode=disable" go test ./...
```

GitHub Actions runs everything with PostgreSQL and the race detector on every push and pull request to `main`.

## Roadmap

- [x] Subscriptions with email confirmation
- [x] Redis cache and Prometheus metrics
- [x] Email queue with retries
- [x] Integration tests with a real PostgreSQL
- [ ] Release notes in the email
- [ ] Telegram notifications next to email
