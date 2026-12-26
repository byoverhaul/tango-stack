package scaffold

func renderRootFiles(data renderData) ([]renderedFile, error) {
	files := []renderedFile{}

	compose, err := renderTextTemplate("docker-compose.yml", dockerComposeTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "docker-compose.yml", content: compose})

	envExample, err := renderTextTemplate(".env.example", envExampleTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: ".env.example", content: envExample})

	if data.Features.Backend.CI {
		ci, err := renderTextTemplate("quality.yml", qualityWorkflowTmpl, data)
		if err != nil {
			return nil, err
		}

		files = append(files, renderedFile{path: ".github/workflows/quality.yml", content: ci})
	}

	readme, err := renderTextTemplate("README.md", rootReadmeTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "README.md", content: readme})

	agents, err := renderTextTemplate("AGENTS.md", rootAgentsTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "AGENTS.md", content: agents})

	return files, nil
}

const dockerComposeTmpl = `name: <%.Name%>

volumes:
<%- if .Features.Backend.Database%>
  db_data:
<%- end%>
  frontend_node_modules:
  go_build_cache:
  go_mod_cache:
<%- if or .Features.Backend.Database .Features.HasQueue%>

x-backend-environment: &backend-environment
<%- if .Features.Backend.Database%>
  DATABASE_HOST: db
<%- end%>
<%- if .Features.HasRedisQueue%>
  REDIS_ADDRESS: redis:6379
<%- end%>
<%- if .Features.HasQueue%>
  QUEUE_DRIVER: ${QUEUE_DRIVER:-<%.Features.Backend.Queue%>}
<%- end%>
<%- end%>
<%- if or .Features.Backend.Database .Features.HasRedisQueue%>

x-backend-depends-on: &backend-depends-on
<%- if .Features.Backend.Database%>
  db:
    condition: service_healthy
<%- end%>
<%- if .Features.HasMigrations%>
  migrate:
    condition: service_completed_successfully
<%- end%>
<%- if .Features.HasRedisQueue%>
  redis:
    condition: service_healthy
<%- end%>
<%- end%>

x-backend-dev: &backend-dev
  profiles: [dev]
  build:
    context: ./backend
    target: development
  env_file: .env
  environment:
<%- if or .Features.Backend.Database .Features.HasQueue%>
    <<: *backend-environment
<%- end%>
<%- if .Features.Backend.Auth%>
    AUTH_FRONTEND_URL: http://localhost:${FRONTEND_DEV_PORT:-3000}
<%- else%>
    APP_FRONTEND_URL: http://localhost:${FRONTEND_DEV_PORT:-3000}
<%- end%>
  volumes:
    - ./backend:/app
    - go_build_cache:/root/.cache/go-build:nocopy
    - go_mod_cache:/go/pkg/mod:nocopy
<%- if or .Features.Backend.Database .Features.HasRedisQueue%>
  depends_on: *backend-depends-on
<%- end%>

x-backend-prod: &backend-prod
  profiles: [prod]
  build:
    context: ./backend
    target: production
  env_file: .env
  environment:
<%- if or .Features.Backend.Database .Features.HasQueue%>
    <<: *backend-environment
<%- end%>
    APP_ENVIRONMENT: production
    APP_TRUSTED_PROXY_RANGES: ${APP_TRUSTED_PROXY_RANGES:-10.0.0.0/8,172.16.0.0/12,192.168.0.0/16}
<%- if .Features.Backend.Auth%>
    AUTH_FRONTEND_URL: ${PUBLIC_URL:-}
<%- else%>
    APP_FRONTEND_URL: ${PUBLIC_URL:-}
<%- end%>
  restart: unless-stopped
  read_only: true
  tmpfs:
    - /tmp
  pids_limit: 256
  security_opt:
    - no-new-privileges:true
  cap_drop:
    - ALL
<%- if or .Features.Backend.Database .Features.HasRedisQueue%>
  depends_on: *backend-depends-on
<%- end%>

services:
  frontend-dev:
    profiles: [dev]
    build:
      context: ./frontend
      target: development
    command: sh -c "if [ -f bun.lock ]; then bun install --frozen-lockfile; else bun install; fi && bun run dev --host 0.0.0.0"
    environment:
      VITE_API_URL: http://localhost:${BACKEND_DEV_PORT:-8080}
      VITE_USE_POLLING: "true"
    ports:
      - "127.0.0.1:${FRONTEND_DEV_PORT:-3000}:3000"
    volumes:
      - ./frontend:/app
      - frontend_node_modules:/app/node_modules

  server-dev:
    <<: *backend-dev
    command: air -c .air.toml
    ports:
      - "127.0.0.1:${BACKEND_DEV_PORT:-8080}:8080"
<%- if .Features.HasQueue%>

  worker-dev:
    <<: *backend-dev
    command: air -c .air.worker.toml
<%- end%>
<%- if .Features.Backend.Scheduler%>

  scheduler-dev:
    <<: *backend-dev
    command: go run ./cmd/app scheduler
<%- end%>

  frontend-prod:
    profiles: [prod]
    build:
      context: ./frontend
      target: production
    restart: unless-stopped
    read_only: true
    tmpfs:
      - /tmp
    pids_limit: 256
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL

  server-prod:
    <<: *backend-prod
    command: app serve
    healthcheck:
      test: ["CMD", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8080/health/ready"]
      interval: 10s
      timeout: 3s
      start_period: 10s
      retries: 5
<%- if .Features.HasQueue%>

  worker-prod:
    <<: *backend-prod
    command: app worker
    healthcheck:
      disable: true
<%- end%>
<%- if .Features.Backend.Scheduler%>

  scheduler-prod:
    <<: *backend-prod
    command: app scheduler
    healthcheck:
      disable: true
<%- end%>

  gateway:
    profiles: [prod]
    image: nginx:1.30-alpine
    ports:
      - "${GATEWAY_BIND:-127.0.0.1}:${GATEWAY_PORT:-8088}:80"
    volumes:
      - ./gateway/nginx.conf:/etc/nginx/conf.d/default.conf:ro
    restart: unless-stopped
    read_only: true
    tmpfs:
      - /var/cache/nginx
      - /var/run
      - /tmp
    pids_limit: 256
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL
    cap_add:
      - NET_BIND_SERVICE
      - CHOWN
      - SETUID
      - SETGID
    depends_on:
      frontend-prod:
        condition: service_healthy
      server-prod:
        condition: service_healthy
    healthcheck:
      test: ["CMD", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1/healthz"]
      interval: 10s
      timeout: 3s
      retries: 5
<%- if .Features.HasMigrations%>

  migrate:
    profiles: [dev, prod]
    image: migrate/migrate:v4.20.1
    volumes:
      - ./backend/internal/adapter/mysql/migrations:/migrations:ro
    command:
      - -path=/migrations
      - -database=mysql://app:${DATABASE_PASSWORD:?DATABASE_PASSWORD must be set in .env}@tcp(db:3306)/db_name
      - up
    depends_on:
      db:
        condition: service_healthy
<%- end%>
<%- if .Features.Backend.Database%>

  db:
    image: mysql:9.7
    profiles: [dev, prod]
    restart: unless-stopped
    ports:
      - "127.0.0.1:${DB_HOST_PORT:-3306}:3306"
    environment:
      MYSQL_ROOT_PASSWORD: ${DATABASE_ROOT_PASSWORD:-${DATABASE_PASSWORD:?DATABASE_PASSWORD must be set in .env}}
      MYSQL_DATABASE: db_name
      MYSQL_USER: app
      MYSQL_PASSWORD: ${DATABASE_PASSWORD:?DATABASE_PASSWORD must be set in .env}
    volumes:
      - db_data:/var/lib/mysql
    healthcheck:
      test: ["CMD-SHELL", "MYSQL_PWD=$$MYSQL_ROOT_PASSWORD mysqladmin ping -h 127.0.0.1 -u root"]
      interval: 5s
      timeout: 5s
      retries: 30
<%- end%>
<%- if .Features.Backend.Mail%>

  mailpit:
    profiles: [dev, mailpit]
    image: axllent/mailpit:v1.35.0
    ports:
      - "127.0.0.1:${MAILPIT_UI_PORT:-8025}:8025"
<%- end%>
<%- if .Features.HasRedisQueue%>

  redis:
    profiles: [dev, prod]
    image: redis:8.12-alpine
    restart: unless-stopped
    command: >-
      sh -c 'if [ -n "$$REDIS_PASSWORD" ]; then
      exec redis-server --requirepass "$$REDIS_PASSWORD";
      else exec redis-server; fi'
    environment:
      REDIS_PASSWORD: ${REDIS_PASSWORD:-}
    healthcheck:
      test: ["CMD-SHELL", "if [ -n \"$$REDIS_PASSWORD\" ]; then REDISCLI_AUTH=\"$$REDIS_PASSWORD\" redis-cli ping; else redis-cli ping; fi"]
      interval: 5s
      timeout: 3s
      retries: 10
<%- end%>
`

