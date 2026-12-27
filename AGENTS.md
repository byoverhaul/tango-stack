# Repository guidelines

`tango-stack` generates a customizable TanStack Start and Go Clean Architecture
project by composing `go-craft` (`github.com/rifkifajarramadhani/go-craft/pkg/scaffold`)
for `backend/` and pinned `@tanstack/cli` (`bunx @tanstack/cli@<version>`) for
`frontend/` with an additive full-stack overlay (Auth UI, `api.ts`, Compose,
nginx gateway, and aligned agent/architecture docs). Optional backend adapters,
official TanStack add-ons, and frontend tools are selected interactively or via
CLI flags (defaulting to minimal in `--no-interaction`, with `--preset=full`
for the complete batteries-included stack). Update this file in the same change
when the structure, commands, or rules below change.

## Structure

- `cmd/tango-stack`: entry point.
- `internal/cli`: the `new` command, its interactive `huh` prompts and flags
  (`--preset`, `--framework`, `--database`, `--queue`, `--search`, `--backend`,
  `--tanstack`, `--tanstack-addons`, `--frontend`), and post-generation steps
  (`git init`, `go mod tidy`, `bun install`). A failed step warns; it does not
  fail the command.
- `internal/scaffold`: validates options and resolves feature dependencies
  (`features.go`), generates and adapts `backend/` via `go-craft/pkg/scaffold`
  (`backend.go`), generates and surgically patches `frontend/` via pinned
  `@tanstack/cli` (`frontend.go`), filters static overlay files (`filter.go`),
  renders feature-dependent root/frontend overlay files (`render_root.go`,
  `render_frontend.go`), runs Biome formatting when enabled, writes `.env`,
  then atomically renames the staging directory to the destination.
- `internal/scaffold/_template`: static embedded root, gateway, and additive
  frontend overlay assets (Auth UI, UI primitives, Playwright config, E2E spec).

## Template rules

- Use `__TANGO_MODULE__` for the Go module path, `__TANGO_NAME__` for the project
  name, and `__TANGO_TITLE__` for the display name in static `_template` files.
- Feature-dependent files are rendered from `internal/scaffold/render*.go` using
  `<%` / `%>` delimiters so JSX braces and GitHub Actions expressions need no
  escaping.
- Backend Go code, adapters, and backend docs (`backend/AGENTS.md`,
  `backend/docs/`) are owned by `go-craft`—do not duplicate backend templates
  here. `backend.go` invokes `go-craft` with `AuthTransport: "cookie"` and
  applies only minimal monorepo adaptations (`Dockerfile`, `Makefile`,
  `AGENTS.md` header, and removing standalone Compose/CI).
- Frontend base scaffold (`package.json`, `vite.config.ts`, `tsconfig.json`,
  `src/router.tsx`, `src/routes/__root.tsx`, `src/styles.css`, `biome.json`,
  `components.json`, `.cta.json`, official add-ons) is owned by pinned
  `@tanstack/cli` (`TanStackCLIVersion` in `internal/scaffold/frontend.go`).
  Keep `tango-stack`'s frontend overlay additive and patch only narrow seams
  (`package.json` JSON merge, `vite.config.ts` polling, `__root.tsx` title +
  `<SiteHeader />`, `biome.json` style alignment).
- Do not run `bun install` or builds inside `_template`: everything there is
  embedded. Generate a project and work in that, then copy the change back.
- Root and frontend agent guidance lives in `render_root.go` (`AGENTS.md`,
  `docs/fullstack-contract.md`) and `render_frontend.go` (`frontend/AGENTS.md`).

## Versions

Change a version everywhere it appears:

| Pin | Location |
| --- | --- |
| Go | `go.mod`, `.github/workflows/ci.yml`, `internal/scaffold/render_root.go`, and `go-craft` |
| Bun | `.github/workflows/ci.yml`, `internal/scaffold/render_frontend.go`, `internal/scaffold/render_root.go` |
| `@tanstack/cli` | `TanStackCLIVersion` in `internal/scaffold/frontend.go` |
| Container images | `internal/scaffold/render_root.go` and `internal/scaffold/render_frontend.go` |

## Verify

`make check` is the gate for every change (requires Go and Bun on `PATH`).
After a change to Compose, the gateway, authentication, or the frontend, also
generate a project (both minimal and `--preset=full`), start it, and run its
browser test (`bun run test:e2e`). CI does this against the prod profile.

## Commit workflow

- Use Conventional Commit subjects in the form `type(scope): summary`.
- Split work into small checkpoints. Each one builds and passes `make check`.
- Commit each checkpoint as soon as its checks pass, without waiting to be asked,
  on the current branch. Ask before pushing or rewriting published history.
- Stage only the files or hunks of that checkpoint. Do not amend earlier
  checkpoints or bypass hooks with `--no-verify`.
