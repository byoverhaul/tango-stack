# __TANGO_TITLE__ API

The API, queue worker, and scheduler of this project, using Clean Architecture principles and Go standard library defaults (`net/http` and `database/sql`), with independently deployable HTTP, queue worker, and scheduler processes. Living system specifications live in `docs/specs/`: [glossary.md](docs/specs/glossary.md) (canonical identity language), [architecture.md](docs/specs/architecture.md) (layering, lifecycle, and adapter-swapping seams), [identity-and-auth.md](docs/specs/identity-and-auth.md) (identity rules and delivery boundaries), and [queue-and-scheduling.md](docs/specs/queue-and-scheduling.md) (durable queues, mail, and cron scheduling).

## Tech Stack

- **Language:** Go 1.27.5
- **HTTP:** Standard library `net/http` (`http.ServeMux`)
- **Database:** MySQL 9.7 (Docker) via standard library `database/sql` + `go-sql-driver/mysql`
- **Queue:** MySQL database queue by default; Redis + Asynq is also supported
- **Scheduler:** Application-defined cron schedules
- **Mail:** Laravel-inspired mailables with SMTP and queued delivery
- **Config:** Viper (`configs/config.yaml`)
- **Migrations:** golang-migrate
- **Hot Reload (Dev):** Air
- **Containerization:** Docker + Docker Compose

## Swapping Your Stack

Core domain packages (`internal/user`, `internal/auth`, `internal/mail`, `internal/queue`, `internal/scheduler`) depend only on Go's standard library, and `cmd/app` wires against `http.Handler` and `*sql.DB`:

- **HTTP framework (`chi`, `gin`, `echo`, `fiber`):** Keep `internal/adapter/http/dto` and `handler.MapDomainError`, and replace `internal/adapter/http/{router,handler,middleware}` (plus `cmd/app/server.go` only for non-`net/http` frameworks like Fiber).
- **ORM / query builder (`gorm`, `sqlc`, `sqlx`, `ent`):** Keep `cmd/app` and `internal/adapter/database` returning `*sql.DB`, wrap it in `internal/adapter/mysql/identity`, and register it in `internal/bootstrap/mysql.go`.
- **Database (`postgres`, `sqlite`):** Add `internal/adapter/<driver>` and point `internal/adapter/database` + `internal/bootstrap` to it.