const envExampleTmpl = `# Copy this file to .env. Never commit real credentials.
APP_ENVIRONMENT=development
<%- if .Features.Backend.Database%>

DATABASE_PASSWORD=local-development-only
<%- end%>
<%- if .Features.Backend.Auth%>
AUTH_JWT_ACCESS_SECRET=local-development-access-secret-change-me
AUTH_JWT_REFRESH_SECRET=local-development-refresh-secret-change-me

# The first account verified with this address becomes the administrator.
AUTH_BOOTSTRAP_ADMIN_EMAIL=
<%- end%>

# Public origin of the prod profile. Use https everywhere except localhost.
PUBLIC_URL=http://localhost:8088
GATEWAY_BIND=127.0.0.1
GATEWAY_PORT=8088
<%- if .Features.HasQueue%>

QUEUE_DRIVER=<%.Features.Backend.Queue%>
<%- if .Features.HasRedisQueue%>
REDIS_PASSWORD=
<%- end%>
<%- end%>
<%- if .Features.Backend.Mail%>

# Mail goes to Mailpit unless these point at a real SMTP server.
MAIL_HOST=mailpit
MAIL_PORT=1025
MAIL_USERNAME=
MAIL_PASSWORD=
MAIL_ENCRYPTION=none
MAIL_FROM_ADDRESS=hello@example.com
<%- end%>

# Host ports for the dev profile. Change them when another project uses one.
FRONTEND_DEV_PORT=3000
BACKEND_DEV_PORT=8080
<%- if .Features.Backend.Database%>
DB_HOST_PORT=3306
<%- end%>
<%- if .Features.Backend.Mail%>
MAILPIT_UI_PORT=8025
<%- end%>
`

