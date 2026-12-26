# tango-stack

`tango-stack` creates a customizable fullstack project by composing
[`go-craft`](https://github.com/rifkifajarramadhani/go-craft) for the Go Clean
Architecture backend with a TanStack Start frontend, Docker Compose, nginx
gateway, and aligned agent/architecture docs. Choose the HTTP framework,
database, queue, search, TanStack add-ons, and frontend tools you want—
interactively or through flags.

## Install

From a checkout, with Go 1.27.5 or later:

```sh
go install ./cmd/tango-stack
```

## Create a project

```sh
# Interactive: asks for project name, owner, Go framework, database, queue, search, TanStack tools, and frontend tools
tango-stack new

# Minimal core (default in --no-interaction: net/http + SQLite + minimal TanStack Start)
tango-stack new my-app --owner=acme --no-interaction

# Full batteries-included stack (net/http, MySQL 9.7, Database Queue, Scheduler, Auth UI, Query, Devtools, Tailwind, shadcn/ui, Biome, Vitest, Playwright, CI)
tango-stack new my-app --owner=acme --preset=full --no-interaction

# Custom selection
tango-stack new my-app --owner=acme \
  --framework=gin \
  --database=postgres \
  --queue=redis \
  --search=elasticsearch \
  --backend=auth,scheduler,ci \
  --tanstack=query,devtools,form,table,store \
  --frontend=tailwind,biome,vitest \
  --no-interaction

cd my-app
docker compose --profile dev up --build
```

Open <http://localhost:3000>. Development mail arrives in Mailpit at
<http://localhost:8025>.

| Flag | Effect |
| --- | --- |
| `--owner` | Sets the Go module to `github.com/<owner>/<name>/backend` |
| `--module` | Sets the complete Go module path instead |
| `-d`, `--directory` | Parent directory of the project (default: here) |
| `--preset` | Starting preset: `minimal` (default) or `full` |
| `--framework` | Go HTTP framework: `nethttp` (default), `fiber`, `gin`, `echo` |
| `--database` | Database driver: `sqlite` (minimal default), `mysql` (full default), `postgres` |
| `--queue` | Background queue driver: `none` (minimal default), `database` (full default), `redis` |
| `--search` | Search adapter: `none` (default), `elasticsearch` |
| `--backend` | Fullstack capabilities: `auth`, `scheduler`, `ci`, `all`, `none` |
| `--tanstack` | Comma-separated TanStack tools: `query`, `devtools`, `form`, `table`, `store`, `all`, `none` |
| `--frontend` | Comma-separated frontend tools: `tailwind`, `shadcn`, `biome`, `vitest`, `playwright`, `all`, `none` |
| `--no-interaction` | Fails instead of asking for missing values and uses minimal defaults for unset tools |
| `--skip-install` | Does not run `go mod tidy` or `bun install` |
| `--skip-git` | Does not run `git init` |

Dependencies between features are resolved automatically and reported in output:

- `auth` (pre-wired Auth UI) enables `tanstack:query`, `frontend:tailwind`, and `frontend:shadcn`.
- `scheduler` enables `queue:database` if no queue driver is selected.
- `shadcn` enables `frontend:tailwind`.

The command writes `.env` with random secrets for enabled services. It never
overwrites an existing directory, and a failed run leaves nothing behind.

## What a project can contain

| Part | Core (always included) | Selectable tools |
| --- | --- | --- |
| `backend/` | `go-craft` Go 1.27 Clean Architecture API with HttpOnly cookie sessions, CSRF, CORS, SMTP Mail (+ Mailpit), `AGENTS.md`, `docs/ARCHITECTURE.md`, and `docs/specs/` | HTTP framework (`nethttp`, `fiber`, `gin`, `echo`), Database (`sqlite`, `mysql`, `postgres`), Queue (`database`, `redis`/Asynq), Search (`elasticsearch` 9), Cron Scheduler |
| `frontend/` | TanStack Start, TanStack Router, React 19, Vite 8, Nitro 3, Bun, `AGENTS.md` | TanStack Query, Devtools, Form, Table, Store; Pre-wired Auth UI, Tailwind CSS 4, shadcn/ui (Base UI), Biome, Vitest, Playwright |
| `docker-compose.yml` | `dev` live reload and `prod` behind an nginx gateway + `migrate` + `mailpit` | Tailored automatically to enabled services (`db`, `worker`, `scheduler`, `redis`, `elasticsearch`) |
| `docs/fullstack-contract.md` | Browser session, CSRF, CORS, and gateway contract | Rendered for the generated project name |
| `.github/workflows/` | — | Optional `quality.yml` tailored to the enabled backend and frontend tools |

## Work on the generator

`make check` runs vet, lint, and the tests, which generate and verify a matrix
of `go-craft` backend configurations (`nethttp+sqlite`, `nethttp+mysql`,
`fiber+postgres+redis`, `gin+sqlite+elasticsearch`, `echo+mysql`). See
[AGENTS.md](AGENTS.md) for the structure, rules, and commit workflow.