See [Swapping your stack](docs/specs/architecture.md#swapping-your-stack) for details.

## Project Structure

```text
.
├── cmd/
│   └── app/                    # serve, worker, scheduler, all, queue, and schedule commands
├── configs/
│   └── config.yaml             # App + DB config
├── internal/
│   ├── auth/                   # Authentication core and ports
│   ├── user/                   # User core and ports
│   ├── mail, queue, scheduler/ # Framework-neutral capabilities
│   ├── adapter/                # HTTP, MySQL, JWT, SMTP, queue, cron, logging
│   ├── bootstrap/              # Reusable dependency assembly
│   └── config/                 # Config loader
├── docs/specs/                 # Living system specifications and glossary
├── Dockerfile
├── Makefile
└── .air.toml
```

## Prerequisites

- Docker
- Docker Compose
- Make (optional, for migration shortcuts)

Native development requires Go 1.27.5 or later. See
[the quality tooling requirements](docs/LINTING.md#baseline-tools) for the
supported linter and vulnerability scanner versions.

## Configuration

Non-sensitive defaults live in `configs/config.yaml`. Credentials come from
environment variables, which Compose and `make` read from the `.env` file in the
repository root.

Default values in this project:

- App port: `8080`
- DB host: `db`
- DB port: `3306`
- DB user: `root`
- DB password: configured with `DATABASE_PASSWORD`
- DB name: `db_name`
- DB connection pool: `max_open_conns: 20`, `max_idle_conns: 20`, `conn_max_lifetime: 5m`, `conn_max_idle_time: 1m` (overridable via `DATABASE_MAX_OPEN_CONNS`, `DATABASE_MAX_IDLE_CONNS`, `DATABASE_CONN_MAX_LIFETIME`, `DATABASE_CONN_MAX_IDLE_TIME`). Size the pool across processes so `replicas × max_open_conns + worker + headroom < max_connections`.
- JWT access secret: configured with `AUTH_JWT_ACCESS_SECRET`
- JWT refresh secret: configured with `AUTH_JWT_REFRESH_SECRET`
- Access token TTL: `15` minutes
- Refresh token TTL: `168` hours
- Email verification TTL: `24` hours
- Frontend origin: `http://localhost:3000`; configure `AUTH_FRONTEND_URL`. It is the only CORS origin and the base of email links
- Session cookies: `Secure` outside development; force it with `AUTH_COOKIE_SECURE=true`
- Trusted proxies: none; configure `APP_TRUSTED_PROXY_RANGES` with comma-separated CIDRs
- Bootstrap admin email: unset; configure `AUTH_BOOTSTRAP_ADMIN_EMAIL`
- Queue driver: `database`
- SMTP host: `mailpit:1025`
- Default sender: `__TANGO_TITLE__ <hello@example.com>`
- Database queue poll interval: `500` milliseconds
- Database queue reservation lease: `60` seconds

The database queue is the default backend, including when `queue.driver` is
omitted. Redis remains available with `QUEUE_DRIVER=redis`.

## Running

Start the whole project from the repository root; see the
[root README](../README.md). To run only this service natively against the
Compose database and Mailpit:

```bash
docker compose --profile dev up -d migrate mailpit
DATABASE_HOST=localhost make run-server
```

The production image is minimal and non-root:

```bash
docker build --target production -t __TANGO_NAME__-api .
```

## Migration Commands

The dev and prod Compose profiles apply pending migrations on startup. The
commands below need the dev profile running.

Create a new migration:

```bash
make migrate-create name=create_something
```

Apply migrations:

```bash
make migrate args=up
```

Rollback one step:

```bash
make migrate args='down 1'
```

## Queue Commands

```bash
make queue args='dispatch-demo --message="Hello from the queue"'
make queue args=status
make queue args=failed
make queue args='retry <job-id> --queue=default'
make queue args='retry all'
make queue args='delete <job-id> --queue=default'
make queue args='delete all'
```

The worker, scheduler, schedule command, and queue command all use the configured
`queue.driver`. The database queue is the default. Database mode requires migration
`000003_create_queue_tables`.

## Logging

Applications emit structured JSON logs to `stdout` by default so containers stay
stateless and Docker/log collectors handle retention. Configure the log level
with `LOGGING_LEVEL` (`debug`, `info`, `warn`, `error`).

To also write logs to a local file, set `LOGGING_FILE` (for example
`logs/app.log`). Local log files rotate automatically by size and prune old
backups by count and age using `LOGGING_MAX_SIZE_MB` (default `50`),
`LOGGING_MAX_BACKUPS` (default `5`), and `LOGGING_MAX_AGE_DAYS` (default `7`).

The server exposes `GET /health/live` for process health and
`GET /health/ready` for database readiness. Every HTTP response includes an
`X-Request-ID`, and access logs include that identifier.

## Quality Checks

```bash
make fmt
make check
make test-integration
make vuln
```

GitHub Actions runs formatting/lint checks, tests, race detection, vulnerability
scanning, MySQL queue and identity integration tests, and the Docker build.

Database jobs support delayed processing, retries, handler timeouts, uniqueness,
retained completed jobs, failed-job inspection, retry, and deletion. Queue
weights and concurrency use the same configuration for both drivers.

### Queue Backend Configuration

The database queue is the default. To use Redis instead, set
`QUEUE_DRIVER=redis` in `.env` and add the Redis profile:

```bash
docker compose --profile dev --profile redis up --build
```

Switching queue drivers does not transfer jobs already stored by the previous
backend.

## Scheduler Commands

Schedules are registered in application code and only enqueue durable jobs.

```bash
make schedule args=list
make schedule args=run
```

The default schedule queues refresh-token cleanup daily at midnight UTC. Deterministic task IDs prevent duplicate dispatches for the same schedule and minute.

## Service Processes

A single `cmd/app` binary runs any role via a subcommand:

```bash
make build          # builds one ./app binary
make run-server     # app serve  — HTTP API
make run-worker     # app worker — queue worker
make run-scheduler  # app scheduler — schedule ticker
make run-all        # app all — server + worker + scheduler in one process
```

`app queue …` and `app schedule …` are the operator CLIs.

In production, supervise `app serve`, `app worker`, and `app scheduler` as separate services to scale each independently. For small deployments, run a single `app all` process instead — it shares one config load, DB pool, and dispatcher across all three.

## Mail

Mailables define an envelope, rendered plain-text and HTML content, and optional
attachments. `mail.Mailer` supports both immediate SMTP delivery and queued
delivery:

```go
mailer.Send(ctx, mailable)
mailer.Queue(ctx, mailable, mail.QueueOptions{})
```

Queued mail is fully rendered before dispatch and sent by the worker as a
`mail:send` job. By default, it uses the `mail` queue, retries three times, and
has a 30-second handler timeout.

SMTP settings live under `mail` in `configs/config.yaml` and can be overridden
with environment variables such as `MAIL_HOST`, `MAIL_PORT`, `MAIL_USERNAME`,
`MAIL_PASSWORD`, `MAIL_ENCRYPTION`, `MAIL_FROM_ADDRESS`, and `MAIL_FROM_NAME`.
Supported encryption values are `none`, `starttls`, and `tls`.

When running the application outside Docker Compose, use `MAIL_HOST=localhost`
to connect to the local Mailpit container.

## Production Secrets

The production image sets `APP_ENVIRONMENT=production`; set it explicitly for
other deployments. Configure the container platform to inject
`DATABASE_PASSWORD`, `AUTH_JWT_ACCESS_SECRET`, `AUTH_JWT_REFRESH_SECRET`,
`MAIL_PASSWORD`, and `REDIS_PASSWORD` when Redis is selected from its managed
secret store. Grant the workload access through workload identity; do not place
cloud credentials or a secret-manager SDK in the application.

Generate independent JWT secrets with a cryptographically secure generator,
for example `openssl rand -base64 48`. The HTTP server refuses to start in any
environment unless the JWT secrets are distinct and at least 32 bytes long.
Production startup also rejects placeholder JWT secrets and a missing database
password.

Rotate secrets in the managed secret store and restart or roll out the affected
workloads. Secrets must never be committed to Git, copied into images, written
to YAML, or included in logs and error messages. Values previously committed to
Git history must be rotated if they were used outside local development.

## API Endpoints

Base URL: `http://localhost:8080/api`

- Public auth routes:
- `POST /auth/register`
- `POST /auth/login`
- `POST /auth/refresh`
- `POST /auth/logout`
- `POST /auth/verify-email`
- `POST /auth/resend-verification`
- Session routes (require the session cookies; unsafe methods also require `X-CSRF-Token`):
- `GET /auth/me`
- `PATCH /users/me`
- `PUT /users/me/password`
- `DELETE /users/me`
- Admin-only routes:
- `GET /users?after_id=0&limit=20` (recommended cursor pagination; returns `next_after_id` while more rows remain; add `include_total=true` to request an exact `total`)
- `GET /users?page=1&limit=20` (offset pagination; computes `total` on page 1 by default and omits it on deeper pages unless `include_total=true`; cannot be combined with `after_id`)
- `GET /users/{id}`
- `POST /users`
- `PUT /users/{id}`
- `PUT /users/{id}/role`
- `DELETE /users/{id}`

Request bodies must be uncompressed JSON. Requests with a `Content-Encoding`
other than `identity` are rejected with `415 Unsupported Media Type`.

### Example

Login sets the session cookies. Unsafe methods must send the CSRF cookie's value
in `X-CSRF-Token`:

```bash
curl -c cookies.txt http://localhost:8080/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email": "you@example.com", "password": "long-password"}'

curl -b cookies.txt http://localhost:8080/api/auth/me

curl -b cookies.txt -X PATCH http://localhost:8080/api/users/me \
  -H 'Content-Type: application/json' \
  -H "X-CSRF-Token: $(awk '$6 == "__TANGO_NAME___csrf" {print $7}' cookies.txt)" \
  -d '{"username": "new_name"}'
```

## Development Notes

- Read the living specs in [docs/specs/](docs/specs/) ([glossary.md](docs/specs/glossary.md), [architecture.md](docs/specs/architecture.md), [identity-and-auth.md](docs/specs/identity-and-auth.md), and [queue-and-scheduling.md](docs/specs/queue-and-scheduling.md)) before changing shared architecture, identity, or queue behavior.
- API runs via Air using `.air.toml`.
- Worker runs via Air using `.air.worker.toml`.
- Build target for Air is `./cmd/app` and binary output is `/tmp/main` inside the container (run with the `serve` subcommand).
- Configuration supports environment-variable overrides such as `DATABASE_HOST`, `DATABASE_PASSWORD`, `AUTH_JWT_ACCESS_SECRET`, `AUTH_JWT_REFRESH_SECRET`, `QUEUE_DRIVER`, `REDIS_ADDRESS`, and `MAIL_PASSWORD`.
- Password hashing and current-password checks are handled in the core service.
- Refresh tokens are persisted as SHA-256 hashes in `refresh_tokens` table.
- User-management routes require the `admin` role; self-service routes only operate on the authenticated account.
- Login requires a verified email.
- The first verified account matching `AUTH_BOOTSTRAP_ADMIN_EMAIL` becomes admin only while no admin exists.
- The HTTP server requires distinct JWT secrets of at least 32 bytes in every environment; non-development/non-test environments also reject placeholder values.

## Troubleshooting

### MySQL Error 1130 (host not allowed)

If you see:

`Host '172.x.x.x' is not allowed to connect to this MySQL server`

Confirm that `DATABASE_PASSWORD` is set in `.env`. If you can reset local DB
data completely, recreate the database volume so MySQL initializes with the
current local credential:

```bash
docker compose --profile dev down -v
docker compose --profile dev up --build
```

### Server not building `/tmp/main`

Ensure `.air.toml` has:

- `cmd = "go build -o /tmp/main ./cmd/app"`
- `entrypoint = ["/tmp/main", "serve"]`

Then restart the server:

```bash
docker compose restart server-dev
```

## License

No license file is currently defined in this repository.
