# CLAUDE.md

This file provides guidance for Claude Code in this repository.

## Project

The Go 1.27.5 Clean Architecture API of this project, built on standard library
defaults (`net/http` and `database/sql` with MySQL) plus a database-backed queue
(with Redis + Asynq as an explicit alternative). One `cmd/app` binary runs every
role: `serve` (HTTP API), `worker` (queue worker), `scheduler` (schedule
ticker), `all` (server + worker + scheduler in one process), plus the `queue`
and `schedule` operator CLIs.

Read the authoritative guidance before changing shared behavior:

- [docs/specs/glossary.md](docs/specs/glossary.md) defines canonical identity
  terminology.
- [docs/specs/architecture.md](docs/specs/architecture.md) defines boundaries,
  process lifecycle, adapter-swapping seams, and rejected design alternatives.
- [docs/specs/identity-and-auth.md](docs/specs/identity-and-auth.md) defines
  identity entities, consistency, registration/verification delivery
  boundaries, and rejected design alternatives.
- [docs/specs/queue-and-scheduling.md](docs/specs/queue-and-scheduling.md)
  defines database/Redis queue behavior, queued mail delivery, and cron
  scheduling.
- [../AGENTS.md](../AGENTS.md) defines repository-wide rules and the commit
  workflow.
- [AGENTS.md](AGENTS.md) defines Go and Clean Architecture operating rules.
- [docs/PATTERNS.md](docs/PATTERNS.md) covers implementation patterns.
- [docs/STYLE_GUIDE.md](docs/STYLE_GUIDE.md) covers formatting and the
  comment-free Go policy.
- [docs/LINTING.md](docs/LINTING.md) describes the quality gates.
- [README.md](README.md) covers setup, operations, and the HTTP API.

## Commands

```bash
make build
make run-server
make run-worker
make run-scheduler
make run-all
make queue args=status
make schedule args=list
make fmt
make fmt-check
make vet
make lint
make test
make test-race
make test-integration
make vuln
make check
make migrate-create name=create_something
make migrate args=up
make migrate args='down 1'
```

`make check` is the local CI gate. Run focused tests with
`go test ./path/to/package -run TestName`.

Integration tests skip unless their DSN environment variable is set
(`QUEUE_TEST_MYSQL_DSN` and `USER_TEST_MYSQL_DSN`).

The local stack is started from the repository root with
`docker compose --profile dev up --build`; Mailpit is
available at `http://localhost:8025`.

## Contributor Constraints

- Keep core packages independent of adapters, bootstrap wiring, configuration,
  and external SDKs. `depguard` enforces the import direction.
- Keep Go files free of human-written comments. Repository tests allow only Go
  directives, line directives, and the standard generated-code marker.
- Keep boundary wiring (`cmd/app` and `internal/bootstrap`) on Go's standard
  contracts (`http.Handler` and `*sql.DB`) so HTTP frameworks and persistence
  libraries stay easy to swap.
- The queue driver comes from `queue.driver`. When it is absent it resolves to
  `database`; Redis must be selected explicitly with `QUEUE_DRIVER=redis`.
  Switching drivers does not transfer in-flight jobs.
- Commands own resource creation, cancellation, graceful shutdown, and closure.
- Preserve registration rollback on verification-dispatch failure and
  best-effort welcome delivery after First Verification; see
  [docs/specs/identity-and-auth.md](docs/specs/identity-and-auth.md#registration-verification-and-delivery-boundaries).
- Database queue and identity behavior require their integration suites in
  addition to ordinary unit and race tests.
