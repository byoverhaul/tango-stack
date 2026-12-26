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

	contract, err := renderTextTemplate("docs/fullstack-contract.md", fullstackContractTmpl, data)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "docs/fullstack-contract.md", content: contract})

	return files, nil
}

const dockerComposeTmpl = `name: <%.Name%>

volumes:
<%- if .Features.HasExternalDB%>
  db_data:
<%- end%>
<%- if .Features.HasSQLite%>
  sqlite_data:
<%- end%>
<%- if .Features.HasElasticsearch%>
  elasticsearch_data:
<%- end%>
  frontend_node_modules:
  go_build_cache:
  go_mod_cache:

x-backend-environment: &backend-environment
<%- if .Features.HasExternalDB%>
  DATABASE_HOST: db
<%- else%>
  DATABASE_NAME: /app/data/app.db
<%- end%>
<%- if .Features.HasRedisQueue%>
  REDIS_ADDRESS: redis:6379
<%- end%>
<%- if .Features.HasQueue%>
  QUEUE_DRIVER: ${QUEUE_DRIVER:-<%.Features.Backend.Queue%>}
<%- end%>
<%- if .Features.HasElasticsearch%>
  ELASTICSEARCH_URL: http://elasticsearch:9200
<%- end%>

x-backend-depends-on: &backend-depends-on
<%- if .Features.HasExternalDB%>
  db:
    condition: service_healthy
<%- end%>
  migrate:
    condition: service_completed_successfully
<%- if .Features.HasRedisQueue%>
  redis:
    condition: service_healthy
<%- end%>
<%- if .Features.HasElasticsearch%>
  elasticsearch:
    condition: service_healthy
<%- end%>

x-backend-dev: &backend-dev
  profiles: [dev]
  build:
    context: ./backend
    target: development
  env_file: .env
  environment:
    <<: *backend-environment
    AUTH_FRONTEND_URL: http://localhost:${FRONTEND_DEV_PORT:-3000}
  volumes:
    - ./backend:/app
<%- if .Features.HasSQLite%>
    - sqlite_data:/app/data
<%- end%>
    - go_build_cache:/root/.cache/go-build:nocopy
    - go_mod_cache:/go/pkg/mod:nocopy
  depends_on: *backend-depends-on

x-backend-prod: &backend-prod
  profiles: [prod]
  build:
    context: ./backend
    target: production
  env_file: .env
  environment:
    <<: *backend-environment
    APP_ENVIRONMENT: production
    LOGGING_FILE: /tmp/app.log
    AUTH_FRONTEND_URL: ${PUBLIC_URL:-http://localhost:8088}
<%- if .Features.HasSQLite%>
  volumes:
    - sqlite_data:/app/data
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
  depends_on: *backend-depends-on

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
<%- if .Features.HasMySQL%>

  migrate:
    profiles: [dev, prod]
    image: migrate/migrate:v4.20.1
    volumes:
      - ./backend/internal/adapter/mysql/migrations:/migrations:ro
    command:
      - -path=/migrations
      - -database=mysql://root:${DATABASE_PASSWORD:?DATABASE_PASSWORD must be set in .env}@tcp(db:3306)/db_name
      - up
    depends_on:
      db:
        condition: service_healthy

  db:
    image: mysql:9.7
    profiles: [dev, prod]
    restart: unless-stopped
    ports:
      - "127.0.0.1:${DB_HOST_PORT:-3306}:3306"
    environment:
      MYSQL_ROOT_PASSWORD: ${DATABASE_PASSWORD:?DATABASE_PASSWORD must be set in .env}
      MYSQL_DATABASE: db_name
    volumes:
      - db_data:/var/lib/mysql
    healthcheck:
      test: ["CMD-SHELL", "MYSQL_PWD=$$MYSQL_ROOT_PASSWORD mysqladmin ping -h 127.0.0.1 -u root"]
      interval: 5s
      timeout: 5s
      retries: 30
<%- else if .Features.HasPostgres%>

  migrate:
    profiles: [dev, prod]
    image: migrate/migrate:v4.20.1
    volumes:
      - ./backend/internal/adapter/postgres/migrations:/migrations:ro
    command:
      - -path=/migrations
      - -database=postgres://postgres:${DATABASE_PASSWORD:?DATABASE_PASSWORD must be set in .env}@db:5432/db_name?sslmode=disable
      - up
    depends_on:
      db:
        condition: service_healthy

  db:
    image: postgres:18-alpine
    profiles: [dev, prod]
    restart: unless-stopped
    ports:
      - "127.0.0.1:${DB_HOST_PORT:-5432}:5432"
    environment:
      POSTGRES_USER: postgres
      POSTGRES_PASSWORD: ${DATABASE_PASSWORD:?DATABASE_PASSWORD must be set in .env}
      POSTGRES_DB: db_name
    volumes:
      - db_data:/var/lib/postgresql
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres -d db_name"]
      interval: 5s
      timeout: 5s
      retries: 30
<%- else%>

  migrate:
    profiles: [dev, prod]
    build:
      context: ./backend
      target: development
    volumes:
      - sqlite_data:/app/data
    command: sh -c "mkdir -p /app/data && migrate -path=/app/internal/adapter/sqlite/migrations -database=sqlite:///app/data/app.db up && chmod -R 0777 /app/data"
<%- end%>

  mailpit:
    profiles: [dev, mailpit]
    image: axllent/mailpit:v1.35.0
    ports:
      - "127.0.0.1:${MAILPIT_UI_PORT:-8025}:8025"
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
<%- if .Features.HasElasticsearch%>

  elasticsearch:
    profiles: [dev, prod]
    image: docker.elastic.co/elasticsearch/elasticsearch:9.6.0
    restart: unless-stopped
    ports:
      - "127.0.0.1:${ELASTICSEARCH_HOST_PORT:-9200}:9200"
    environment:
      discovery.type: single-node
      xpack.security.enabled: "false"
      xpack.security.http.ssl.enabled: "false"
    volumes:
      - elasticsearch_data:/usr/share/elasticsearch/data
    healthcheck:
      test: ["CMD-SHELL", "curl -fsS 'http://localhost:9200/_cluster/health?wait_for_status=yellow&timeout=5s' >/dev/null"]
      interval: 5s
      timeout: 5s
      retries: 30
<%- end%>
`