const qualityWorkflowTmpl = `name: quality

on:
  push:
    branches: [main]
  pull_request:

permissions:
  contents: read

env:
  GO_VERSION: "1.27.5"
  GOLANGCI_LINT_VERSION: v2.16.0
  BUN_VERSION: "1.4.5"

jobs:
  backend:
    runs-on: ubuntu-latest
    defaults:
      run:
        working-directory: backend
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: ${{ env.GO_VERSION }}
          cache-dependency-path: backend/go.sum
      - run: go vet ./...
      - run: go test -race ./...
      - uses: golangci/golangci-lint-action@v9
        with:
          version: ${{ env.GOLANGCI_LINT_VERSION }}
          working-directory: backend
      - run: go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
<%- if .Features.HasMigrations%>

  backend-integration:
    runs-on: ubuntu-latest
    defaults:
      run:
        working-directory: backend
    services:
      mysql:
        image: mysql:9.7
        env:
          MYSQL_ROOT_PASSWORD: test-password
          MYSQL_DATABASE: db_name
        ports:
          - 3306:3306
        options: >-
          --health-cmd "mysqladmin ping -h 127.0.0.1 -ptest-password"
          --health-interval 5s --health-timeout 5s --health-retries 30
    env:
<%- if .Features.HasDatabaseQueue%>
      QUEUE_TEST_MYSQL_DSN: root:test-password@tcp(localhost:3306)/db_name?parseTime=true&interpolateParams=true
<%- end%>
<%- if .Features.Backend.Auth%>
      USER_TEST_MYSQL_DSN: root:test-password@tcp(localhost:3306)/db_name?parseTime=true&interpolateParams=true
<%- end%>
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: ${{ env.GO_VERSION }}
          cache-dependency-path: backend/go.sum
      - run: go install -tags mysql github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1
      - run: migrate -database 'mysql://root:test-password@tcp(localhost:3306)/db_name' -path internal/adapter/mysql/migrations up
      - run: make test-integration
<%- end%>

  frontend:
    runs-on: ubuntu-latest
    defaults:
      run:
        working-directory: frontend
    steps:
      - uses: actions/checkout@v7
      - uses: oven-sh/setup-bun@v2
        with:
          bun-version: ${{ env.BUN_VERSION }}
      - uses: actions/setup-node@v6
        with:
          node-version-file: frontend/.nvmrc
      - run: if [ -f bun.lock ]; then bun install --frozen-lockfile; else bun install; fi
<%- if .Features.Frontend.Biome%>
      - run: bun run check
<%- end%>
      - run: bun run typecheck
<%- if .Features.Frontend.Vitest%>
      - run: bun run test
<%- end%>
      - run: bun audit
<%- if .Features.Frontend.Playwright%>

  e2e:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: oven-sh/setup-bun@v2
        with:
          bun-version: ${{ env.BUN_VERSION }}
      - run: |
          cp .env.example .env
<%- if .Features.Backend.Auth%>
          echo "AUTH_JWT_ACCESS_SECRET=$(openssl rand -hex 32)" >> .env
          echo "AUTH_JWT_REFRESH_SECRET=$(openssl rand -hex 32)" >> .env
<%- end%>
      - run: docker compose --profile prod<%if .Features.Backend.Mail%> --profile mailpit<%end%> up --build --detach --wait
      - working-directory: frontend
        env:
          E2E_BASE_URL: http://localhost:8088
        run: |
          if [ -f bun.lock ]; then bun install --frozen-lockfile; else bun install; fi
          bunx playwright install --with-deps chromium
          bun run test:e2e
      - if: failure()
        run: docker compose --profile prod logs --tail=100
<%- end%>
`

