# __TANGO_TITLE__

A TanStack Start frontend and a Go Clean Architecture API.

## Start

You need Docker with Compose.

```bash
cp .env.example .env # skip this if .env exists
docker compose --profile dev up --build
```

| Service | Address |
| --- | --- |
| Frontend | <http://localhost:3000> |
| API | <http://localhost:8080> |
| Mailpit (development mail) | <http://localhost:8025> |

Create an account in the frontend, then open the verification link in Mailpit.
Both halves reload when you edit them, and migrations run on startup. If a port is
taken, change it in `.env`.

To make yourself an administrator, set `AUTH_BOOTSTRAP_ADMIN_EMAIL` in `.env`
before you verify that address.

## Develop

| Task | Command |
| --- | --- |
| Check the backend | `cd backend && make check` |
| Create a migration | `cd backend && make migrate-create name=create_something` |
| Install frontend packages for your editor | `cd frontend && bun install` |
| Check the frontend | `cd frontend && bun run check && bun run typecheck && bun run test` |
| Test the running stack in a browser | `cd frontend && bun run test:e2e` |

The backend checks need Go 1.27.5 or later, `goimports`, and `golangci-lint`. The
frontend needs Bun and Node.js 26. Run `bunx playwright install chromium` once
before the browser tests.

See [backend/README.md](backend/README.md) for the API, queue, scheduler, and mail,
and [frontend/AGENTS.md](frontend/AGENTS.md) for the frontend structure.

## Production

The prod profile builds minimal images and serves everything through nginx on
`GATEWAY_PORT`. To try it on your machine, with Mailpit receiving the mail:

```bash
docker compose --profile prod --profile mailpit up --build
```

Before you deploy, set these in the server's `.env`:

- `PUBLIC_URL`: the public `https://` origin. Email links use it.
- `DATABASE_PASSWORD`, `AUTH_JWT_ACCESS_SECRET`, and `AUTH_JWT_REFRESH_SECRET`:
  new random values, for example from `openssl rand -hex 32`. The API refuses to
  start with the placeholders.
- `MAIL_*`: your SMTP server.

The gateway serves plain HTTP, so put a TLS proxy in front of it. Session cookies
are `Secure` in production, and browsers drop them on an `http://` site other than
localhost.
