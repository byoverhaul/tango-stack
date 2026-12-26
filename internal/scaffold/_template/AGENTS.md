# Repository guidelines

- `backend/`: Go API, queue worker, and scheduler. Read
  [backend/AGENTS.md](backend/AGENTS.md) before changing it.
- `frontend/`: TanStack Start app. Read
  [frontend/AGENTS.md](frontend/AGENTS.md) before changing it.
- `gateway/`: nginx configuration for the prod profile.
- `docker-compose.yml`: the `dev` and `prod` profiles.

[README.md](README.md) covers setup and commands. The more specific guide wins
when instructions differ.

## How the halves connect

The browser calls the Go API with httpOnly session cookies. In development it
calls `localhost:8080` through CORS. In production nginx serves both halves from
one origin. [Browser sessions](backend/docs/specs/identity-and-auth.md#browser-sessions)
defines the cookies, CSRF, and proxy rules.

When you change an API response, update its TypeScript type in
`frontend/src/features/` in the same commit. Nothing generates those types.

## Checks

- Backend changes: `make check` in `backend/`.
- Frontend changes: `bun run check`, `bun run typecheck`, and `bun run test` in
  `frontend/`.
- Changes to sign-in, cookies, or the gateway: `bun run test:e2e` in `frontend/`
  with the stack running.

## Commit workflow

- Use Conventional Commit subjects in the form `type(scope): summary`.
- Split work into small checkpoints. Each one builds and passes its own checks.
- Commit each checkpoint as soon as its checks pass, without waiting to be asked,
  on the current branch. Ask before pushing or rewriting published history.
- Stage only the files or hunks of that checkpoint. Do not amend earlier
  checkpoints or bypass hooks with `--no-verify`.

## Security

Never commit `.env` files or credentials. Add new settings to `.env.example` with
development placeholders.