const rootReadmeTmpl = `# <%.Title%>

A TanStack Start frontend and a Go Clean Architecture API.

## Start

You need Docker with Compose.

` + "```bash" + `
cp .env.example .env # skip this if .env exists
docker compose --profile dev up --build
` + "```" + `

| Service | Address |
| --- | --- |
| Frontend | <http://localhost:3000> |
| API | <http://localhost:8080> |
<%- if .Features.Backend.Mail%>
| Mailpit (development mail) | <http://localhost:8025> |
<%- end%>

Both halves reload when you edit them<%if .Features.HasMigrations%>, and migrations run on startup<%end%>. If a port is taken, change it in ` + "`.env`" + `.
<%- if .Features.Backend.Auth%>

Create an account in the frontend, then open the verification link in Mailpit.
To make yourself an administrator, set ` + "`AUTH_BOOTSTRAP_ADMIN_EMAIL`" + ` in ` + "`.env`" + `
before you verify that address.
<%- end%>

## Develop

| Task | Command |
| --- | --- |
| Check the backend | ` + "`cd backend && make check`" + ` |
<%- if .Features.Backend.Database%>
| Create a migration | ` + "`cd backend && make migrate-create name=create_something`" + ` |
<%- end%>
| Install frontend packages for your editor | ` + "`cd frontend && bun install`" + ` |
| Check the frontend | ` + "`cd frontend && <%if .Features.Frontend.Biome%>bun run check && <%end%>bun run typecheck<%if .Features.Frontend.Vitest%> && bun run test<%end%>`" + ` |
<%- if .Features.Frontend.Playwright%>
| Test the running stack in a browser | ` + "`cd frontend && bun run test:e2e`" + ` |
<%- end%>

The backend checks need Go 1.27.5 or later, ` + "`goimports`" + `, and ` + "`golangci-lint`" + `. The
frontend needs Bun and Node.js 26.<%if .Features.Frontend.Playwright%> Run ` + "`bunx playwright install chromium`" + ` once
before the browser tests.<%end%>

See [backend/README.md](backend/README.md) for the backend architecture,
and [frontend/AGENTS.md](frontend/AGENTS.md) for the frontend structure.

## Production

The prod profile builds minimal images and serves everything through nginx on
` + "`GATEWAY_PORT`" + `:

` + "```bash" + `
docker compose --profile prod<%if .Features.Backend.Mail%> --profile mailpit<%end%> up --build
` + "```" + `

Before you deploy, set these in the server's ` + "`.env`" + `:

- ` + "`PUBLIC_URL`" + `: the public ` + "`https://`" + ` origin.
<%- if .Features.Backend.Database%>
- ` + "`DATABASE_PASSWORD`" + `<%if .Features.Backend.Auth%>, ` + "`AUTH_JWT_ACCESS_SECRET`" + `, and ` + "`AUTH_JWT_REFRESH_SECRET`" + `<%end%>: new random values, for example from ` + "`openssl rand -hex 32`" + `.
<%- end%>
<%- if .Features.Backend.Mail%>
- ` + "`MAIL_*`" + `: your SMTP server.
<%- end%>

The gateway serves plain HTTP, so put a TLS proxy in front of it.
`

