# Repository guidelines

`tango-stack` generates a customizable TanStack Start and Go Clean Architecture
project. The minimal core (TanStack Start + Router on the frontend, Go
`net/http` Clean Architecture API on the backend) is always included; optional
TanStack add-ons, frontend tools, and backend capabilities are selected
interactively or via CLI flags (defaulting to minimal in `--no-interaction`,
with `--preset=full` for the complete batteries-included stack). Update this file
in the same change when the structure, commands, or rules below change.

## Structure

- `cmd/tango-stack`: entry point.
- `internal/cli`: the `new` command, its interactive `huh` prompts and flags
  (`--preset`, `--tanstack`, `--frontend`, `--backend`, `--queue`), and the
  steps that run after generation (`git init`, `bun install`). A failed step
  warns; it does not fail the command.
- `internal/scaffold`: validates options and resolves feature dependencies
  (`features.go`), filters static template files (`filter.go`), renders
  feature-dependent files (`render*.go`), formats Go, writes `.env`, then
  renames the staging directory to the destination.
- `internal/scaffold/_template`: static embedded template assets for the
  generated project.

## Template rules

- Use `__TANGO_MODULE__` for the Go module path, `__TANGO_NAME__` for the project
  name, and `__TANGO_TITLE__` for the display name in static `_template` files.
- Feature-dependent files are rendered from `internal/scaffold/render*.go` using
  `<%` / `%>` delimiters so Go struct literals, JSX braces, and GitHub Actions
  expressions need no escaping.
- Keep generated Go files free of prose comments: generated backends run
  `comment_policy_test.go` and `golangci-lint` (`wsl_v5`, `goimports`).
- `backend/go.mod` is stored as `go.mod.tmpl` in `_template` (and rendered
  dynamically by `buildBackendGoMod`). A real `go.mod` inside `_template` would
  start a nested module, and Go would leave the backend out of embedded files.
- Do not run `bun install` or builds inside `_template`: everything there is
  embedded. Generate a project and work in that, then copy the change back.
- Agent guidance for generated projects lives in the template's `AGENTS.md`
  files (and `render_root.go` / `render_frontend.go`).

## Origin

The backend started as `golang-clean-architecture` at commit `5534a6d` and is
now maintained here. Upstream changes do not arrive on their own. The main
differences are modular feature generation, cookie sessions with CSRF
protection, trusted-proxy client IPs, email links to the frontend, and
MySQL 9.7.

## Versions

Change a version everywhere it appears:

| Pin | Location |
| --- | --- |
| Go | `go.mod`, `.github/workflows/ci.yml`, `internal/scaffold/render_backend.go`, `internal/scaffold/render_root.go`, and in `_template`: `backend/go.mod.tmpl`, `backend/Dockerfile`, `quality.yml`, READMEs |
| Bun | `.github/workflows/ci.yml`, `internal/scaffold/render_frontend.go`, `internal/scaffold/render_root.go`, and in `_template`: `frontend/Dockerfile`, `frontend/package.json`, `quality.yml` |
| Container images | `internal/scaffold/render_root.go`, `internal/scaffold/render_backend.go`, `internal/scaffold/render_frontend.go`, and `_template`'s `docker-compose.yml`, Dockerfiles, and `quality.yml` |

## Verify

`make check` is the gate for every change. After a change to Compose, the
gateway, authentication, or the frontend, also generate a project (both minimal
and `--preset=full`), start it, and run its browser test (`bun run test:e2e`).
CI does this against the prod profile.

## Commit workflow

- Use Conventional Commit subjects in the form `type(scope): summary`.
- Split work into small checkpoints. Each one builds and passes `make check`.
- Commit each checkpoint as soon as its checks pass, without waiting to be asked,
  on the current branch. Ask before pushing or rewriting published history.
- Stage only the files or hunks of that checkpoint. Do not amend earlier
  checkpoints or bypass hooks with `--no-verify`.
