# Identity and Authentication

How this service models Users, Roles, email verification, refresh-token
sessions, and administrative access, including the consistency and delivery
boundaries enforced by the code today.

Domain vocabulary lives in [glossary.md](glossary.md). Layering and adapter
contracts live in [architecture.md](architecture.md); queued mail delivery and
scheduled token cleanup live in
[queue-and-scheduling.md](queue-and-scheduling.md).

## Entities and relationships

```text
User (users)
 ├── id, username (unique), email (unique), password (bcrypt hash)
 ├── role ('user' | 'admin'), email_verified_at (nullable)
 ├── pending_email, pending_email_unique (stored generated, unique)
 ├── token_version (int, starts at 1; bumped on verify, password, or role change)
 ├── 1:0..1 ── EmailVerificationToken (email_verification_tokens; unique user_id, unique token_hash)
 └── 1:*    ── RefreshToken (refresh_tokens; unique token_hash, revoked_at, expires_at)
```

Schema authority lives in
[internal/adapter/mysql/migrations/](../../internal/adapter/mysql/migrations/)
(`000001`–`000005`). Both `email_verification_tokens` and `refresh_tokens`
cascade on `users(id)` deletion.

## User validation and email normalization

Enforced in [internal/user/service.go](../../internal/user/service.go):