const rootAgentsTmpl = `# Repository guidelines

- ` + "`backend/`" + `: Go Clean Architecture API<%if .Features.HasQueue%>, queue worker<%end%><%if .Features.Backend.Scheduler%>, and scheduler<%end%>. Read
  [backend/AGENTS.md](backend/AGENTS.md) before changing it.
- ` + "`frontend/`" + `: TanStack Start app. Read
  [frontend/AGENTS.md](frontend/AGENTS.md) before changing it.
- ` + "`gateway/`" + `: nginx configuration for the prod profile.
- ` + "`docker-compose.yml`" + `: the ` + "`dev`" + ` and ` + "`prod`" + ` profiles.

[README.md](README.md) covers setup and commands. The more specific guide wins
when instructions differ.

## How the halves connect

The browser calls the Go API on ` + "`localhost:8080`" + ` through CORS in development.
In production nginx serves both halves from one origin.
<%- if .Features.Backend.Auth%> [Browser sessions](backend/docs/specs/identity-and-auth.md#browser-sessions)
defines the cookies, CSRF, and proxy rules.
<%- end%>

When you change an API response, update its TypeScript type in ` + "`frontend/src/`" + `
in the same commit. Nothing generates those types.

## Checks

- Backend changes: ` + "`make check`" + ` in ` + "`backend/`" + `.
- Frontend changes: <%if .Features.Frontend.Biome%>` + "`bun run check`" + `, <%end%>` + "`bun run typecheck`" + `<%if .Features.Frontend.Vitest%>, and ` + "`bun run test`" + `<%end%> in ` + "`frontend/`" + `.
<%- if .Features.Frontend.Playwright%>
- End-to-end changes: ` + "`bun run test:e2e`" + ` in ` + "`frontend/`" + ` with the stack running.
<%- end%>

## Commit workflow

- Use Conventional Commit subjects in the form ` + "`type(scope): summary`" + `.
- Split work into small checkpoints. Each one builds and passes its own checks.
- Commit each checkpoint as soon as its checks pass, without waiting to be asked,
  on the current branch. Ask before pushing or rewriting published history.
- Stage only the files or hunks of that checkpoint. Do not amend earlier
  checkpoints or bypass hooks with ` + "`--no-verify`" + `.

## Security

Never commit ` + "`.env`" + ` files or credentials. Add new settings to ` + "`.env.example`" + ` with
development placeholders.
`
