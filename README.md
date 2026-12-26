# tango-stack

`tango-stack` creates a customizable fullstack project: a TanStack Start
frontend and a Go Clean Architecture API. Choose only the TanStack add-ons,
frontend tools, and backend capabilities you want—interactively or through
flags. The template is embedded in the binary, so only package downloads need a
network.

## Install

From a checkout, with Go 1.27.5 or later:

```sh
go install ./cmd/tango-stack
```

## Create a project

```sh
# Interactive: asks for project name, owner, TanStack tools, frontend tools, and backend capabilities
tango-stack new

# Minimal core (default in --no-interaction)
tango-stack new my-app --owner=acme --no-interaction

# Full batteries-included stack (Auth, MySQL, Mail, Queue, Scheduler, Query, Devtools, Tailwind, shadcn/ui, Biome, Vitest, Playwright, CI)
tango-stack new my-app --owner=acme --preset=full --no-interaction

# Custom selection
tango-stack new my-app --owner=acme \
  --tanstack=query,devtools,form,table,store \
  --frontend=tailwind,biome,vitest \
  --backend=database,mail,scheduler,ci \
  --queue=redis \
  --no-interaction

cd my-app
docker compose --profile dev up --build
```

Open <http://localhost:3000>. If Mail is enabled, development mail arrives in
Mailpit at <http://localhost:8025>.

| Flag | Effect |
| --- | --- |
| `--owner` | Sets the Go module to `github.com/<owner>/<name>/backend` |
| `--module` | Sets the complete Go module path instead |
| `-d`, `--directory` | Parent directory of the project (default: here) |
| `--preset` | Starting preset: `minimal` (default) or `full` |
| `--tanstack` | Comma-separated TanStack tools: `query`, `devtools`, `form`, `table`, `store`, `all`, `none` |
| `--frontend` | Comma-separated frontend tools: `tailwind`, `shadcn`, `biome`, `vitest`, `playwright`, `all`, `none` |
| `--backend` | Comma-separated backend capabilities: `database`, `auth`, `mail`, `scheduler`, `ci`, `all`, `none` |
| `--queue` | Background queue driver: `none` (default), `database`, `redis` |
| `--no-interaction` | Fails instead of asking for missing values and uses minimal defaults for unset tools |
| `--skip-install` | Does not run `bun install` |
| `--skip-git` | Does not run `git init` |

Dependencies between features are resolved automatically and reported in output:

- `auth` enables `backend:database`, `backend:mail`, `tanstack:query`, `frontend:tailwind`, and `frontend:shadcn`.
- `scheduler` enables `queue:database` (and `backend:database`) if no queue driver is selected.
- `queue:database` enables `backend:database`.
- `shadcn` enables `frontend:tailwind`.

The command writes `.env` with random secrets for enabled services. It never
overwrites an existing directory, and a failed run leaves nothing behind.

## What a project can contain

| Part | Core (always included) | Selectable tools |
| --- | --- | --- |
| `frontend/` | TanStack Start, TanStack Router, React 19, Vite 8, Nitro 3, Bun | TanStack Query, Devtools, Form, Table, Store; Tailwind CSS 4, shadcn/ui (Base UI), Biome, Vitest, Playwright |
| `backend/` | Go 1.27, `net/http`, structured logging, health checks, CORS | MySQL 9.7 (`database/sql` + migrations), Cookie-session Auth & RBAC with CSRF, SMTP Mail (+ Mailpit), Queue worker (`database` or `redis` / Asynq), Cron Scheduler |
| `docker-compose.yml` | `dev` live reload and `prod` behind an nginx gateway | Tailored automatically to enabled services (`db`, `migrate`, `worker`, `scheduler`, `mailpit`, `redis`) |
| `.github/workflows/` | — | Optional `quality.yml` tailored to the enabled tools |

## Work on the generator

`make check` runs vet, lint, and the tests, which generate and verify a matrix
of backend configurations (`minimal`, `full`, `database-only`, `mail-only`,
`auth-sync-mail`, `redis-queue`). See [AGENTS.md](AGENTS.md) for the structure,
rules, and commit workflow.
