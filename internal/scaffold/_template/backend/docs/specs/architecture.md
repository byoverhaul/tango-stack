# Architecture

System boundaries, package ownership, process lifecycle, and adapter-swapping
seams for this standalone Go Clean Architecture starter using standard library
defaults (`net/http` and `database/sql`).

Domain vocabulary lives in [glossary.md](glossary.md). Subsystem specifications
and their code-verified rules live in
[identity-and-auth.md](identity-and-auth.md) and
[queue-and-scheduling.md](queue-and-scheduling.md).

## Package map

Source dependencies point from commands and adapters toward core capabilities:

- `cmd/app` owns process lifecycle and dependency wiring (`serve`, `worker`,
  `scheduler`, `all`, `queue`, and `schedule`).
- `internal/auth` owns authentication, verification, token maintenance, and
  refresh-token rules.
- `internal/user` owns the User entity, role rules, validation, and CRUD use
  cases.
- `internal/mail`, `internal/queue`, and `internal/scheduler` own
  framework-neutral capabilities.
- `internal/clock` owns the clock abstraction used for deterministic time in
  core services and adapters.
- `internal/adapter/http` implements the `net/http` inbound adapter:
  - `dto/` holds framework-neutral request and response types.
  - `handler/` translates HTTP requests/responses and exports the
    framework-neutral `MapDomainError` status mapper.
  - `middleware/` provides stdlib HTTP middleware (cookie JWT auth,
    double-submit CSRF, CORS for the frontend origin, admin guard, security
    headers, panic recovery, request logging, compressed-body rejection, and
    bounded per-client-IP rate limiting).
  - `router/` registers `/health/*` and `/api/*` on `http.ServeMux` and returns
    a standard `http.Handler`.
- `internal/adapter/database` opens and closes the shared `*sql.DB` pool from
  application configuration.
- `internal/adapter/mysql` owns MySQL connection retries, pooling, and SQL
  migrations.
- `internal/adapter/mysql/identity` implements core persistence ports with
  explicit `database/sql` queries, transactions, and per-entity persistence
  models.
- `internal/adapter/jwt`, `password`, `smtp`, `logging`, `queue`, `cron`, and
  `jobs` implement other core ports.
- `internal/bootstrap` assembles adapter groups without owning process
  resources.
- `internal/config` loads and normalizes application configuration.

## Dependency rules

- Core capabilities may depend on the standard library and other core
  capabilities.
- Core capabilities must not import `internal/adapter`, `internal/bootstrap`,
  or `internal/config`.
- Adapters may import core capabilities and third-party libraries.
- Commands create and close loggers, `*sql.DB` pools, queue clients, HTTP
  servers, and workers.
- Interfaces are defined by the package that consumes them and remain small.
- Contexts enter at commands, HTTP handlers, CLI commands, or job handlers and
  propagate through all I/O.

The `depguard` configuration in [.golangci.yml](../../.golangci.yml) enforces
the core import rules.

## Data flow

1. A command creates configuration, logging, and infrastructure resources.
2. An inbound adapter validates and translates an external request.
3. A core service applies application rules through core-owned ports.
4. Outbound adapters implement persistence, tokens, mail, queues, or scheduling.
5. The inbound adapter maps the result to the external representation.

## Process lifecycle

One `cmd/app` binary runs every operational role (`serve`, `worker`,
`scheduler`, `all`, `queue`, and `schedule`).

Each long-running command derives a context from termination signals and passes
it through every owned component:

- **`serve`:** [cmd/app/server.go](../../cmd/app/server.go) mounts the
  `http.Handler` returned by `router.New` into `http.Server` and converts
  cancellation into a bounded graceful `Shutdown`.
- **`worker`:** stops reserving new jobs, cancels active handler contexts, and
  waits up to the configured shutdown timeout before returning.
- **`scheduler`:** stops its minute ticker on cancellation.
- **`all`:** shares one context, `*sql.DB` pool, and dispatcher across server,
  worker, and scheduler; when any component returns, it cancels the others,
  waits for all of them, and reports the first component error.

Resource closure always remains in the command that opened the resource.

## Persistence adapter layout

Database adapters use a two-level layout:

- **Driver root** (`internal/adapter/<driver>/`): connection pool, migrations,
  and shared helpers; no domain business logic.
- **Domain subpackage** (`internal/adapter/<driver>/<domain>/`): repository
  implementations and per-entity persistence models.

Keep the domain entity, persistence model, and transport DTO distinct. Swapping
drivers means adding a new adapter subpackage that implements the same core
ports; core packages do not change.

## Swapping your stack

Because core packages depend only on Go's standard library and the composition
edges use Go's universal contracts (`http.Handler` and `*sql.DB`), teams can
swap HTTP frameworks or persistence libraries without touching `internal/user`,
`internal/auth`, `internal/mail`, `internal/queue`, or `internal/scheduler`.