const envExampleTmpl = `# Copy this file to .env. Never commit real credentials.
APP_ENVIRONMENT=development
<%- if .Features.HasExternalDB%>

DATABASE_PASSWORD=local-development-only
<%- end%>
AUTH_JWT_ACCESS_SECRET=local-development-access-secret-change-me
AUTH_JWT_REFRESH_SECRET=local-development-refresh-secret-change-me

# The first account verified with this address becomes the administrator.
AUTH_BOOTSTRAP_ADMIN_EMAIL=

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
<%- if .Features.HasElasticsearch%>

ELASTICSEARCH_URL=http://elasticsearch:9200
ELASTICSEARCH_USERNAME=
ELASTICSEARCH_PASSWORD=
<%- end%>

# Mail goes to Mailpit unless these point at a real SMTP server.
MAIL_HOST=mailpit
MAIL_PORT=1025
MAIL_USERNAME=
MAIL_PASSWORD=
MAIL_ENCRYPTION=none
MAIL_FROM_ADDRESS=hello@example.com

# Host ports for the dev profile. Change them when another project uses one.
FRONTEND_DEV_PORT=3000
BACKEND_DEV_PORT=8080
<%- if .Features.HasMySQL%>
DB_HOST_PORT=3306
<%- else if .Features.HasPostgres%>
DB_HOST_PORT=5432
<%- end%>
<%- if .Features.HasElasticsearch%>
ELASTICSEARCH_HOST_PORT=9200
<%- end%>
MAILPIT_UI_PORT=8025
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
          cache: true
      - run: if [ ! -f go.sum ]; then go mod tidy; fi
      - run: go vet ./...
      - run: go test -race ./...
      - uses: golangci/golangci-lint-action@v9
        with:
          version: ${{ env.GOLANGCI_LINT_VERSION }}
          working-directory: backend
      - run: go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
<%- if .Features.HasMySQL%>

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
      USER_TEST_MYSQL_DSN: root:test-password@tcp(localhost:3306)/db_name?parseTime=true
<%- if .Features.HasDatabaseQueue%>
      QUEUE_TEST_MYSQL_DSN: root:test-password@tcp(localhost:3306)/db_name?parseTime=true
<%- end%>
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: ${{ env.GO_VERSION }}
          cache: true
      - run: if [ ! -f go.sum ]; then go mod tidy; fi
      - run: go install -tags mysql github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1
      - run: migrate -database 'mysql://root:test-password@tcp(localhost:3306)/db_name' -path internal/adapter/mysql/migrations up
      - run: go test ./internal/adapter/mysql/identity -run UserSecurity -count=1
<%- if .Features.HasDatabaseQueue%>
      - run: go test ./internal/adapter/queue -run DatabaseQueue -count=1
<%- end%>
<%- else if and .Features.HasPostgres .Features.HasDatabaseQueue%>

  backend-integration:
    runs-on: ubuntu-latest
    defaults:
      run:
        working-directory: backend
    services:
      postgres:
        image: postgres:18-alpine
        env:
          POSTGRES_USER: postgres
          POSTGRES_PASSWORD: test-password
          POSTGRES_DB: db_name
        ports:
          - 5432:5432
        options: >-
          --health-cmd "pg_isready -U postgres -d db_name"
          --health-interval 5s --health-timeout 5s --health-retries 30
    env:
      QUEUE_TEST_POSTGRES_DSN: host=localhost port=5432 user=postgres password=test-password dbname=db_name sslmode=disable
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: ${{ env.GO_VERSION }}
          cache: true
      - run: if [ ! -f go.sum ]; then go mod tidy; fi
      - run: go install -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1
      - run: migrate -database 'postgres://postgres:test-password@localhost:5432/db_name?sslmode=disable' -path internal/adapter/postgres/migrations up
      - run: go test ./internal/adapter/queue -run PostgresDatabaseQueue -count=1
<%- end%>
<%- if .Features.HasElasticsearch%>

  backend-search-integration:
    runs-on: ubuntu-latest
    defaults:
      run:
        working-directory: backend
    services:
      elasticsearch:
        image: docker.elastic.co/elasticsearch/elasticsearch:9.6.0
        env:
          discovery.type: single-node
          xpack.security.enabled: "false"
          xpack.security.http.ssl.enabled: "false"
        ports:
          - 9200:9200
        options: >-
          --health-cmd "curl -fsS 'http://localhost:9200/_cluster/health?wait_for_status=yellow&timeout=5s' >/dev/null"
          --health-interval 5s --health-timeout 5s --health-retries 30
    env:
      ELASTICSEARCH_TEST_URL: http://localhost:9200
    steps:
      - uses: actions/checkout@v7
      - uses: actions/setup-go@v7
        with:
          go-version: ${{ env.GO_VERSION }}
          cache: true
      - run: if [ ! -f go.sum ]; then go mod tidy; fi
      - run: go test ./internal/adapter/elasticsearch -run Integration -count=1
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
          echo "AUTH_JWT_ACCESS_SECRET=$(openssl rand -hex 32)" >> .env
          echo "AUTH_JWT_REFRESH_SECRET=$(openssl rand -hex 32)" >> .env
      - run: docker compose --profile prod --profile mailpit up --build --detach --wait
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

A TanStack Start frontend and a Go Clean Architecture API generated with
` + "`go-craft`" + ` (HTTP: ` + "`<%.Features.Backend.Framework%>`" + `, database: ` + "`<%.Features.Backend.Database%>`" + `, queue: ` + "`<%.Features.Backend.Queue%>`" + `<%if .Features.HasElasticsearch%>, search: ` + "`<%.Features.Backend.Search%>`" + `<%end%>).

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
| Mailpit (development mail) | <http://localhost:8025> |
<%- if .Features.HasElasticsearch%>
| Elasticsearch | <http://localhost:9200> |
<%- end%>

Both halves reload when you edit them, and migrations run on startup. If a port
is taken, change it in ` + "`.env`" + `.
<%- if .Features.Backend.Auth%>

Create an account in the frontend, then open the verification link in Mailpit.
To make yourself an administrator, set ` + "`AUTH_BOOTSTRAP_ADMIN_EMAIL`" + ` in ` + "`.env`" + `
before you verify that address.
<%- end%>

## Develop

| Task | Command |
| --- | --- |
| Check the backend | ` + "`cd backend && make check`" + ` |
| Create a migration | ` + "`cd backend && make migrate-create name=create_something`" + ` |
| Install frontend packages for your editor | ` + "`cd frontend && bun install`" + ` |
| Check the frontend | ` + "`cd frontend && <%if .Features.Frontend.Biome%>bun run check && <%end%>bun run typecheck<%if .Features.Frontend.Vitest%> && bun run test<%end%>`" + ` |
<%- if .Features.Frontend.Playwright%>
| Test the running stack in a browser | ` + "`cd frontend && bun run test:e2e`" + ` |
<%- end%>

The backend checks need Go 1.27.5 or later, ` + "`goimports`" + `, and ` + "`golangci-lint`" + `. The
frontend needs Bun and Node.js 26.<%if .Features.Frontend.Playwright%> Run ` + "`bunx playwright install chromium`" + ` once
before the browser tests.<%end%>

See [backend/README.md](backend/README.md) and
[backend/docs/ARCHITECTURE.md](backend/docs/ARCHITECTURE.md) for the backend
architecture, [docs/fullstack-contract.md](docs/fullstack-contract.md) for how
the halves connect, and [frontend/AGENTS.md](frontend/AGENTS.md) for the
frontend structure.

## Production

The prod profile builds minimal images and serves everything through nginx on
` + "`GATEWAY_PORT`" + `:

` + "```bash" + `
docker compose --profile prod --profile mailpit up --build
` + "```" + `

Before you deploy, set these in the server's ` + "`.env`" + `:

- ` + "`PUBLIC_URL`" + `: the public ` + "`https://`" + ` origin.
- <%if .Features.HasExternalDB%>` + "`DATABASE_PASSWORD`" + `, <%end%>` + "`AUTH_JWT_ACCESS_SECRET`" + `, and ` + "`AUTH_JWT_REFRESH_SECRET`" + `: new random values, for example from ` + "`openssl rand -hex 32`" + `.
- ` + "`MAIL_*`" + `: your SMTP server.

The gateway serves plain HTTP, so put a TLS proxy in front of it.
`

