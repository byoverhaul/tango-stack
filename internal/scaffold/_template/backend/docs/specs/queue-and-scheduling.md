# Queue, Mail, and Scheduling

How durable background jobs, queued mail delivery, and application-defined cron
schedules operate across the default MySQL database queue and the optional
Redis/Asynq backend.

System layering and process wiring live in [architecture.md](architecture.md);
identity notification boundaries live in
[identity-and-auth.md](identity-and-auth.md).

## Queue driver selection

Configured in [internal/config/config.go](../../internal/config/config.go) and
wired in [internal/bootstrap/bootstrap.go](../../internal/bootstrap/bootstrap.go):

- **`database` (default):** selected when `queue.driver` is `database` or
  omitted. Requires migration `000003_create_queue_tables`.
- **`redis` (explicit opt-in):** selected with `QUEUE_DRIVER=redis` using
  Asynq ([internal/adapter/queue/asynq.go](../../internal/adapter/queue/asynq.go)).
- **Shared configuration:** queue weights, concurrency, dispatch options
  (delay, retries, handler timeout, uniqueness, retention, task ID), and CLI
  inspection (`app queue status|failed|retry|delete`) work across both drivers.
- **No automatic migration between drivers:** switching `queue.driver` does not
  transfer jobs already stored in the previous backend.
- **Worker DB dependency:** MySQL remains required even under
  `QUEUE_DRIVER=redis` because worker job handlers (such as refresh-token
  maintenance) access the application database.

## Database queue model and worker behavior

Enforced in
[internal/adapter/queue/database.go](../../internal/adapter/queue/database.go),
[internal/adapter/queue/database_reservation.go](../../internal/adapter/queue/database_reservation.go),
and
[internal/adapter/mysql/migrations/000003_create_queue_tables.up.sql](../../internal/adapter/mysql/migrations/000003_create_queue_tables.up.sql):

```text
Dispatch ──► queue_jobs (status: pending) ──► reserve (FOR UPDATE SKIP LOCKED)
                 │                                │
                 │ unique / task-ID locks         ▼
                 └──► queue_locks             active (lease_token + leased_until)
                                                  │
                              ┌───────────────────┼───────────────────┐
                              ▼                   ▼                   ▼
                          completed             retry               failed
                     (retained until         (backoff +          (attempts >=
                      expires_at or          available_at)        max_retry;
                      deleted; increments                         inspectable /
                      queue_stats)                                retryable)
```

- **Reservation:** workers select the oldest ready row (`status IN ('pending',
  'retry') AND available_at <= now`, or expired lease `status = 'active' AND
  leased_until <= now`) with `FOR UPDATE SKIP LOCKED`, increment `attempts`,
  and stamp a fresh UUID `lease_token` and `leased_until`.
- **Weighted queue traversal:** workers walk the configured weighted queue
  sequence and sleep for `poll_interval` (default `500ms`) only after **every**
  weighted slot returns empty, so an empty queue never delays ready work in
  another queue by a full polling interval.
- **Error backoff:** reservation errors always back off before retrying to
  prevent a hot loop against an unhealthy database.
- **Lease extension and timeouts:** while a handler runs, a lease-extension
  loop refreshes `leased_until` (default lease `60s`) matched by `lease_token`.
  Handler execution uses the worker process context combined with any job
  `timeout_seconds`.
- **Throttled cleanup:** cleanup runs at most once every 30 seconds across
  worker goroutines (guarded by a mutex and `nextCleanup`), deleting expired
  locks in `queue_locks` and bounded batches of expired `completed` jobs along
  with their non-expiring task locks. This keeps per-poll overhead predictable
  while preserving uniqueness, retention, and `TaskID` semantics.
- **Duplicate detection:** `UniqueFor` and `TaskID` constraints map unique-key
  conflicts in `queue_locks` or `queue_jobs` to `queue.ErrDuplicateJob`.

## Mail delivery

Enforced in [internal/mail/mail.go](../../internal/mail/mail.go),
[internal/adapter/queue/mail_dispatcher.go](../../internal/adapter/queue/mail_dispatcher.go),
and [internal/adapter/smtp/transport.go](../../internal/adapter/smtp/transport.go):

- Mailables define an `Envelope`, rendered plain-text and HTML `Content`, and
  optional `Attachments`.
- `Mailer.Send` renders, validates, and sends immediately via SMTP
  (`none`, `starttls`, or `tls`).
- `Mailer.Queue` renders and validates the full message **before dispatch**,
  then enqueues a `mail:send` job (`mail.SendJob`).
- Default queue options for `mail:send`: queue `mail`, `MaxRetry: 3`, `Timeout:
  30s`.
- Identity mailables (`EmailVerification` and `Welcome`) enqueue through
  `internal/adapter/jobs/verification_notifier.go` and
  `internal/adapter/jobs/welcome_notifier.go`.

## Application-defined scheduler

Enforced in [internal/scheduler/scheduler.go](../../internal/scheduler/scheduler.go),
[internal/adapter/cron/parser.go](../../internal/adapter/cron/parser.go), and
[internal/bootstrap/bootstrap.go](../../internal/bootstrap/bootstrap.go):

- Schedules are registered in application code (`bootstrap.ScheduleRegistry`)
  and **only enqueue durable jobs** — the scheduler never executes business
  work inline.
- On each UTC minute tick, `Runner.Run` finds due schedules and dispatches each
  with a deterministic minute-scoped `TaskID`:
  `schedule:<name>:<YYYYMMDDTHHMM>` and a minimum retention of 2 minutes.
- Duplicate dispatches for the same schedule and minute return
  `queue.ErrDuplicateJob` and are ignored cleanly, making overlapping or
  repeated scheduler ticks idempotent.
- Default registered schedule: `cleanup-refresh-tokens` (`0 0 * * *`, queue
  `maintenance`, `MaxRetry: 3`, `Retention: 2m`), which deletes expired or
  revoked `refresh_tokens` rows older than the configured cutoff.

## Key decisions and rejected alternatives

- **MySQL database queue as the default instead of requiring Redis.** Teams
  cloning the starter can run the full HTTP, worker, and scheduler stack with a
  single MySQL dependency while retaining `QUEUE_DRIVER=redis` (Asynq) as a
  drop-in option when throughput or isolation demands a dedicated broker.
- **Explicit MySQL SQL (`FOR UPDATE SKIP LOCKED`) instead of ORM-generated
  cross-dialect queue queries.** Database queue locking, lease updates, and
  upserts rely on predictable SQL semantics; writing explicit `database/sql`
  queries avoids hidden ORM allocations and ambiguous locking behavior across
  dialects. Teams migrating to PostgreSQL or SQLite update
  `internal/adapter/queue/database*.go` or select `QUEUE_DRIVER=redis`.
- **Scheduler enqueues durable jobs instead of running handlers in-process.**
  Keeping `app scheduler` strictly a lightweight minute dispatcher ensures
  scheduled work inherits retries, timeouts, failed-job inspection, and
  horizontal worker scaling without blocking subsequent ticks.
- **Pre-rendering mail before queuing instead of passing entity IDs to the
  worker.** Rendering mailables at dispatch time keeps `mail:send` generic and
  decoupled from domain repositories, and ensures the exact token or message
  content captured at trigger time is delivered even if the User changes later.
- **Throttled cleanup across worker goroutines instead of per-poll cleanup.**
  Running expiration deletes on every empty poll wasted write IOPS under high
  worker concurrency; throttling cleanup to a shared 30-second window bounds
  maintenance load without losing uniqueness or retention guarantees.