- **Username:** trimmed, must match `^[A-Za-z0-9_-]{3,50}$`, globally unique.
- **Password:** 12–72 bytes (matching bcrypt's 72-byte input boundary), hashed
  via `internal/adapter/password/bcrypt.go`.
- **Email:** trimmed, normalized with `NormalizeEmail`, validated via
  `net/mail.ParseAddress`, and unique across both `users.email` and
  `users.pending_email_unique`.
- **Unicode 15.0.0 email normalization:** `NormalizeEmail` preserves Unicode
  15.0.0 lowercase mapping using `rangetable.Assigned("15.0.0")` so characters
  unassigned in that version retain their original form across Go toolchain
  upgrades (such as Go 1.27). Active emails, Pending Emails, and
  `AUTH_BOOTSTRAP_ADMIN_EMAIL` all pass through `NormalizeEmail`. Changing this
  policy requires a coordinated data migration checking for lookup-key
  collisions among existing Users.

## Registration, verification, and delivery boundaries

Enforced in [internal/auth/service.go](../../internal/auth/service.go) and
[internal/adapter/mysql/identity/repository.go](../../internal/adapter/mysql/identity/repository.go):

- **Registration (`POST /api/auth/register`):**
  1. Validates input, hashes password, assigns `RoleUser` and `TokenVersion = 1`,
     and generates a 32-byte URL-safe random token stored only as its SHA-256
     hex digest (`email_verification_tokens.token_hash`).
  2. Inside a `READ COMMITTED` transaction (`RegisterUser`), locks any matching
     `pending_email_unique` row to reject conflicts, inserts the User and
     verification token, and invokes verification dispatch **before
     committing**.
  3. If dispatch fails, the transaction rolls back both the User and token so
     no committed User is left without an attempted verification delivery.
  4. Dispatch implementations must stay bounded by the request context because
     the database transaction remains open during dispatch.
- **Asymmetric trade-off on external dispatch:** if an external queue/mail
  dispatch succeeds and the subsequent database commit fails, that dispatched
  message cannot be rolled back atomically. Handlers and messages must tolerate
  duplicates and retries.
- **Verification (`POST /api/auth/verify-email`):**
  1. Runs in a transaction (`VerifyEmail`) that locks the unexpired token row
     (`FOR UPDATE`) and the User row (`FOR UPDATE`).
  2. Applies `User.VerifyEmail(now)`: if `PendingEmail` is non-empty, promotes
     `PendingEmail` to `Email` and clears `PendingEmail`; sets
     `EmailVerifiedAt`; increments `TokenVersion`; returns `FirstVerification`
     (`true` only when `EmailVerifiedAt` was previously `nil`).
  3. Evaluates the **Bootstrap Admin** policy while locks are held: if
     `AUTH_BOOTSTRAP_ADMIN_EMAIL` is set, matches the User's normalized email,
     and `COUNT(*) WHERE role = 'admin'` is `0`, promotes the User to
     `RoleAdmin`.
  4. Deletes the User's verification token and revokes all active refresh
     tokens in the same transaction.
  5. **After commit**, sends a welcome email **only on First Verification**,
     best-effort. Welcome dispatch failure is logged and never reverts or fails
     the completed verification. Verifying a Pending Email on an
     already-verified User never sends another welcome email.
- **Resend and profile-triggered verification:**
  - `POST /api/auth/resend-verification` checks `GetUserByEmailOrPending`,
    no-ops for unknown or already-verified Users with no Pending Email, and
    always returns HTTP `200` to avoid account enumeration.
  - Verification token issuance is rate-limited to at most once per minute per
    User (`CanIssueEmailVerification`).
  - Admin user creation (`POST /api/users`) and profile updates (`PATCH
    /api/users/me`, `PUT /api/users/{id}`) persist first and trigger
    `SendVerificationForUser` afterward as a best-effort follow-up (logged on
    failure, resendable via `/api/auth/resend-verification`).

## Authentication, tokens, and session invalidation

Enforced in [internal/auth/service.go](../../internal/auth/service.go),
[internal/adapter/http/middleware/jwt_middleware.go](../../internal/adapter/http/middleware/jwt_middleware.go),
and
[internal/adapter/mysql/identity/repository.go](../../internal/adapter/mysql/identity/repository.go):

- **Login (`POST /api/auth/login`):**
  - Always runs a bcrypt comparison — using a dummy hash when the User does not
    exist — to reduce timing differences between known and unknown emails.
  - Requires a Verified Email (`ErrEmailUnverified` -> `403`).
  - Issues an access JWT (`user_id` + `token_version`, default 15m TTL) and a
    refresh JWT (default 168h TTL) persisted as a SHA-256 hash in
    `refresh_tokens`.
  - Delivers both only as cookies; response bodies never contain tokens. See
    [Browser sessions](#browser-sessions).
- **Authenticated requests (`JWTAuth` middleware):**
  - Validates the access JWT from its cookie, loads the live User by `claims.UserID`,
    and rejects requests when the User is missing, unverified, or has a
    mismatched `TokenVersion`.
  - Distinguishes missing Users (`401`) from transient database errors (`503`).
- **Refresh (`POST /api/auth/refresh`):**
  - Validates the refresh JWT signature/expiry, verifies an active unrevoked
    matching row in `refresh_tokens`, checks live `User.TokenVersion` and
    `EmailVerified()`, and atomically rotates the refresh token in a
    transaction (revoking the old hash only when `revoked_at IS NULL AND
    expires_at > now`, then inserting the replacement).
- **Logout (`POST /api/auth/logout`):**
  - Idempotent: an empty, unknown, or already-revoked refresh token still
    returns `200` without revealing token validity.
  - Expires the session cookies.
- **Global session invalidation:**
  - Password change (`PUT /api/users/me/password`), role change (`PUT
    /api/users/{id}/role`), and email verification (`POST /api/auth/verify-email`)
    all increment `users.token_version` and revoke every active refresh token
    for that User in the same transaction.
- **JWT startup guard:**
  - The HTTP server refuses to start in any environment unless access and
    refresh JWT secrets are distinct and at least 32 bytes long; non-dev/test
    environments also reject placeholder values.

## Browser sessions

Enforced in [internal/adapter/http/handler/cookies.go](../../internal/adapter/http/handler/cookies.go)
and [internal/adapter/http/middleware/](../../internal/adapter/http/middleware/):

| Cookie | Path | `HttpOnly` | Purpose |
| --- | --- | --- | --- |
| `__TANGO_NAME___access` | `/` | yes | Access JWT |
| `__TANGO_NAME___refresh` | `/api/auth` | yes | Refresh JWT, sent only to auth routes |
| `__TANGO_NAME___csrf` | `/` | no | Random value the frontend mirrors into a header |

- All three are host-only and `SameSite=Lax`. They are `Secure` in every
  environment except development and test.
- **CSRF:** state-changing session routes, refresh, and logout require
  `X-CSRF-Token` to equal the CSRF cookie. Register, login, verify, and resend
  are exempt because signed-out clients have no CSRF cookie.
- **CORS:** only the origin in `AUTH_FRONTEND_URL` may send credentials.
- **Email links:** verification emails link to
  `AUTH_FRONTEND_URL/verify-email#token=…`. The token is in the fragment, so it
  never reaches access logs or `Referer` headers.
- **Client IP:** rate limits use the connection address.
  `APP_TRUSTED_PROXY_RANGES` lists the CIDRs whose `X-Forwarded-For` is honored,
  read from right to left up to the first untrusted hop. Behind a proxy that is
  not listed, every user shares one rate-limit bucket.

## Roles, admin operations, and concurrency consistency

Enforced in [internal/user/service.go](../../internal/user/service.go) and
[internal/adapter/mysql/identity/repository.go](../../internal/adapter/mysql/identity/repository.go):

- Core services perform fast validation and business-rule checks; persistence is
  authoritative for invariants exposed to concurrency.
- **Role change (`PUT /api/users/{id}/role`):**
  - Actors cannot change their own Role (`actorID == targetID` -> `403`).
  - Only a verified User can be promoted to `RoleAdmin` (`User.CanPromote()`).
  - Re-checks actor admin status, target verification state, and last-admin
    protection (`SELECT id FROM users WHERE role = 'admin' FOR UPDATE`) inside
    one transaction before updating `role`, incrementing `token_version`, and
    revoking refresh tokens.
- **Deletion (`DELETE /api/users/{id}`, `DELETE /api/users/me`):**
  - Admins cannot delete themselves via the admin endpoint (`403`); self-delete
    requires the current password (`DELETE /api/users/me`).
  - Deleting an Admin locks all admin rows (`FOR UPDATE`) and fails with
    `ErrLastAdmin` if only one Admin remains.
- **Profile update (`PATCH /api/users/me`, `PUT /api/users/{id}`):**
  - Changing an email writes to `pending_email` (never overwriting the active
    `email` directly) after checking both `email` and `pending_email_unique`
    under row lock; setting the email back to the current active email clears
    `pending_email`.
- **Listing Users (`GET /api/users`):**
  - Supports cursor pagination (`after_id >= 0`, returns `next_after_id` when
    more rows exist; omits `total` unless `include_total=true`) and offset
    pagination (`page >= 1`, computes `total` on page 1 by default and omits it
    on deeper pages unless `include_total=true`).
  - `after_id` and `page` are mutually exclusive (`400`), and `limit` is capped
    at `100` (default `20`).

## Key decisions and rejected alternatives

- **Verification dispatch inside the registration transaction vs.
  post-commit dispatch or transactional outbox.** Dispatching inside the
  registration transaction guarantees that a dispatch failure rolls back User
  and token creation, preventing stranded unverified Users who never received a
  verification email. The accepted asymmetric trade-off is that a rare commit
  failure after an external queue/mail dispatch cannot roll back the dispatched
  message, so handlers must stay idempotent and context-bounded. A
  **transactional outbox** is the preferred upgrade path when strict atomicity
  between identity state and external dispatch is required.
- **Best-effort welcome delivery after commit (First Verification only).**
  Rolling back a completed email verification because a welcome email failed to
  queue would break account activation for a non-critical side effect. Committing
  identity state first and treating welcome dispatch as best-effort keeps
  verification reliable while gating welcome delivery strictly to First
  Verification so Pending Email updates never re-trigger onboarding mail.
- **Generated `pending_email_unique` column instead of application-only email
  conflict checks.** MySQL treats `''` as a duplicate value in a plain unique
  index; storing `NULLIF(pending_email, '')` as a stored generated column with a
  unique index (`ux_users_pending_email`) enforces Pending Email uniqueness at
  the database layer without changing Go string zero-value semantics.
- **Live `token_version` lookup + persisted hashed refresh tokens instead of
  stateless-only JWTs.** Checking `token_version` on access requests and storing
  SHA-256 refresh token hashes enables immediate session revocation on password
  change, role change, email verification, and logout without storing raw
  tokens in MySQL.
- **Row-locked last-admin and Bootstrap Admin checks in persistence instead of
  service-only counts.** Concurrent role demotions, deletions, or bootstrap
  verifications would race if checked only in `internal/user` or
  `internal/auth`; locking admin and target rows inside MySQL transactions keeps
  authority invariants sound under concurrency.
- **Pinned Unicode 15.0.0 lowercase email normalization.** Keeps normalized
  lookup keys identical across Go runtime upgrades; changing normalization
  tables is deferred until an explicit collision-checking migration is planned.