const rootAgentsTmpl = `# Repository guidelines

- ` + "`backend/`" + `: Go Clean Architecture API generated by ` + "`go-craft`" + ` (` + "`<%.Features.Backend.Framework%>`" + `, ` + "`<%.Features.Backend.Database%>`" + `<%if .Features.HasQueue%>, queue:` + "`<%.Features.Backend.Queue%>`" + `<%end%><%if .Features.HasElasticsearch%>, search:` + "`<%.Features.Backend.Search%>`" + `<%end%><%if .Features.Backend.Scheduler%>, scheduler<%end%>). Read [backend/AGENTS.md](backend/AGENTS.md) and [backend/docs/ARCHITECTURE.md](backend/docs/ARCHITECTURE.md) before changing it.
- ` + "`frontend/`" + `: TanStack Start app. Read [frontend/AGENTS.md](frontend/AGENTS.md) before changing it.
- ` + "`gateway/`" + `: nginx configuration for the prod profile.
- ` + "`docker-compose.yml`" + `: the ` + "`dev`" + ` and ` + "`prod`" + ` profiles.
- ` + "`docs/fullstack-contract.md`" + `: browser session, CSRF, CORS, and gateway contract between frontend and backend.

[README.md](README.md) covers setup and commands. The more specific guide wins
when instructions differ.

## How the halves connect

The browser calls the Go API on ` + "`localhost:8080`" + ` through CORS in development.
In production nginx serves both halves from one origin. See
[docs/fullstack-contract.md](docs/fullstack-contract.md) and
[backend/docs/specs/identity-and-auth.md](backend/docs/specs/identity-and-auth.md)
for cookie, CSRF, CORS, and verification link rules.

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

const fullstackContractTmpl = `# Fullstack Contract