### Swap the HTTP framework (Chi, Gin, Echo, Fiber)

- **`net/http`-compatible routers (Chi, Gin, Echo):**
  1. Keep `internal/adapter/http/dto` and `handler.MapDomainError` as-is.
  2. Replace `internal/adapter/http/router`, `handler`, and `middleware` with
     the chosen router/framework, returning an `http.Handler` from `router.New`
     (`*gin.Engine`, `*echo.Echo`, and `chi.Router` all implement
     `http.Handler`).
  3. `cmd/app/server.go` does not need to change.
- **Non-`net/http` frameworks (Fiber / `fasthttp`):**
  1. Keep `internal/adapter/http/dto` and `handler.MapDomainError`.
  2. Replace `internal/adapter/http/router`, `handler`, and `middleware` with
     Fiber handlers/middlewares.
  3. Update only `cmd/app/server.go` to start and shut down `*fiber.App`
     instead of `http.Server`.

### Swap the ORM or query builder (GORM, `sqlc`, `sqlx`, `ent`)

Because `internal/adapter/database`, `internal/bootstrap`, and `cmd/app` pass
`*sql.DB`:

1. Keep `internal/adapter/database` and `cmd/app` unchanged.
2. Wrap `*sql.DB` inside the repository constructor (for example,
   `sqlx.NewDb(db, "mysql")`, `sqlc` generated `Queries` taking `db`, or
   `gorm.Open(mysql.New(mysql.Config{Conn: db}))`).
3. Implement the core repository ports in `internal/adapter/mysql/identity` and
   wire the constructor in `internal/bootstrap/mysql.go`.

### Swap the SQL database (PostgreSQL, SQLite)

1. Add `internal/adapter/<driver>/` (connection open/close + SQL migrations)
   and `internal/adapter/<driver>/identity/` implementing the core repository
   ports.
2. Update `internal/adapter/database/database.go` to open the new driver's
   `*sql.DB` and update `internal/bootstrap/mysql.go` (or rename it for the new
   driver) to construct the new repository.
3. If using the database-backed queue (`QUEUE_DRIVER=database`), update the SQL
   queries in `internal/adapter/queue/database*.go` for the target dialect
   (placeholders and upsert syntax) or switch to `QUEUE_DRIVER=redis`.

## Adding a domain

1. Add the entity, service, and repository ports in `internal/<domain>`.
2. Add `internal/adapter/mysql/<domain>` with persistence models, mappers, and a
   repository.
3. Add migrations under `internal/adapter/mysql/migrations`.
4. Register the repository constructor in `internal/bootstrap`.

## Testing boundaries

- Core packages use deterministic fakes and table-driven tests.
- Adapters test translation, error mapping, cancellation, and resource
  handling.
- Database and queue behavior use opt-in integration tests that skip unless
  their DSN environment variable is set (`USER_TEST_MYSQL_DSN` and
  `QUEUE_TEST_MYSQL_DSN`). Run them with `make test-integration`.
- Commands remain thin and are validated through builds and smoke tests.
- Repository policy tests reject human-written Go comments outside Go
  directives, line directives, and the standard generated-code marker.

## Key decisions and rejected alternatives

- **Standalone starter instead of a dual-role template archive (retired prior
  design).** Previously, this repository served as both a runnable Fiber/GORM
  default and a versioned template archive packaged for an external generator.
  That role was retired because shipping template manifests, archive packagers,
  and unused generation stubs introduced dead scaffolding hooks and slowed down
  direct adoption. External tools may reference this repository's structure or
  patterns without coupling the codebase to a generator contract.
- **Standard library defaults (`net/http` and `database/sql`) over Fiber and
  GORM.** Fiber's `fasthttp` runtime and GORM's `*gorm.DB` handle previously
  leaked into `cmd/app` and `internal/bootstrap`, increasing lock-in and making
  adapter swaps touch composition roots. Defaulting to `net/http`
  (`http.ServeMux` with method and path-parameter routing) and `database/sql`
  with `go-sql-driver/mysql` keeps zero web-framework or ORM lock-in and a
  smaller dependency tree.
- **Universal boundary contracts (`http.Handler` and `*sql.DB`).** Passing
  `http.Handler` at the HTTP edge and `*sql.DB` through database and bootstrap
  wiring keeps adapter swaps localized to `internal/adapter/...` and
  `internal/bootstrap/...`, and lets ORM wrappers such as GORM attach directly
  to the shared `*sql.DB` pool without rewriting process startup.
- **Subsystem specs instead of scattered architecture prose.** Identity
  consistency and delivery boundaries live in
  [identity-and-auth.md](identity-and-auth.md); queue and scheduler mechanics
  live in [queue-and-scheduling.md](queue-and-scheduling.md).