How ` + "`frontend/`" + `, ` + "`gateway/`" + `, and ` + "`backend/`" + ` interact across development and
production.

## Origins and routing

- **Development (` + "`docker compose --profile dev`" + `):**
  - Frontend runs on ` + "`http://localhost:3000`" + ` (` + "`FRONTEND_DEV_PORT`" + `).
  - Backend runs on ` + "`http://localhost:8080`" + ` (` + "`BACKEND_DEV_PORT`" + `).
  - The browser calls the API cross-origin with ` + "`credentials: 'include'`" + `; the
    backend allows only ` + "`AUTH_FRONTEND_URL`" + `.
- **Production (` + "`docker compose --profile prod`" + `):**
  - ` + "`gateway/`" + ` (nginx) serves both halves on one origin (` + "`GATEWAY_PORT`" + `).
  - ` + "`/api/*`" + ` proxies to ` + "`server-prod:8080`" + `.
  - ` + "`/assets/*`" + ` and ` + "`/*`" + ` proxy to ` + "`frontend-prod:3000`" + `.
  - ` + "`/healthz`" + ` checks the gateway; ` + "`/health/live`" + `, ` + "`/health/ready`" + `, and
    ` + "`/api/health`" + ` check the Go API.

## Browser sessions and CSRF

The Go API uses cookie-based authentication (` + "`auth_transport: cookie`" + ` in
` + "`backend/.go-craft.json`" + `):

| Cookie | Path | ` + "`HttpOnly`" + ` | Purpose |
| --- | --- | --- | --- |
| ` + "`<%.Name%>_access`" + ` | ` + "`/`" + ` | yes | Short-lived access JWT |
| ` + "`<%.Name%>_refresh`" + ` | ` + "`/api/auth`" + ` | yes | Single-use rotating refresh JWT |
| ` + "`<%.Name%>_csrf`" + ` | ` + "`/`" + ` | no | Mirrored by ` + "`frontend/src/lib/api.ts`" + ` into ` + "`X-CSRF-Token`" + ` |

- Unsafe requests (` + "`POST`" + `, ` + "`PUT`" + `, ` + "`PATCH`" + `, ` + "`DELETE`" + `) to
  ` + "`/api/auth/refresh`" + `, ` + "`/api/auth/logout`" + `, and protected routes require
  ` + "`X-CSRF-Token`" + ` equal to ` + "`<%.Name%>_csrf`" + `.
- Verification emails link to ` + "`<AUTH_FRONTEND_URL>/verify-email#token=<token>`" + `
  so tokens stay in the URL fragment and never enter HTTP access logs or
  ` + "`Referer`" + ` headers.

See [backend/docs/specs/identity-and-auth.md](../backend/docs/specs/identity-and-auth.md)
for the complete backend identity and session invalidation rules.
`
