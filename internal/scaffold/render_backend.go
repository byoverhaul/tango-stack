package scaffold

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

func renderBackendFiles(data renderData) ([]renderedFile, error) {
	f := data.Features
	var files []renderedFile

	goMod, err := buildBackendGoMod(data.Module, f)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "backend/go.mod", content: goMod})

	goSum, err := buildBackendGoSum(f)
	if err != nil {
		return nil, err
	}

	files = append(files, renderedFile{path: "backend/go.sum", content: goSum})

	type tmplSpec struct {
		path string
		tmpl string
		when bool
	}

	specs := []tmplSpec{
		{"backend/configs/config.yaml", backendConfigYAMLTmpl, true},
		{"backend/Makefile", backendMakefileTmpl, true},
		{"backend/Dockerfile", backendDockerfileTmpl, true},
		{"backend/cmd/app/main.go", backendMainGoTmpl, true},
		{"backend/cmd/app/serve.go", backendServeGoTmpl, true},
		{"backend/cmd/app/server.go", backendServerGoTmpl, true},
		{"backend/cmd/app/worker.go", backendWorkerGoTmpl, f.HasQueue()},
		{"backend/cmd/app/queue.go", backendQueueGoTmpl, f.HasQueue()},
		{"backend/cmd/app/scheduler.go", backendSchedulerGoTmpl, f.Backend.Scheduler},
		{"backend/cmd/app/schedule.go", backendScheduleGoTmpl, f.Backend.Scheduler},
		{"backend/cmd/app/all.go", backendAllGoTmpl, f.HasQueue() || f.Backend.Scheduler},
		{"backend/internal/bootstrap/bootstrap.go", backendBootstrapGoTmpl, f.HasQueue() || f.Backend.Scheduler},
		{"backend/internal/bootstrap/server.go", backendBootstrapServerGoTmpl, f.Backend.Auth},
		{"backend/internal/config/config.go", backendConfigGoTmpl, true},
		{"backend/internal/config/config_test.go", backendConfigTestGoTmpl, true},
		{"backend/internal/adapter/http/middleware/cors_middleware.go", backendCORSMiddlewareGoTmpl, true},
		{"backend/internal/adapter/http/router/router.go", backendRouterGoTmpl, true},
		{"backend/internal/adapter/http/router/router_test.go", backendRouterTestGoTmpl, true},
		{"backend/internal/adapter/jobs/jobs.go", backendJobsGoTmpl, f.HasQueue()},
		{"backend/internal/adapter/jobs/handlers.go", backendJobsHandlersGoTmpl, f.HasQueue()},
		{"backend/internal/adapter/jobs/handlers_test.go", backendJobsHandlersTestGoTmpl, f.HasQueue()},
		{"backend/internal/adapter/jobs/verification_notifier.go", backendVerificationNotifierGoTmpl, f.Backend.Auth},
		{"backend/internal/adapter/jobs/verification_notifier_test.go", backendVerificationNotifierTestGoTmpl, f.Backend.Auth},
		{"backend/internal/adapter/jobs/welcome_notifier.go", backendWelcomeNotifierGoTmpl, f.Backend.Auth},
		{"backend/internal/adapter/jobs/welcome_notifier_test.go", backendWelcomeNotifierTestGoTmpl, f.Backend.Auth},
	}

	for _, spec := range specs {
		if !spec.when {
			continue
		}

		content, err := renderTextTemplate(spec.path, spec.tmpl, data)
		if err != nil {
			return nil, err
		}

		files = append(files, renderedFile{path: spec.path, content: content})
	}

	if f.Backend.Database && !f.HasMigrations() {
		files = append(files, renderedFile{
			path:    "backend/internal/adapter/mysql/migrations/.gitkeep",
			content: "",
		})
	}

	return files, nil
}

func buildBackendGoMod(modulePath string, f Features) (string, error) {
	direct := []string{
		"github.com/google/uuid v1.6.0",
		"github.com/joho/godotenv v1.5.1",
		"github.com/spf13/cobra v1.10.2",
		"github.com/spf13/viper v1.21.0",
	}

	indirect := []string{
		"github.com/fsnotify/fsnotify v1.10.1 // indirect",
		"github.com/go-viper/mapstructure/v2 v2.5.0 // indirect",
		"github.com/inconshreveable/mousetrap v1.1.0 // indirect",
		"github.com/pelletier/go-toml/v2 v2.3.1 // indirect",
		"github.com/sagikazarmark/locafero v0.12.0 // indirect",
		"github.com/spf13/afero v1.15.0 // indirect",
		"github.com/spf13/cast v1.10.0 // indirect",
		"github.com/spf13/pflag v1.0.10 // indirect",
		"github.com/subosito/gotenv v1.6.0 // indirect",
		"go.yaml.in/yaml/v3 v3.0.4 // indirect",
		"golang.org/x/sys v0.50.0 // indirect",
	}

	if f.Backend.Database {
		direct = append(direct, "github.com/go-sql-driver/mysql v1.10.0")
		indirect = append(indirect, "filippo.io/edwards25519 v1.2.0 // indirect")
	}

	if f.HasRedisQueue() {
		direct = append(direct, "github.com/hibiken/asynq v0.26.0")
		indirect = append(indirect,
			"github.com/cespare/xxhash/v2 v2.3.0 // indirect",
			"github.com/redis/go-redis/v9 v9.20.1 // indirect",
			"go.uber.org/atomic v1.11.0 // indirect",
			"golang.org/x/time v0.15.0 // indirect",
			"google.golang.org/protobuf v1.36.11 // indirect",
		)
	}

	if f.Backend.Scheduler {
		direct = append(direct, "github.com/robfig/cron/v3 v3.0.1")
	}

	if f.Backend.Mail {
		direct = append(direct, "github.com/wneessen/go-mail v0.7.3")
	}

	if f.Backend.Auth {
		direct = append(direct,
			"golang.org/x/crypto v0.60.0",
			"golang.org/x/text v0.44.0",
		)
	} else {
		indirect = append(indirect, "golang.org/x/text v0.44.0 // indirect")
	}

	slices.Sort(direct)
	slices.Sort(indirect)

	var b strings.Builder
	fmt.Fprintf(&b, "module %s\n\ngo 1.27.5\n\nrequire (\n", modulePath)

	for _, dep := range direct {
		fmt.Fprintf(&b, "\t%s\n", dep)
	}

	b.WriteString(")\n\nrequire (\n")

	for _, dep := range indirect {
		fmt.Fprintf(&b, "\t%s\n", dep)
	}

	b.WriteString(")\n")

	return b.String(), nil
}

// buildBackendGoSum filters the embedded backend go.sum to include only modules
// reachable by the selected backend features so `go mod tidy -diff` is clean.
func buildBackendGoSum(f Features) (string, error) {
	raw, err := templateFS.ReadFile(templateRoot + "/backend/go.sum")
	if err != nil {
		return "", err
	}

	allowed := map[string]bool{
		"github.com/cpuguy83/go-md2man/v2": true,
		"github.com/davecgh/go-spew":       true,
		"github.com/frankban/quicktest":    true,
		"github.com/fsnotify/fsnotify":     true,
		"github.com/go-viper/mapstructure/v2": true,
		"github.com/google/uuid":              true,
		"github.com/inconshreveable/mousetrap": true,
		"github.com/joho/godotenv":            true,
		"github.com/kr/pretty":                true,
		"github.com/kr/text":                  true,
		"github.com/pelletier/go-toml/v2":     true,
		"github.com/pmezard/go-difflib":       true,
		"github.com/rogpeppe/go-internal":     true,
		"github.com/russross/blackfriday/v2":  true,
		"github.com/sagikazarmark/locafero":   true,
		"github.com/spf13/afero":              true,
		"github.com/spf13/cast":               true,
		"github.com/spf13/cobra":              true,
		"github.com/spf13/pflag":              true,
		"github.com/spf13/viper":              true,
		"github.com/stretchr/testify":         true,
		"github.com/subosito/gotenv":          true,
		"go.yaml.in/yaml/v3":                  true,
		"golang.org/x/sys":                    true,
		"golang.org/x/text":                   true,
		"gopkg.in/yaml.v3":                    true,
	}

	if f.Backend.Database {
		allowed["filippo.io/edwards25519"] = true
		allowed["github.com/go-sql-driver/mysql"] = true
	}

	if f.HasRedisQueue() {
		allowed["github.com/bsm/ginkgo/v2"] = true
		allowed["github.com/bsm/gomega"] = true
		allowed["github.com/cespare/xxhash/v2"] = true
		allowed["github.com/google/go-cmp"] = true
		allowed["github.com/hibiken/asynq"] = true
		allowed["github.com/klauspost/cpuid/v2"] = true
		allowed["github.com/redis/go-redis/v9"] = true
		allowed["github.com/zeebo/xxh3"] = true
		allowed["go.uber.org/atomic"] = true
		allowed["go.uber.org/goleak"] = true
		allowed["golang.org/x/time"] = true
		allowed["google.golang.org/protobuf"] = true
	}

	if f.Backend.Scheduler {
		allowed["github.com/robfig/cron/v3"] = true
	}

	if f.Backend.Mail {
		allowed["github.com/wneessen/go-mail"] = true
	}

	if f.Backend.Auth {
		allowed["golang.org/x/crypto"] = true
	}

	kept := []string{
		"gopkg.in/check.v1 v0.0.0-20161208181325-20d25e280405 h1:yhCVgyC4o1eVCa2tZl7eS0r+SDo693bJlVdllGtEeKM=",
		"gopkg.in/check.v1 v0.0.0-20161208181325-20d25e280405/go.mod h1:Co6ibVJAznAaIkqp8huTwlJQCZ016jof/cbN4VW5Yz0=",
	}

	if !f.HasRedisQueue() {
		kept = append(kept,
			"github.com/google/go-cmp v0.6.0 h1:ofyhxvXcZhMsU5ulbFiLKl/XBFqE1GSq7atu8tAmTRI=",
			"github.com/google/go-cmp v0.6.0/go.mod h1:17dUlkBOakJ0+DkrSSNjCkIjxS6bF9zb3elmeNGIjoY=",
		)
	}

	for line := range strings.Lines(string(raw)) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		modPath, _, _ := strings.Cut(trimmed, " ")
		if allowed[modPath] {
			kept = append(kept, trimmed)
		}
	}

	slices.SortFunc(kept, compareGoSumLines)

	return strings.Join(kept, "\n") + "\n", nil
}

func compareGoSumLines(a, b string) int {
	modA, restA, _ := strings.Cut(a, " ")
	modB, restB, _ := strings.Cut(b, " ")

	if c := strings.Compare(modA, modB); c != 0 {
		return c
	}

	verA, _, _ := strings.Cut(restA, " ")
	verB, _, _ := strings.Cut(restB, " ")

	baseA, goModA := strings.CutSuffix(verA, "/go.mod")
	baseB, goModB := strings.CutSuffix(verB, "/go.mod")

	if c := semver.Compare(baseA, baseB); c != 0 {
		return c
	}

	if goModA != goModB {
		if goModA {
			return 1
		}

		return -1
	}

	return strings.Compare(a, b)
}

const backendConfigYAMLTmpl = `app:
  port: 8080
  environment: development
  trusted_proxy_ranges: ""
<%- if not .Features.Backend.Auth%>
  frontend_url: ""
<%- end%>
<%- if .Features.Backend.Database%>

database:
  host: db
  port: 3306
  user: app
  password: ""
  name: db_name
  tls: ""
  max_open_conns: 20
  max_idle_conns: 20
  conn_max_lifetime: 5m
  conn_max_idle_time: 1m
<%- end%>
<%- if .Features.Backend.Auth%>

auth:
  jwt_access_secret: ""
  jwt_refresh_secret: ""
  access_ttl_minutes: 15
  refresh_ttl_hours: 168
  issuer: <%.Name%>
  audience: <%.Name%>-api
  verification_ttl_hours: 24
  bootstrap_admin_email: ""
  frontend_url: ""
  cookie_secure: false
<%- end%>
<%- if .Features.HasRedisQueue%>

redis:
  address: redis:6379
  password: ""
  db: 0
  tls: false
<%- end%>
<%- if .Features.HasQueue%>

queue:
  driver: <%.Features.Backend.Queue%>
  concurrency: 10
  shutdown_seconds: 30
  queues:
    default: 3
<%- if .Features.Backend.Mail%>
    mail: 2
<%- end%>
<%- if .Features.Backend.Scheduler%>
    maintenance: 1
<%- end%>
<%- if .Features.HasDatabaseQueue%>
  database:
    poll_interval_milliseconds: 500
    reservation_seconds: 60
<%- end%>
<%- end%>
<%- if .Features.Backend.Scheduler%>

scheduler:
  timezone: UTC
<%- end%>
<%- if .Features.Backend.Mail%>

mail:
  host: mailpit
  port: 1025
  username: ""
  password: ""
  encryption: none
  from_address: hello@example.com
  from_name: <%.Title%>
<%- end%>

logging:
  level: info
  file: ""
  max_size_mb: 50
  max_backups: 5
  max_age_days: 7
`

const backendMakefileTmpl = `-include ../.env
export
<%- if .Features.Backend.Database%>

DATABASE_USER ?= app
DATABASE_NAME ?= db_name
export MYSQL_URL ?= mysql://$(DATABASE_USER):$(DATABASE_PASSWORD)@tcp(db:3306)/$(DATABASE_NAME)

MIGRATIONS := internal/adapter/mysql/migrations
<%- end%>

.PHONY: build run-server<%if .Features.HasQueue%> run-worker<%end%><%if .Features.Backend.Scheduler%> run-scheduler<%end%><%if or .Features.HasQueue .Features.Backend.Scheduler%> run-all<%end%><%if .Features.HasQueue%> queue<%end%><%if .Features.Backend.Scheduler%> schedule<%end%><%if .Features.Backend.Database%> migrate-create migrate<%end%> \
	fmt fmt-check vet lint test test-race<%if .Features.HasMigrations%> test-integration<%end%> vuln check

build:
	go build ./cmd/app

run-server:
	go run ./cmd/app serve
<%- if .Features.HasQueue%>

run-worker:
	go run ./cmd/app worker
<%- end%>
<%- if .Features.Backend.Scheduler%>

run-scheduler:
	go run ./cmd/app scheduler
<%- end%>
<%- if or .Features.HasQueue .Features.Backend.Scheduler%>

run-all:
	go run ./cmd/app all
<%- end%>
<%- if .Features.HasQueue%>

queue:
	go run ./cmd/app queue $(args)
<%- end%>
<%- if .Features.Backend.Scheduler%>

schedule:
	go run ./cmd/app schedule $(args)
<%- end%>
<%- if .Features.Backend.Database%>

migrate-create:
	docker compose exec --user "$$(id -u):$$(id -g)" server-dev migrate create -ext sql -dir $(MIGRATIONS) -seq $(name)

migrate:
	docker compose exec server-dev migrate -database '$(MYSQL_URL)' -path $(MIGRATIONS) $(args)
<%- end%>

fmt:
	goimports -w .
	gofmt -w .

fmt-check:
	test -z "$$(gofmt -l .)"
	test -z "$$(goimports -l .)"

vet:
	go vet ./...

lint:
	golangci-lint run

test:
	go test ./...

test-race:
	go test -race ./...
<%- if .Features.HasMigrations%>

test-integration:
<%- if .Features.HasDatabaseQueue%>
	QUEUE_TEST_MYSQL_DSN="$${QUEUE_TEST_MYSQL_DSN}" go test ./internal/adapter/queue -run DatabaseQueue
<%- end%>
<%- if .Features.Backend.Auth%>
	USER_TEST_MYSQL_DSN="$${USER_TEST_MYSQL_DSN}" go test ./internal/adapter/mysql/identity -run UserSecurity
<%- end%>
<%- end%>

vuln:
	govulncheck ./...

check: fmt-check vet lint test test-race
`

const backendDockerfileTmpl = `FROM golang:1.27.5-alpine3.25 AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN mkdir -p /out && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/app

FROM build AS development
RUN go install github.com/air-verse/air@v1.67.5<%if .Features.Backend.Database%> && \
    go install -tags mysql github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1<%end%>
WORKDIR /app
COPY . .
CMD ["air", "-c", ".air.toml"]

FROM alpine:3.25 AS production
ENV APP_ENVIRONMENT=production
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S app && adduser -S -G app app && \
    mkdir -p /app && chown app:app /app
WORKDIR /app
COPY --from=build /out/ /usr/local/bin/
COPY --chown=app:app configs ./configs
USER app
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -q -O /dev/null http://127.0.0.1:8080/health/live || exit 1
CMD ["app", "serve"]
`

const backendMainGoTmpl = `package main

import (
	"os"

	"github.com/spf13/cobra"
)

func main() {
	if err := newRootCommand().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:          "app",
		Short:        "Run and operate the application in any of its roles",
		SilenceUsage: true,
	}
	root.AddCommand(
		serveCommand(),
<%- if .Features.HasQueue%>
		workerCommand(),
<%- end%>
<%- if .Features.Backend.Scheduler%>
		schedulerCommand(),
<%- end%>
<%- if or .Features.HasQueue .Features.Backend.Scheduler%>
		allCommand(),
<%- end%>
<%- if .Features.HasQueue%>
		queueCommand(),
<%- end%>
<%- if .Features.Backend.Scheduler%>
		scheduleCommand(),
<%- end%>
	)

	return root
}
`

const backendServeGoTmpl = `package main

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

<%- if .Features.Backend.Database%>
	"<%.Module%>/internal/adapter/database"
<%- end%>
	"<%.Module%>/internal/adapter/logging"
<%- if and .Features.Backend.Auth .Features.HasQueue%>
	"<%.Module%>/internal/bootstrap"
<%- end%>
	"<%.Module%>/internal/config"
)

func serveCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP API server",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			logger, err := logging.New(cfg.Logging)
			if err != nil {
				return fmt.Errorf("create logger: %w", err)
			}

			defer func() { _ = logger.Close() }()
<%- if .Features.Backend.Database%>

			db, err := database.Open(ctx, cfg.Database, logger.Logger)
			if err != nil {
				logger.ErrorContext(ctx, "connect to database failed", "error", err)
				return fmt.Errorf("connect to database: %w", err)
			}

			defer func() { _ = database.Close(db) }()
<%- end%>
<%- if and .Features.Backend.Auth .Features.HasQueue%>

			dispatcher, err := bootstrap.Dispatcher(cfg<%if .Features.HasDatabaseQueue%>, db<%end%>)
			if err != nil {
				logger.ErrorContext(ctx, "build queue dispatcher failed", "error", err)
				return fmt.Errorf("build queue dispatcher: %w", err)
			}

			if closer, ok := dispatcher.(interface{ Close() error }); ok {
				defer func() { _ = closer.Close() }()
			}
<%- end%>

			return runServer(ctx, cfg, logger<%if .Features.Backend.Database%>, db<%end%><%if and .Features.Backend.Auth .Features.HasQueue%>, dispatcher<%end%>)
		},
	}
}
`

const backendServerGoTmpl = `package main

import (
	"context"
<%- if .Features.Backend.Database%>
	"database/sql"
<%- end%>
	"errors"
	"fmt"
	"net/http"
	"time"

<%if .Features.Backend.Auth%>
	"<%.Module%>/internal/adapter/http/handler"
<%- end%>
	"<%.Module%>/internal/adapter/http/router"
	"<%.Module%>/internal/adapter/logging"
<%- if .Features.Backend.Auth%>
	"<%.Module%>/internal/bootstrap"
<%- end%>
	"<%.Module%>/internal/config"
<%- if and .Features.Backend.Auth .Features.HasQueue%>
	"<%.Module%>/internal/queue"
<%- end%>
)

func runServer(ctx context.Context, cfg *config.Config, logger *logging.Logger<%if .Features.Backend.Database%>, db *sql.DB<%end%><%if and .Features.Backend.Auth .Features.HasQueue%>, dispatcher queue.Dispatcher<%end%>) error {
<%- if .Features.Backend.Auth%>
	services, err := bootstrap.WireHTTPServices(cfg, db, logger.Logger<%if .Features.HasQueue%>, dispatcher<%end%>)
	if err != nil {
		return err
	}

	httpHandler := router.New(router.Dependencies{
		Users:          services.Users,
		Auth:           services.Auth,
		Tokens:         services.Tokens,
		Logger:         logger.Logger,
		Readiness:      db.PingContext,
		Cookies:        handler.CookieConfig{Secure: cfg.Auth.CookieSecure},
		FrontendURL:    cfg.Auth.FrontendURL,
		TrustedProxies: cfg.App.TrustedProxies,
	})
<%- else%>
	httpHandler := router.New(router.Dependencies{
		Logger:         logger.Logger,
<%- if .Features.Backend.Database%>
		Readiness:      db.PingContext,
<%- end%>
		FrontendURL:    cfg.App.FrontendURL,
		TrustedProxies: cfg.App.TrustedProxies,
	})
<%- end%>

	server := &http.Server{
		Addr:              ":" + cfg.App.Port,
		Handler:           httpHandler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownDone := make(chan struct{})

	go func() {
		defer close(shutdownDone)

		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if shutdownErr := server.Shutdown(shutdownCtx); shutdownErr != nil {
			logger.Error("graceful server shutdown failed", "error", shutdownErr)
		}
	}()

	logger.Info("server running", "port", cfg.App.Port)

	err <%if .Features.Backend.Auth%>=<%else%>:=<%end%> server.ListenAndServe()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen: %w", err)
	}

	if ctx.Err() != nil {
		<-shutdownDone
	}

	return nil
}
`

const backendWorkerGoTmpl = `package main

import (
	"context"
<%- if or .Features.Backend.Auth .Features.HasDatabaseQueue%>
	"database/sql"
<%- end%>
	"fmt"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

<%- if or .Features.Backend.Auth .Features.HasDatabaseQueue%>
	"<%.Module%>/internal/adapter/database"
<%- end%>
	"<%.Module%>/internal/adapter/logging"
	"<%.Module%>/internal/bootstrap"
	"<%.Module%>/internal/config"
)

func workerCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "worker",
		Short: "Run the queue worker",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			logger, err := logging.New(cfg.Logging)
			if err != nil {
				return fmt.Errorf("create logger: %w", err)
			}

			defer func() { _ = logger.Close() }()
<%- if or .Features.Backend.Auth .Features.HasDatabaseQueue%>

			db, err := database.Open(ctx, cfg.Database, logger.Logger)
			if err != nil {
				logger.ErrorContext(ctx, "connect to database failed", "error", err)
				return fmt.Errorf("connect to database: %w", err)
			}

			defer func() { _ = database.Close(db) }()
<%- end%>

			return runWorker(ctx, cfg, logger<%if or .Features.Backend.Auth .Features.HasDatabaseQueue%>, db<%end%>)
		},
	}
}

func runWorker(ctx context.Context, cfg *config.Config, logger *logging.Logger<%if or .Features.Backend.Auth .Features.HasDatabaseQueue%>, db *sql.DB<%end%>) error {
	worker, err := bootstrap.Worker(cfg<%if or .Features.Backend.Auth .Features.HasDatabaseQueue%>, db<%end%>, logger.Logger)
	if err != nil {
		logger.ErrorContext(ctx, "build worker failed", "error", err)
		return fmt.Errorf("build worker: %w", err)
	}

	logger.Info("worker running", "driver", cfg.Queue.Driver, "queues", cfg.Queue.Queues)

	if err := worker.Run(ctx); err != nil {
		return fmt.Errorf("run worker: %w", err)
	}

	logger.Info("worker stopped")

	return nil
}
`

const backendQueueGoTmpl = `package main

import (
<%- if .Features.HasDatabaseQueue%>
	"context"
	"database/sql"
<%- end%>
	"fmt"
<%- if .Features.HasDatabaseQueue%>
	"log/slog"
<%- end%>

	"github.com/spf13/cobra"

<%- if .Features.HasDatabaseQueue%>
	"<%.Module%>/internal/adapter/database"
<%- end%>
	"<%.Module%>/internal/adapter/jobs"
	"<%.Module%>/internal/bootstrap"
	"<%.Module%>/internal/config"
	"<%.Module%>/internal/queue"
)

func queueCommand() *cobra.Command {
	return queueCommandWithInspector(newInspector)
}

type inspectorFactory func() (queue.Inspector, error)

func queueCommandWithInspector(factory inspectorFactory) *cobra.Command {
	root := &cobra.Command{Use: "queue", Short: "Inspect and operate application queues", SilenceUsage: true}
	root.AddCommand(statusCommand(factory), failedCommand(factory), retryCommand(factory), deleteCommand(factory), dispatchDemoCommand())

	return root
}

func statusCommand(factory inspectorFactory) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show queue statistics",
		RunE: func(cmd *cobra.Command, _ []string) error {
			inspector, err := factory()
			if err != nil {
				return err
			}
			defer func() { _ = inspector.Close() }()

			queues, err := inspector.Queues(cmd.Context())
			if err != nil {
				return err
			}

			if _, err := fmt.Fprintln(cmd.OutOrStdout(), "QUEUE\tPENDING\tACTIVE\tSCHEDULED\tRETRY\tFAILED\tPROCESSED"); err != nil {
				return err
			}

			for _, name := range queues {
				info, err := inspector.Stats(cmd.Context(), name)
				if err != nil {
					return err
				}

				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%d\t%d\t%d\t%d\t%d\t%d\n",
					name, info.Pending, info.Active, info.Scheduled, info.Retry, info.Failed, info.Processed); err != nil {
					return err
				}
			}

			return nil
		},
	}
}

func failedCommand(factory inspectorFactory) *cobra.Command {
	return &cobra.Command{
		Use:   "failed",
		Short: "List archived jobs",
		RunE: func(cmd *cobra.Command, _ []string) error {
			inspector, err := factory()
			if err != nil {
				return err
			}
			defer func() { _ = inspector.Close() }()

			queues, err := inspector.Queues(cmd.Context())
			if err != nil {
				return err
			}

			if _, err := fmt.Fprintln(cmd.OutOrStdout(), "ID\tQUEUE\tTYPE\tRETRIES\tFAILED AT\tERROR"); err != nil {
				return err
			}

			for _, name := range queues {
				tasks, err := inspector.Failed(cmd.Context(), name, 100)
				if err != nil {
					return err
				}

				for _, task := range tasks {
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%d/%d\t%s\t%s\n",
						task.ID, task.Queue, task.Type, task.Retried, task.MaxRetry,
						task.LastFailedAt.Format("2006-01-02T15:04:05Z07:00"), task.LastError); err != nil {
						return err
					}
				}
			}

			return nil
		},
	}
}

func retryCommand(factory inspectorFactory) *cobra.Command {
	return operateArchivedCommand(factory, "retry <id|all>", "Retry archived jobs", func(ctxCommand *cobra.Command, inspector queue.Inspector, queueName, id string) (int, error) {
		return inspector.Retry(ctxCommand.Context(), queueName, id)
	})
}

func deleteCommand(factory inspectorFactory) *cobra.Command {
	return operateArchivedCommand(factory, "delete <id|all>", "Delete archived jobs", func(ctxCommand *cobra.Command, inspector queue.Inspector, queueName, id string) (int, error) {
		return inspector.Delete(ctxCommand.Context(), queueName, id)
	})
}

func operateArchivedCommand(factory inspectorFactory, use, short string, operation func(*cobra.Command, queue.Inspector, string, string) (int, error)) *cobra.Command {
	var queueName string

	command := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			inspector, err := factory()
			if err != nil {
				return err
			}
			defer func() { _ = inspector.Close() }()

			id := args[0]
			if id != "all" && queueName == "" {
				return fmt.Errorf("--queue is required when operating on one job")
			}

			queues := []string{queueName}
			if id == "all" && queueName == "" {
				queues, err = inspector.Queues(cmd.Context())
				if err != nil {
					return err
				}
			}

			total := 0

			for _, name := range queues {
				count, err := operation(cmd, inspector, name, id)
				if err != nil {
					return err
				}

				total += count
			}

			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Affected jobs: %d\n", total)

			return err
		},
	}
	command.Flags().StringVar(&queueName, "queue", "", "Queue name")

	return command
}

func dispatchDemoCommand() *cobra.Command {
	var message string

	command := &cobra.Command{
		Use:   "dispatch-demo",
		Short: "Dispatch a demo logging job",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
<%- if .Features.HasDatabaseQueue%>

			db, err := openQueueDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}

			if db != nil {
				defer func() { _ = database.Close(db) }()
			}
<%- end%>

			dispatcher, err := bootstrap.Dispatcher(cfg<%if .Features.HasDatabaseQueue%>, db<%end%>)
			if err != nil {
				return err
			}

			if closer, ok := dispatcher.(interface{ Close() error }); ok {
				defer func() { _ = closer.Close() }()
			}

			info, err := dispatcher.Dispatch(cmd.Context(), jobs.DemoLog{Message: message}, queue.DispatchOptions{Queue: "default", MaxRetry: 3})
			if err != nil {
				return err
			}

			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Dispatched job %s to %s\n", info.ID, info.Queue)

			return err
		},
	}
	command.Flags().StringVar(&message, "message", "Hello from the queue", "Demo log message")

	return command
}

func newInspector() (queue.Inspector, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
<%- if .Features.HasDatabaseQueue%>

	db, err := openQueueDB(context.Background(), cfg)
	if err != nil {
		return nil, err
	}

	inspector, err := bootstrap.Inspector(cfg, db)
	if err != nil {
		_ = database.Close(db)
		return nil, err
	}

	return &managedInspector{Inspector: inspector, db: db}, nil
<%- else%>

	return bootstrap.Inspector(cfg)
<%- end%>
}
<%- if .Features.HasDatabaseQueue%>

type managedInspector struct {
	queue.Inspector
	db *sql.DB
}

func (i *managedInspector) Close() error {
	if err := i.Inspector.Close(); err != nil {
		return err
	}

	return database.Close(i.db)
}

func openQueueDB(ctx context.Context, cfg *config.Config) (*sql.DB, error) {
	return database.Open(ctx, cfg.Database, slog.Default())
}
<%- end%>
`

const backendSchedulerGoTmpl = `package main

import (
	"context"
	"fmt"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

<%- if .Features.HasDatabaseQueue%>
	"<%.Module%>/internal/adapter/database"
<%- end%>
	"<%.Module%>/internal/adapter/logging"
	"<%.Module%>/internal/bootstrap"
	"<%.Module%>/internal/config"
	"<%.Module%>/internal/queue"
	"<%.Module%>/internal/scheduler"
)

func schedulerCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "scheduler",
		Short: "Run the schedule ticker",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			logger, err := logging.New(cfg.Logging)
			if err != nil {
				return fmt.Errorf("create logger: %w", err)
			}

			defer func() { _ = logger.Close() }()
<%- if .Features.HasDatabaseQueue%>

			db, err := database.Open(ctx, cfg.Database, logger.Logger)
			if err != nil {
				logger.ErrorContext(ctx, "connect to database failed", "error", err)
				return fmt.Errorf("connect to database: %w", err)
			}

			defer func() { _ = database.Close(db) }()
<%- end%>

			dispatcher, err := bootstrap.Dispatcher(cfg<%if .Features.HasDatabaseQueue%>, db<%end%>)
			if err != nil {
				logger.ErrorContext(ctx, "build queue dispatcher failed", "error", err)
				return fmt.Errorf("build queue dispatcher: %w", err)
			}

			if closer, ok := dispatcher.(interface{ Close() error }); ok {
				defer func() { _ = closer.Close() }()
			}

			return runScheduler(ctx, cfg, logger, dispatcher)
		},
	}
}

func runScheduler(ctx context.Context, cfg *config.Config, logger *logging.Logger, dispatcher queue.Dispatcher) error {
	registry, err := bootstrap.ScheduleRegistry(cfg)
	if err != nil {
		logger.ErrorContext(ctx, "build schedule registry failed", "error", err)
		return fmt.Errorf("build schedule registry: %w", err)
	}

	runner := scheduler.NewRunner(registry, dispatcher)

	logger.Info("scheduler running", "timezone", cfg.Scheduler.Timezone, "queue_driver", cfg.Queue.Driver)

	for {
		now := time.Now()

		timer := time.NewTimer(time.Until(now.Truncate(time.Minute).Add(time.Minute)))
		select {
		case <-ctx.Done():
			timer.Stop()
			logger.Info("scheduler stopped")

			return nil
		case tick := <-timer.C:
			if err := runner.Run(ctx, tick); err != nil {
				logger.ErrorContext(ctx, "scheduler tick failed", "error", err)
			}
		}
	}
}
`

const backendScheduleGoTmpl = `package main

import (
	"fmt"
	"log"
<%- if .Features.HasDatabaseQueue%>
	"log/slog"
<%- end%>
	"time"

	"github.com/spf13/cobra"

<%- if .Features.HasDatabaseQueue%>
	"<%.Module%>/internal/adapter/database"
<%- end%>
	"<%.Module%>/internal/bootstrap"
	"<%.Module%>/internal/config"
	"<%.Module%>/internal/scheduler"
)

func scheduleCommand() *cobra.Command {
	root := &cobra.Command{
		Use:          "schedule",
		Short:        "Inspect and run application schedules",
		SilenceUsage: true,
	}
	root.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List registered schedules and their next run time",
			RunE: func(cmd *cobra.Command, _ []string) error {
				cfg, registry, err := loadRegistry()
				if err != nil {
					return err
				}

				now := time.Now()

				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Default timezone: %s\n", cfg.Scheduler.Timezone); err != nil {
					return err
				}

				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "NAME\tCRON\tTIMEZONE\tQUEUE\tNEXT RUN"); err != nil {
					return err
				}

				for _, definition := range registry.Definitions() {
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\t%s\n",
						definition.Name,
						definition.Cron,
						definition.Timezone,
						definition.DispatchOptions.Queue,
						registry.Next(definition, now).Format(time.RFC3339),
					); err != nil {
						return err
					}
				}

				return nil
			},
		},
		&cobra.Command{
			Use:   "run",
			Short: "Enqueue jobs due in the current minute",
			RunE: func(cmd *cobra.Command, _ []string) error {
				cfg, registry, err := loadRegistry()
				if err != nil {
					return err
				}
<%- if .Features.HasDatabaseQueue%>

				db, err := database.Open(cmd.Context(), cfg.Database, slog.Default())
				if err != nil {
					return err
				}
				defer func() { _ = database.Close(db) }()
<%- end%>

				dispatcher, err := bootstrap.Dispatcher(cfg<%if .Features.HasDatabaseQueue%>, db<%end%>)
				if err != nil {
					return err
				}

				if closer, ok := dispatcher.(interface{ Close() error }); ok {
					defer func() { _ = closer.Close() }()
				}

				if err := scheduler.NewRunner(registry, dispatcher).Run(cmd.Context(), time.Now()); err != nil {
					return err
				}

				log.Println("Schedule tick completed")

				return nil
			},
		},
	)

	return root
}

func loadRegistry() (*config.Config, *scheduler.Registry, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}

	registry, err := bootstrap.ScheduleRegistry(cfg)

	return cfg, registry, err
}
`

const backendAllGoTmpl = `package main

import (
	"context"
	"fmt"
	"os/signal"
	"sync"
	"syscall"

	"github.com/spf13/cobra"

<%- if .Features.Backend.Database%>
	"<%.Module%>/internal/adapter/database"
<%- end%>
	"<%.Module%>/internal/adapter/logging"
	"<%.Module%>/internal/bootstrap"
	"<%.Module%>/internal/config"
)

func allCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "all",
		Short: "Run the enabled application components in a single process",
		RunE: func(_ *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()

			cfg, err := config.Load()
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			logger, err := logging.New(cfg.Logging)
			if err != nil {
				return fmt.Errorf("create logger: %w", err)
			}

			defer func() { _ = logger.Close() }()
<%- if .Features.Backend.Database%>

			db, err := database.Open(ctx, cfg.Database, logger.Logger)
			if err != nil {
				logger.ErrorContext(ctx, "connect to database failed", "error", err)
				return fmt.Errorf("connect to database: %w", err)
			}

			defer func() { _ = database.Close(db) }()
<%- end%>
<%- if or .Features.Backend.Auth .Features.Backend.Scheduler%>

			dispatcher, err := bootstrap.Dispatcher(cfg<%if .Features.HasDatabaseQueue%>, db<%end%>)
			if err != nil {
				logger.ErrorContext(ctx, "build queue dispatcher failed", "error", err)
				return fmt.Errorf("build queue dispatcher: %w", err)
			}

			if closer, ok := dispatcher.(interface{ Close() error }); ok {
				defer func() { _ = closer.Close() }()
			}
<%- end%>

			logger.Info("running all components in a single process")

			ctx, cancel := context.WithCancel(ctx)
			defer cancel()

			var (
				wg       sync.WaitGroup
				mu       sync.Mutex
				firstErr error
			)

			run := func(name string, fn func() error) {
				defer wg.Done()
				defer cancel()

				if err := fn(); err != nil {
					logger.ErrorContext(ctx, "component failed", "component", name, "error", err)

					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("%s: %w", name, err)
					}
					mu.Unlock()
				}
			}

			wg.Add(<%if and .Features.HasQueue .Features.Backend.Scheduler%>3<%else%>2<%end%>)

			go run("server", func() error { return runServer(ctx, cfg, logger<%if .Features.Backend.Database%>, db<%end%><%if and .Features.Backend.Auth .Features.HasQueue%>, dispatcher<%end%>) })
<%- if .Features.HasQueue%>
			go run("worker", func() error { return runWorker(ctx, cfg, logger<%if or .Features.Backend.Auth .Features.HasDatabaseQueue%>, db<%end%>) })
<%- end%>
<%- if .Features.Backend.Scheduler%>
			go run("scheduler", func() error { return runScheduler(ctx, cfg, logger, dispatcher) })
<%- end%>

			wg.Wait()

			return firstErr
		},
	}
}
`

const backendBootstrapGoTmpl = `package bootstrap

import (
<%- if or .Features.Backend.Auth .Features.HasDatabaseQueue%>
	"database/sql"
<%- end%>
	"fmt"
	"log/slog"
<%- if .Features.Backend.Scheduler%>
	"time"
<%- end%>

<%if .Features.HasRedisQueue%>
	"github.com/hibiken/asynq"
<%- end%>
<%if .Features.Backend.Scheduler%>
	"<%.Module%>/internal/adapter/cron"
<%- end%>
	"<%.Module%>/internal/adapter/jobs"
	queueinfra "<%.Module%>/internal/adapter/queue"
<%- if .Features.Backend.Mail%>
	"<%.Module%>/internal/adapter/smtp"
<%- end%>
<%- if .Features.Backend.Auth%>
	"<%.Module%>/internal/auth"
<%- end%>
	"<%.Module%>/internal/config"
	"<%.Module%>/internal/queue"
<%- if .Features.Backend.Scheduler%>
	"<%.Module%>/internal/scheduler"
<%- end%>
)
<%- if .Features.HasRedisQueue%>

func RedisOptions(cfg *config.Config) asynq.RedisClientOpt {
	return queueinfra.NewRedisOptions(cfg.Redis)
}
<%- end%>

func Dispatcher(cfg *config.Config<%if .Features.HasDatabaseQueue%>, db *sql.DB<%end%>) (queue.Dispatcher, error) {
<%- if .Features.HasRedisQueue%>
	return queueinfra.NewDispatcher(RedisOptions(cfg)), nil
<%- else%>
	if db == nil {
		return nil, fmt.Errorf("database connection is required for database queue driver")
	}

	return queueinfra.NewDatabaseDispatcher(db), nil
<%- end%>
}

func Inspector(cfg *config.Config<%if .Features.HasDatabaseQueue%>, db *sql.DB<%end%>) (queue.Inspector, error) {
<%- if .Features.HasRedisQueue%>
	return queueinfra.NewRedisInspector(RedisOptions(cfg)), nil
<%- else%>
	if db == nil {
		return nil, fmt.Errorf("database connection is required for database queue driver")
	}

	return queueinfra.NewDatabaseInspector(db, cfg.Queue.Queues), nil
<%- end%>
}

func Worker(cfg *config.Config<%if or .Features.Backend.Auth .Features.HasDatabaseQueue%>, db *sql.DB<%end%>, logger *slog.Logger) (queue.Worker, error) {
<%if or .Features.Backend.Auth .Features.HasDatabaseQueue -%>
	if db == nil {
		return nil, fmt.Errorf("database connection is required by worker job handlers")
	}

<%end -%>
<%if .Features.Backend.Auth -%>
	repository := identityRepository(db)
	maintenance := auth.NewMaintenanceService(repository)

<%end -%>
<%if .Features.Backend.Mail -%>
	mailTransport, err := smtp.NewTransport(cfg.Mail)
	if err != nil {
		return nil, err
	}

<%end -%>
	registry := queue.NewHandlerRegistry()
	if err := jobs.RegisterHandlers(registry<%if .Features.Backend.Auth%>, maintenance<%end%><%if .Features.Backend.Mail%>, mailTransport<%end%>, logger); err != nil {
		return nil, fmt.Errorf("register job handlers: %w", err)
	}
<%- if .Features.HasRedisQueue%>

	return queueinfra.NewRedisWorker(RedisOptions(cfg), cfg.Queue, registry), nil
<%- else%>

	return queueinfra.NewDatabaseWorker(db, cfg.Queue, registry, logger), nil
<%- end%>
}
<%- if .Features.Backend.Scheduler%>

func ScheduleRegistry(cfg *config.Config) (*scheduler.Registry, error) {
	registry, err := scheduler.NewRegistry(cfg.Scheduler.Timezone, cron.Parser{})
	if err != nil {
		return nil, err
	}
<%- if .Features.Backend.Auth%>

	err = registry.Register(scheduler.Definition{
		Name: "cleanup-refresh-tokens", Cron: "0 0 * * *", Timezone: cfg.Scheduler.Timezone,
		Job:             func() queue.Job { return jobs.CleanupRefreshTokens{} },
		DispatchOptions: queue.DispatchOptions{Queue: "maintenance", MaxRetry: 3, Retention: 2 * time.Minute},
	})
<%- else%>

	err = registry.Register(scheduler.Definition{
		Name: "demo-heartbeat", Cron: "0 * * * *", Timezone: cfg.Scheduler.Timezone,
		Job:             func() queue.Job { return jobs.DemoLog{Message: "scheduled heartbeat"} },
		DispatchOptions: queue.DispatchOptions{Queue: "maintenance", MaxRetry: 3, Retention: 2 * time.Minute},
	})
<%- end%>

	return registry, err
}
<%- end%>
`

const backendBootstrapServerGoTmpl = `package bootstrap

import (
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"<%.Module%>/internal/adapter/jobs"
	"<%.Module%>/internal/adapter/jwt"
	"<%.Module%>/internal/adapter/password"
<%- if .Features.HasQueue%>
	queueadapter "<%.Module%>/internal/adapter/queue"
<%- else%>
	"<%.Module%>/internal/adapter/smtp"
<%- end%>
	"<%.Module%>/internal/auth"
	"<%.Module%>/internal/config"
	appmail "<%.Module%>/internal/mail"
<%- if .Features.HasQueue%>
	"<%.Module%>/internal/queue"
<%- end%>
	"<%.Module%>/internal/user"
)

type HTTPServices struct {
	Users  *user.Service
	Auth   *auth.Service
	Tokens *jwt.Service
}

func WireHTTPServices(cfg *config.Config, db *sql.DB, logger *slog.Logger<%if .Features.HasQueue%>, dispatcher queue.Dispatcher<%end%>) (HTTPServices, error) {
	repository := identityRepository(db)
	hasher := password.NewBcrypt(0)
	users := user.NewService(repository, hasher)

	tokens, err := jwt.NewService(
		cfg.Auth.JWTAccessSecret,
		cfg.Auth.JWTRefreshSecret,
		cfg.Auth.AccessTTLMinutes,
		cfg.Auth.RefreshTTLHours,
		cfg.Auth.Issuer,
		cfg.Auth.Audience,
	)
	if err != nil {
		return HTTPServices{}, fmt.Errorf("configure JWT service: %w", err)
	}
<%- if .Features.HasQueue%>

	mailer := appmail.NewMailer(
		appmail.Address{Name: cfg.Mail.FromName, Address: cfg.Mail.FromAddress},
		nil,
		queueadapter.NewMailDispatcher(dispatcher),
	)
<%- else%>

	mailTransport, err := smtp.NewTransport(cfg.Mail)
	if err != nil {
		return HTTPServices{}, fmt.Errorf("configure mail transport: %w", err)
	}

	mailer := appmail.NewMailer(
		appmail.Address{Name: cfg.Mail.FromName, Address: cfg.Mail.FromAddress},
		mailTransport,
		nil,
	)
<%- end%>

	authService := auth.NewService(
		repository,
		repository,
		repository,
		tokens,
		hasher,
		jobs.NewVerificationNotifier(mailer, cfg.Auth.FrontendURL, logger),
		jobs.NewWelcomeNotifier(mailer, logger),
		time.Duration(cfg.Auth.VerificationTTLHours)*time.Hour,
		cfg.Auth.BootstrapAdminEmail,
	)

	return HTTPServices{Users: users, Auth: authService, Tokens: tokens}, nil
}
`

const backendConfigGoTmpl = `package config

import (
	"errors"
	"fmt"
<%- if .Features.HasRedisQueue%>
	"net"
<%- end%>
<%- if or .Features.Backend.Auth .Features.Backend.Mail%>
	stdmail "net/mail"
<%- end%>
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
<%- if .Features.Backend.Database%>
	"time"
<%- end%>

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
<%- if .Features.Backend.Auth%>

	"<%.Module%>/internal/user"
<%- end%>
)

const (
<%- if .Features.HasDatabaseQueue%>
	QueueDriverDatabase = "database"
<%- end%>
<%- if .Features.HasRedisQueue%>
	QueueDriverRedis = "redis"
<%- end%>
<%- if .Features.Backend.Mail%>

	MailEncryptionNone     = "none"
	MailEncryptionStartTLS = "starttls"
	MailEncryptionTLS      = "tls"
<%- end%>
<%- if .Features.Backend.Database%>

	defaultDatabaseMaxOpenConns    = 20
	defaultDatabaseMaxIdleConns    = 20
	defaultDatabaseConnMaxLifetime = 5 * time.Minute
	defaultDatabaseConnMaxIdleTime = 1 * time.Minute
<%- end%>

	defaultFrontendURL = "http://localhost:3000"

	defaultLoggingMaxSizeMB  = 50
	defaultLoggingMaxBackups = 5
	defaultLoggingMaxAgeDays = 7
)

type AppConfig struct {
	Port               string         ` + "`mapstructure:\"port\"`" + `
	Environment        string         ` + "`mapstructure:\"environment\"`" + `
	TrustedProxyRanges string         ` + "`mapstructure:\"trusted_proxy_ranges\"`" + `
	TrustedProxies     []netip.Prefix ` + "`mapstructure:\"-\"`" + `
<%- if not .Features.Backend.Auth%>
	FrontendURL        string         ` + "`mapstructure:\"frontend_url\"`" + `
<%- end%>
}
<%- if .Features.Backend.Database%>

type DatabaseConfig struct {
	Host            string        ` + "`mapstructure:\"host\"`" + `
	Port            int           ` + "`mapstructure:\"port\"`" + `
	User            string        ` + "`mapstructure:\"user\"`" + `
	Password        string        ` + "`mapstructure:\"password\"`" + `
	Name            string        ` + "`mapstructure:\"name\"`" + `
	TLS             string        ` + "`mapstructure:\"tls\"`" + `
	MaxOpenConns    int           ` + "`mapstructure:\"max_open_conns\"`" + `
	MaxIdleConns    int           ` + "`mapstructure:\"max_idle_conns\"`" + `
	ConnMaxLifetime time.Duration ` + "`mapstructure:\"conn_max_lifetime\"`" + `
	ConnMaxIdleTime time.Duration ` + "`mapstructure:\"conn_max_idle_time\"`" + `
	DSN             string        ` + "`mapstructure:\"-\"`" + `
}
<%- end%>
<%- if .Features.Backend.Auth%>

type AuthConfig struct {
	JWTAccessSecret      string ` + "`mapstructure:\"jwt_access_secret\"`" + `
	JWTRefreshSecret     string ` + "`mapstructure:\"jwt_refresh_secret\"`" + `
	AccessTTLMinutes     int    ` + "`mapstructure:\"access_ttl_minutes\"`" + `
	RefreshTTLHours      int    ` + "`mapstructure:\"refresh_ttl_hours\"`" + `
	Issuer               string ` + "`mapstructure:\"issuer\"`" + `
	Audience             string ` + "`mapstructure:\"audience\"`" + `
	VerificationTTLHours int    ` + "`mapstructure:\"verification_ttl_hours\"`" + `
	BootstrapAdminEmail  string ` + "`mapstructure:\"bootstrap_admin_email\"`" + `
	FrontendURL          string ` + "`mapstructure:\"frontend_url\"`" + `
	CookieSecure         bool   ` + "`mapstructure:\"cookie_secure\"`" + `
}
<%- end%>
<%- if .Features.HasRedisQueue%>

type RedisConfig struct {
	Address  string ` + "`mapstructure:\"address\"`" + `
	Password string ` + "`mapstructure:\"password\"`" + `
	DB       int    ` + "`mapstructure:\"db\"`" + `
	TLS      bool   ` + "`mapstructure:\"tls\"`" + `
}
<%- end%>
<%- if .Features.HasQueue%>

type QueueConfig struct {
	Driver          string         ` + "`mapstructure:\"driver\"`" + `
	Concurrency     int            ` + "`mapstructure:\"concurrency\"`" + `
	ShutdownSeconds int            ` + "`mapstructure:\"shutdown_seconds\"`" + `
	Queues          map[string]int ` + "`mapstructure:\"queues\"`" + `
<%- if .Features.HasDatabaseQueue%>
	Database        DatabaseQueueConfig ` + "`mapstructure:\"database\"`" + `
<%- end%>
}
<%- end%>
<%- if .Features.HasDatabaseQueue%>

type DatabaseQueueConfig struct {
	PollIntervalMilliseconds int ` + "`mapstructure:\"poll_interval_milliseconds\"`" + `
	ReservationSeconds       int ` + "`mapstructure:\"reservation_seconds\"`" + `
}
<%- end%>
<%- if .Features.Backend.Scheduler%>

type SchedulerConfig struct {
	Timezone string ` + "`mapstructure:\"timezone\"`" + `
}
<%- end%>
<%- if .Features.Backend.Mail%>

type MailConfig struct {
	Host        string ` + "`mapstructure:\"host\"`" + `
	Port        int    ` + "`mapstructure:\"port\"`" + `
	Username    string ` + "`mapstructure:\"username\"`" + `
	Password    string ` + "`mapstructure:\"password\"`" + `
	Encryption  string ` + "`mapstructure:\"encryption\"`" + `
	FromAddress string ` + "`mapstructure:\"from_address\"`" + `
	FromName    string ` + "`mapstructure:\"from_name\"`" + `
}
<%- end%>

type LoggingConfig struct {
	Level      string ` + "`mapstructure:\"level\"`" + `
	File       string ` + "`mapstructure:\"file\"`" + `
	MaxSizeMB  int    ` + "`mapstructure:\"max_size_mb\"`" + `
	MaxBackups int    ` + "`mapstructure:\"max_backups\"`" + `
	MaxAgeDays int    ` + "`mapstructure:\"max_age_days\"`" + `
}

type Config struct {
	App       AppConfig       ` + "`mapstructure:\"app\"`" + `
<%- if .Features.Backend.Database%>
	Database  DatabaseConfig  ` + "`mapstructure:\"database\"`" + `
<%- end%>
<%- if .Features.Backend.Auth%>
	Auth      AuthConfig      ` + "`mapstructure:\"auth\"`" + `
<%- end%>
<%- if .Features.HasRedisQueue%>
	Redis     RedisConfig     ` + "`mapstructure:\"redis\"`" + `
<%- end%>
<%- if .Features.HasQueue%>
	Queue     QueueConfig     ` + "`mapstructure:\"queue\"`" + `
<%- end%>
<%- if .Features.Backend.Scheduler%>
	Scheduler SchedulerConfig ` + "`mapstructure:\"scheduler\"`" + `
<%- end%>
<%- if .Features.Backend.Mail%>
	Mail      MailConfig      ` + "`mapstructure:\"mail\"`" + `
<%- end%>
	Logging   LoggingConfig   ` + "`mapstructure:\"logging\"`" + `
}

func Load() (*Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return nil, err
	}

	instance := viper.New()
	instance.SetConfigName("config")
	instance.SetConfigType("yaml")
	instance.AddConfigPath("./configs")
	instance.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	instance.AutomaticEnv()

	for _, key := range configKeys {
		if err := instance.BindEnv(key); err != nil {
			return nil, fmt.Errorf("bind environment key %s: %w", key, err)
		}
	}

	if err := instance.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) {
			return nil, err
		}
	}

	var config Config
	if err := instance.Unmarshal(&config); err != nil {
		return nil, err
	}

	if err := normalizeAppConfig(&config.App); err != nil {
		return nil, err
	}
<%- if .Features.Backend.Database%>

	if err := normalizeDatabaseConfig(&config.Database); err != nil {
		return nil, err
	}
<%- end%>
<%- if .Features.HasQueue%>

	if err := normalizeQueueConfig(&config.Queue); err != nil {
		return nil, err
	}
<%- end%>
<%- if .Features.Backend.Mail%>

	if err := normalizeMailConfig(config.App.Environment, &config.Mail); err != nil {
		return nil, err
	}
<%- end%>
<%- if .Features.Backend.Auth%>

	if err := normalizeAuthConfig(config.App.Environment, &config.Auth); err != nil {
		return nil, err
	}
<%- end%>

	if err := normalizeLoggingConfig(&config.Logging); err != nil {
		return nil, err
	}

	if err := validateConfig(&config); err != nil {
		return nil, err
	}

	return &config, nil
}

func loadDotEnv(filename string) error {
	if err := godotenv.Load(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load dotenv file: %w", err)
	}

	return nil
}

var configKeys = []string{
	"app.port", "app.environment", "app.trusted_proxy_ranges",
<%- if not .Features.Backend.Auth%>
	"app.frontend_url",
<%- end%>
<%- if .Features.Backend.Database%>
	"database.host", "database.port", "database.user", "database.password", "database.name", "database.tls",
	"database.max_open_conns", "database.max_idle_conns", "database.conn_max_lifetime", "database.conn_max_idle_time",
<%- end%>
<%- if .Features.Backend.Auth%>
	"auth.jwt_access_secret", "auth.jwt_refresh_secret", "auth.access_ttl_minutes", "auth.refresh_ttl_hours",
	"auth.issuer", "auth.audience", "auth.verification_ttl_hours", "auth.bootstrap_admin_email",
	"auth.frontend_url", "auth.cookie_secure",
<%- end%>
<%- if .Features.HasRedisQueue%>
	"redis.address", "redis.password", "redis.db", "redis.tls",
<%- end%>
<%- if .Features.HasQueue%>
	"queue.driver", "queue.concurrency", "queue.shutdown_seconds", "queue.queues",
<%- if .Features.HasDatabaseQueue%>
	"queue.database.poll_interval_milliseconds", "queue.database.reservation_seconds",
<%- end%>
<%- end%>
<%- if .Features.Backend.Scheduler%>
	"scheduler.timezone",
<%- end%>
<%- if .Features.Backend.Mail%>
	"mail.host", "mail.port", "mail.username", "mail.password", "mail.encryption",
	"mail.from_address", "mail.from_name",
<%- end%>
	"logging.level", "logging.file", "logging.max_size_mb", "logging.max_backups", "logging.max_age_days",
}

func validateConfig(config *Config) error {
	port, err := strconv.Atoi(config.App.Port)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("app port must be between 1 and 65535")
	}
<%- if .Features.Backend.Database%>

	if strings.TrimSpace(config.Database.Host) == "" || config.Database.Port < 1 || config.Database.Port > 65535 ||
		strings.TrimSpace(config.Database.User) == "" || strings.TrimSpace(config.Database.Name) == "" {
		return fmt.Errorf("database host, port, user, and name must be valid")
	}

	if isProduction(config.App.Environment) && strings.TrimSpace(config.Database.Password) == "" {
		return fmt.Errorf("DATABASE_PASSWORD is required in production")
	}
<%- end%>
<%- if .Features.HasRedisQueue%>

	if _, _, err := net.SplitHostPort(config.Redis.Address); err != nil {
		return fmt.Errorf("redis address must be host:port")
	}
<%- end%>
<%- if .Features.HasQueue%>

	if len(config.Queue.Queues) == 0 {
		return fmt.Errorf("at least one queue must be configured")
	}

	for name, weight := range config.Queue.Queues {
		if strings.TrimSpace(name) == "" || weight <= 0 {
			return fmt.Errorf("queue names must be non-empty and weights must be positive")
		}
	}
<%- end%>

	return nil
}

func normalizeAppConfig(app *AppConfig) error {
	app.Environment = strings.ToLower(strings.TrimSpace(app.Environment))
	if app.Environment == "" {
		app.Environment = "development"
	}

	app.TrustedProxies = nil

	for value := range strings.SplitSeq(app.TrustedProxyRanges, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}

		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return fmt.Errorf("parse app trusted_proxy_ranges: %w", err)
		}

		app.TrustedProxies = append(app.TrustedProxies, prefix.Masked())
	}
<%- if not .Features.Backend.Auth%>

	frontendURL, err := normalizeFrontendURL(app.Environment, app.FrontendURL)
	if err != nil {
		return err
	}

	app.FrontendURL = frontendURL
<%- end%>

	return nil
}

func normalizeFrontendURL(environment, value string) (string, error) {
	value = strings.TrimRight(strings.TrimSpace(value), "/")
	if value == "" {
		if isProduction(environment) {
<%- if .Features.Backend.Auth%>
			return "", fmt.Errorf("AUTH_FRONTEND_URL is required in production")
<%- else%>
			return "", fmt.Errorf("APP_FRONTEND_URL is required in production")
<%- end%>
		}

		return defaultFrontendURL, nil
	}

	parsed, err := url.Parse(value)
	if err != nil {
		return "", fmt.Errorf("parse frontend_url: %w", err)
	}

	if (parsed.Scheme != "http" && parsed.Scheme != "https") || value != parsed.Scheme+"://"+parsed.Host || parsed.Hostname() == "" {
		return "", fmt.Errorf("frontend_url must be an http or https origin without a path, query, or credentials")
	}

	if isProduction(environment) && parsed.Scheme != "https" && parsed.Hostname() != "localhost" {
		return "", fmt.Errorf("frontend_url must use https in production")
	}

	return value, nil
}
<%- if .Features.Backend.Auth%>

func normalizeAuthConfig(environment string, auth *AuthConfig) error {
	auth.Issuer = strings.TrimSpace(auth.Issuer)
	if auth.Issuer == "" {
		auth.Issuer = "<%.Name%>"
	}

	auth.Audience = strings.TrimSpace(auth.Audience)
	if auth.Audience == "" {
		auth.Audience = "<%.Name%>-api"
	}

	if auth.VerificationTTLHours <= 0 {
		auth.VerificationTTLHours = 24
	}

	if auth.AccessTTLMinutes <= 0 {
		auth.AccessTTLMinutes = 15
	}

	if auth.RefreshTTLHours <= 0 {
		auth.RefreshTTLHours = 168
	}

	frontendURL, err := normalizeFrontendURL(environment, auth.FrontendURL)
	if err != nil {
		return err
	}

	auth.FrontendURL = frontendURL
	auth.CookieSecure = auth.CookieSecure || isProduction(environment)

	auth.BootstrapAdminEmail = user.NormalizeEmail(auth.BootstrapAdminEmail)
	if auth.BootstrapAdminEmail != "" {
		address, err := stdmail.ParseAddress(auth.BootstrapAdminEmail)
		if err != nil {
			return fmt.Errorf("invalid bootstrap admin email: %w", err)
		}

		if address.Address != auth.BootstrapAdminEmail {
			return fmt.Errorf("invalid bootstrap admin email %q", auth.BootstrapAdminEmail)
		}
	}

	if isProduction(environment) {
		if strings.TrimSpace(auth.JWTAccessSecret) == "" {
			return fmt.Errorf("AUTH_JWT_ACCESS_SECRET is required in production")
		}

		if strings.TrimSpace(auth.JWTRefreshSecret) == "" {
			return fmt.Errorf("AUTH_JWT_REFRESH_SECRET is required in production")
		}

		if len(auth.JWTAccessSecret) < 32 || len(auth.JWTRefreshSecret) < 32 ||
			auth.JWTAccessSecret == auth.JWTRefreshSecret ||
			isPlaceholderSecret(auth.JWTAccessSecret) || isPlaceholderSecret(auth.JWTRefreshSecret) {
			return fmt.Errorf("production JWT secrets must be distinct, non-placeholder values of at least 32 bytes")
		}
	}

	return nil
}

func isPlaceholderSecret(secret string) bool {
	normalized := strings.ToLower(secret)
	return strings.Contains(normalized, "change") || strings.Contains(normalized, "placeholder")
}
<%- end%>

func isProduction(environment string) bool {
	return environment != "development" && environment != "test"
}

func normalizeLoggingConfig(logging *LoggingConfig) error {
	logging.Level = strings.ToLower(strings.TrimSpace(logging.Level))
	if logging.Level == "" {
		logging.Level = "info"
	}

	switch logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("unsupported logging level %q", logging.Level)
	}

	logging.File = strings.TrimSpace(logging.File)

	if logging.MaxSizeMB < 0 {
		return fmt.Errorf("logging max_size_mb must not be negative")
	}

	if logging.MaxSizeMB == 0 {
		logging.MaxSizeMB = defaultLoggingMaxSizeMB
	}

	if logging.MaxBackups < 0 {
		return fmt.Errorf("logging max_backups must not be negative")
	}

	if logging.MaxBackups == 0 {
		logging.MaxBackups = defaultLoggingMaxBackups
	}

	if logging.MaxAgeDays < 0 {
		return fmt.Errorf("logging max_age_days must not be negative")
	}

	if logging.MaxAgeDays == 0 {
		logging.MaxAgeDays = defaultLoggingMaxAgeDays
	}

	return nil
}
<%- if .Features.Backend.Mail%>

func normalizeMailConfig(environment string, mail *MailConfig) error {
	mail.Host = strings.TrimSpace(mail.Host)
	if mail.Host == "" {
		mail.Host = "localhost"
	}

	if mail.Port <= 0 {
		mail.Port = 1025
	}

	mail.Encryption = strings.ToLower(strings.TrimSpace(mail.Encryption))
	if mail.Encryption == "" {
		mail.Encryption = MailEncryptionNone
	}

	switch mail.Encryption {
	case MailEncryptionNone, MailEncryptionStartTLS, MailEncryptionTLS:
	default:
		return fmt.Errorf("unsupported mail encryption %q", mail.Encryption)
	}

	if isProduction(environment) && mail.Encryption == MailEncryptionNone && strings.TrimSpace(mail.Username) != "" {
		return fmt.Errorf("authenticated SMTP requires starttls or tls in production")
	}

	mail.FromAddress = strings.TrimSpace(mail.FromAddress)
	if mail.FromAddress == "" {
		mail.FromAddress = "hello@example.com"
	}

	if _, err := stdmail.ParseAddress(mail.FromAddress); err != nil {
		return fmt.Errorf("invalid mail from address: %w", err)
	}

	if strings.TrimSpace(mail.FromName) == "" {
		mail.FromName = "<%.Title%>"
	}

	return nil
}
<%- end%>
<%- if .Features.Backend.Database%>

func normalizeDatabaseConfig(database *DatabaseConfig) error {
	database.TLS = strings.ToLower(strings.TrimSpace(database.TLS))
	switch database.TLS {
	case "", "false", "preferred", "true", "skip-verify":
	default:
		return fmt.Errorf("unsupported database tls mode %q", database.TLS)
	}

	if database.MaxOpenConns < 0 {
		return fmt.Errorf("database max_open_conns must not be negative")
	}

	if database.MaxOpenConns == 0 {
		database.MaxOpenConns = defaultDatabaseMaxOpenConns
	}

	if database.MaxIdleConns < 0 {
		return fmt.Errorf("database max_idle_conns must not be negative")
	}

	if database.MaxIdleConns == 0 {
		database.MaxIdleConns = min(defaultDatabaseMaxIdleConns, database.MaxOpenConns)
	}

	if database.MaxIdleConns > database.MaxOpenConns {
		return fmt.Errorf("database max_idle_conns must not exceed max_open_conns")
	}

	if database.ConnMaxLifetime < 0 {
		return fmt.Errorf("database conn_max_lifetime must not be negative")
	}

	if database.ConnMaxLifetime == 0 {
		database.ConnMaxLifetime = defaultDatabaseConnMaxLifetime
	}

	if database.ConnMaxIdleTime < 0 {
		return fmt.Errorf("database conn_max_idle_time must not be negative")
	}

	if database.ConnMaxIdleTime == 0 {
		database.ConnMaxIdleTime = min(defaultDatabaseConnMaxIdleTime, database.ConnMaxLifetime)
	}

	if database.ConnMaxIdleTime > database.ConnMaxLifetime {
		return fmt.Errorf("database conn_max_idle_time must not exceed conn_max_lifetime")
	}

	return nil
}
<%- end%>
<%- if .Features.HasQueue%>

func normalizeQueueConfig(queue *QueueConfig) error {
	queue.Driver = strings.ToLower(strings.TrimSpace(queue.Driver))
	if queue.Driver == "" {
<%- if .Features.HasRedisQueue%>
		queue.Driver = QueueDriverRedis
<%- else%>
		queue.Driver = QueueDriverDatabase
<%- end%>
	}
<%- if .Features.HasRedisQueue%>

	if queue.Driver != QueueDriverRedis {
		return fmt.Errorf("unsupported queue driver %q", queue.Driver)
	}
<%- else%>

	if queue.Driver != QueueDriverDatabase {
		return fmt.Errorf("unsupported queue driver %q", queue.Driver)
	}
<%- end%>

	if queue.Concurrency <= 0 {
		queue.Concurrency = 1
	}

	if queue.ShutdownSeconds <= 0 {
		queue.ShutdownSeconds = 30
	}
<%- if .Features.HasDatabaseQueue%>

	if queue.Database.PollIntervalMilliseconds <= 0 {
		queue.Database.PollIntervalMilliseconds = 500
	}

	if queue.Database.ReservationSeconds <= 0 {
		queue.Database.ReservationSeconds = 60
	}
<%- end%>

	return nil
}
<%- end%>
`

const backendConfigTestGoTmpl = `package config

import (
	"os"
	"path/filepath"
<%- if or .Features.Backend.Database .Features.Backend.Auth%>
	"strings"
<%- end%>
	"testing"
<%- if .Features.Backend.Database%>
	"time"
<%- end%>
)

func TestLoadDotEnvLoadsValues(t *testing.T) {
	const key = "CONFIG_TEST_DOTENV_VALUE"

	original, existed := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, original)
			return
		}

		_ = os.Unsetenv(key)
	})

	filename := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(filename, []byte(key+"=from-dotenv\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := loadDotEnv(filename); err != nil {
		t.Fatal(err)
	}

	if got := os.Getenv(key); got != "from-dotenv" {
		t.Fatalf("%s = %q, want %q", key, got, "from-dotenv")
	}
}

func TestLoadDotEnvDoesNotOverrideEnvironment(t *testing.T) {
	const key = "CONFIG_TEST_DOTENV_PRECEDENCE"
	t.Setenv(key, "from-environment")

	filename := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(filename, []byte(key+"=from-dotenv\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := loadDotEnv(filename); err != nil {
		t.Fatal(err)
	}

	if got := os.Getenv(key); got != "from-environment" {
		t.Fatalf("%s = %q, want %q", key, got, "from-environment")
	}
}

func TestLoadDotEnvAllowsMissingFile(t *testing.T) {
	if err := loadDotEnv(filepath.Join(t.TempDir(), "missing.env")); err != nil {
		t.Fatalf("load missing dotenv file: %v", err)
	}
}

func TestNormalizeLoggingConfigDefaults(t *testing.T) {
	cfg := LoggingConfig{}
	if err := normalizeLoggingConfig(&cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.Level != "info" || cfg.File != "" || cfg.MaxSizeMB != 50 || cfg.MaxBackups != 5 || cfg.MaxAgeDays != 7 {
		t.Fatalf("unexpected logging defaults: %+v", cfg)
	}

	invalid := []struct {
		name string
		cfg  LoggingConfig
	}{
		{name: "unknown level", cfg: LoggingConfig{Level: "trace"}},
		{name: "negative max size", cfg: LoggingConfig{MaxSizeMB: -1}},
		{name: "negative max backups", cfg: LoggingConfig{MaxBackups: -1}},
		{name: "negative max age", cfg: LoggingConfig{MaxAgeDays: -1}},
	}

	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			cfg := test.cfg
			if err := normalizeLoggingConfig(&cfg); err == nil {
				t.Fatalf("expected validation error for %+v", cfg)
			}
		})
	}
}

func TestNormalizeFrontendURLRejectsUnsafeValues(t *testing.T) {
	tests := []struct {
		name        string
		environment string
		value       string
		wantErr     bool
	}{
		{"production requires a value", "production", "", true},
		{"production requires https", "production", "http://app.example.com", true},
		{"production allows a local smoke test", "production", "http://localhost:8088", false},
		{"development allows http", "development", "http://192.168.1.10:3000", false},
		{"relative URL", "development", "app.example.com", true},
		{"unsupported scheme", "development", "javascript:alert(1)", true},
		{"path", "development", "https://app.example.com/app", true},
		{"credentials", "development", "https://user:pass@app.example.com", true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := normalizeFrontendURL(test.environment, test.value); (err != nil) != test.wantErr {
				t.Fatalf("error = %v, want error %t", err, test.wantErr)
			}
		})
	}
}

func TestNormalizeAppConfigParsesTrustedProxyRanges(t *testing.T) {
	app := AppConfig{TrustedProxyRanges: " 10.0.0.0/8, ,172.16.5.0/12"}
	if err := normalizeAppConfig(&app); err != nil {
		t.Fatal(err)
	}

	if len(app.TrustedProxies) != 2 || app.TrustedProxies[1].String() != "172.16.0.0/12" {
		t.Fatalf("trusted proxies = %v", app.TrustedProxies)
	}

	invalid := AppConfig{TrustedProxyRanges: "10.0.0.1"}
	if err := normalizeAppConfig(&invalid); err == nil {
		t.Fatal("expected an address without a prefix length to be rejected")
	}
}
<%- if .Features.HasQueue%>

func TestNormalizeQueueConfigDefaultsAndValidation(t *testing.T) {
	cfg := QueueConfig{}
	if err := normalizeQueueConfig(&cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.Concurrency != 1 || cfg.ShutdownSeconds != 30 {
		t.Fatalf("unexpected worker defaults: %+v", cfg)
	}

	if err := normalizeQueueConfig(&QueueConfig{Driver: "sqs"}); err == nil {
		t.Fatal("expected unsupported driver error")
	}
}
<%- end%>
<%- if .Features.Backend.Mail%>

func TestNormalizeMailConfigDefaultsAndValidation(t *testing.T) {
	cfg := MailConfig{}
	if err := normalizeMailConfig("development", &cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.Host != "localhost" || cfg.Port != 1025 || cfg.Encryption != MailEncryptionNone {
		t.Fatalf("unexpected SMTP defaults: %+v", cfg)
	}

	if err := normalizeMailConfig("development", &MailConfig{Encryption: "ssl"}); err == nil {
		t.Fatal("expected unsupported encryption error")
	}

	if err := normalizeMailConfig("development", &MailConfig{FromAddress: "not-an-email"}); err == nil {
		t.Fatal("expected invalid from address error")
	}

	if err := normalizeMailConfig("production", &MailConfig{Username: "smtp-user", Encryption: MailEncryptionNone}); err == nil {
		t.Fatal("expected plaintext authenticated SMTP to be rejected in production")
	}

	if err := normalizeMailConfig("production", &MailConfig{Username: "smtp-user", Encryption: MailEncryptionStartTLS}); err != nil {
		t.Fatalf("unexpected error for starttls in production: %v", err)
	}
}
<%- end%>
<%- if .Features.Backend.Auth%>

func TestNormalizeAuthConfigRejectsUnsafeProductionSecrets(t *testing.T) {
	tests := []AuthConfig{
		{JWTAccessSecret: "short", JWTRefreshSecret: "also-short"},
		{JWTAccessSecret: "same-secret-that-is-at-least-32-bytes", JWTRefreshSecret: "same-secret-that-is-at-least-32-bytes"},
		{JWTAccessSecret: "super-secret-access-key-change-me", JWTRefreshSecret: "different-secret-that-is-at-least-32"},
		{JWTAccessSecret: "local-access-secret-change-me", JWTRefreshSecret: "local-refresh-secret-change-me-too"},
	}

	if err := normalizeAuthConfig("staging", &AuthConfig{}); err == nil {
		t.Fatal("expected non-development environment to reject unsafe secrets")
	}

	for _, auth := range tests {
		auth.FrontendURL = "https://app.example.com"

		if err := normalizeAuthConfig("production", &auth); err == nil {
			t.Fatalf("expected rejection for %+v", auth)
		}
	}
}

func TestProductionSecretErrorsDoNotExposeValues(t *testing.T) {
	const secret = "placeholder-secret-value-that-must-not-leak"

	auth := AuthConfig{
		FrontendURL:      "https://app.example.com",
		JWTAccessSecret:  secret,
		JWTRefreshSecret: "valid-refresh-secret-that-is-long-enough",
	}

	err := normalizeAuthConfig("production", &auth)
	if err == nil {
		t.Fatal("expected unsafe production secret error")
	}

	if strings.Contains(err.Error(), secret) {
		t.Fatal("validation error exposed a secret value")
	}
}
<%- end%>
<%- if .Features.Backend.Database%>

func TestValidateConfigRequiresProductionDatabasePassword(t *testing.T) {
	cfg := Config{
		App:      AppConfig{Port: "8080", Environment: "production"},
		Database: DatabaseConfig{Host: "db", Port: 3306, User: "app", Name: "app"},
<%- if .Features.HasRedisQueue%>
		Redis:    RedisConfig{Address: "redis:6379"},
<%- end%>
<%- if .Features.HasQueue%>
		Queue:    QueueConfig{Queues: map[string]int{"default": 1}},
<%- end%>
	}

	err := validateConfig(&cfg)
	if err == nil || !strings.Contains(err.Error(), "DATABASE_PASSWORD") {
		t.Fatalf("error = %v, want missing DATABASE_PASSWORD error", err)
	}
}

func TestNormalizeDatabaseConfigDefaultsAndValidation(t *testing.T) {
	cfg := DatabaseConfig{}
	if err := normalizeDatabaseConfig(&cfg); err != nil {
		t.Fatal(err)
	}

	if cfg.MaxOpenConns != 20 || cfg.MaxIdleConns != 20 || cfg.ConnMaxLifetime != 5*time.Minute || cfg.ConnMaxIdleTime != time.Minute {
		t.Fatalf("unexpected database pool defaults: %+v", cfg)
	}

	invalid := []struct {
		name string
		cfg  DatabaseConfig
	}{
		{name: "negative max open", cfg: DatabaseConfig{MaxOpenConns: -1}},
		{name: "idle exceeds open", cfg: DatabaseConfig{MaxOpenConns: 10, MaxIdleConns: 11}},
		{name: "idle time exceeds lifetime", cfg: DatabaseConfig{ConnMaxLifetime: time.Minute, ConnMaxIdleTime: 2 * time.Minute}},
		{name: "invalid tls mode", cfg: DatabaseConfig{TLS: "required"}},
	}

	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			cfg := test.cfg
			if err := normalizeDatabaseConfig(&cfg); err == nil {
				t.Fatalf("expected validation error for %+v", cfg)
			}
		})
	}
}
<%- end%>
`

const backendCORSMiddlewareGoTmpl = `package middleware

import "net/http"

func CORS(allowedOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := w.Header()
			header.Add("Vary", "Origin")

			allowed := allowedOrigin != "" && r.Header.Get("Origin") == allowedOrigin
			if allowed {
				header.Set("Access-Control-Allow-Origin", allowedOrigin)
				header.Set("Access-Control-Allow-Credentials", "true")
				header.Set("Access-Control-Expose-Headers", "X-Request-ID")
			}

			if r.Method != http.MethodOptions || r.Header.Get("Access-Control-Request-Method") == "" {
				next.ServeHTTP(w, r)
				return
			}

			if allowed {
				header.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
<%- if .Features.Backend.Auth%>
				header.Set("Access-Control-Allow-Headers", "Content-Type, "+CSRFHeaderName)
<%- else%>
				header.Set("Access-Control-Allow-Headers", "Content-Type")
<%- end%>
				header.Set("Access-Control-Max-Age", "600")
			}

			w.WriteHeader(http.StatusNoContent)
		})
	}
}
`

const backendRouterGoTmpl = `package router

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
<%- if .Features.Backend.Auth%>
	"strconv"
<%- end%>
	"time"

<%if .Features.Backend.Auth%>
	"<%.Module%>/internal/adapter/http/handler"
<%- end%>
	"<%.Module%>/internal/adapter/http/middleware"
)

type ReadinessCheck func(context.Context) error

type Dependencies struct {
<%- if .Features.Backend.Auth%>
	Users          handler.UserService
	Auth           handler.AuthService
	Tokens         middleware.AccessTokenValidator
<%- end%>
	Logger         *slog.Logger
	Readiness      ReadinessCheck
<%- if .Features.Backend.Auth%>
	Cookies        handler.CookieConfig
<%- end%>
	FrontendURL    string
	TrustedProxies []netip.Prefix
}

func New(deps Dependencies) http.Handler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	mux := http.NewServeMux()
	registerHealthRoutes(mux, deps.Readiness)
<%- if .Features.Backend.Auth%>
	registerAPIRoutes(mux, deps, logger)
<%- else%>
	registerAPIRoutes(mux)
<%- end%>

	return middleware.Chain(
		mux,
		middleware.SecurityHeaders,
		middleware.CORS(deps.FrontendURL),
		middleware.RequestLogger(logger),
		middleware.Recover(logger),
		middleware.CrossOriginProtection(deps.FrontendURL),
		middleware.RejectEncodedBodies,
	)
}

func registerHealthRoutes(mux *http.ServeMux, readiness ReadinessCheck) {
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		writeStatusJSON(w, http.StatusOK, "ok")
	})

	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		if readiness != nil {
			readyCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()

			if err := readiness(readyCtx); err != nil {
				writeStatusJSON(w, http.StatusServiceUnavailable, "unavailable")
				return
			}
		}

		writeStatusJSON(w, http.StatusOK, "ok")
	})
}
<%- if .Features.Backend.Auth%>

func registerAPIRoutes(mux *http.ServeMux, deps Dependencies, logger *slog.Logger) {
	registerLimiter := middleware.NewRateLimiter(5, time.Minute, deps.TrustedProxies).Middleware
	authLimiter := middleware.NewRateLimiter(20, time.Minute, deps.TrustedProxies).Middleware
	sensitiveUserLimiter := middleware.NewRateLimiter(10, time.Minute, deps.TrustedProxies).MiddlewareByKey(func(r *http.Request) string {
		if account, ok := middleware.UserFromContext(r.Context()); ok {
			return "user:" + strconv.Itoa(account.ID)
		}

		return ""
	})
	sessionRequired := func(next http.Handler) http.Handler {
		return middleware.Chain(next, middleware.CSRFProtect, middleware.JWTAuth(deps.Tokens, deps.Users, logger))
	}

	authHandler := handler.NewAuthHandler(deps.Auth, deps.Cookies, logger)
	mux.Handle("POST /api/auth/register", registerLimiter(http.HandlerFunc(authHandler.Register)))
	mux.Handle("POST /api/auth/login", authLimiter(http.HandlerFunc(authHandler.Login)))
	mux.Handle("POST /api/auth/refresh", authLimiter(middleware.CSRFProtect(http.HandlerFunc(authHandler.Refresh))))
	mux.Handle("POST /api/auth/logout", middleware.CSRFProtect(http.HandlerFunc(authHandler.Logout)))
	mux.Handle("POST /api/auth/verify-email", authLimiter(http.HandlerFunc(authHandler.VerifyEmail)))
	mux.Handle("POST /api/auth/resend-verification", registerLimiter(http.HandlerFunc(authHandler.ResendVerification)))

	mux.Handle("GET /api/auth/me", sessionRequired(http.HandlerFunc(authHandler.Me)))

	userHandler := handler.NewUserHandler(deps.Users, deps.Auth, deps.Cookies, logger)
	mux.Handle("PATCH /api/users/me", sessionRequired(http.HandlerFunc(userHandler.UpdateSelf)))
	mux.Handle("PUT /api/users/me/password", sessionRequired(sensitiveUserLimiter(http.HandlerFunc(userHandler.ChangePassword))))
	mux.Handle("DELETE /api/users/me", sessionRequired(sensitiveUserLimiter(http.HandlerFunc(userHandler.DeleteSelf))))

	adminOnly := func(h http.HandlerFunc) http.Handler {
		return middleware.Chain(h, sessionRequired, middleware.AdminOnly)
	}

	mux.Handle("GET /api/users", adminOnly(userHandler.GetUsers))
	mux.Handle("GET /api/users/{$}", adminOnly(userHandler.GetUsers))
	mux.Handle("POST /api/users", adminOnly(userHandler.CreateUser))
	mux.Handle("POST /api/users/{$}", adminOnly(userHandler.CreateUser))
	mux.Handle("GET /api/users/{id}", adminOnly(userHandler.GetUserByID))
	mux.Handle("PUT /api/users/{id}", adminOnly(userHandler.UpdateUser))
	mux.Handle("PUT /api/users/{id}/role", adminOnly(userHandler.ChangeRole))
	mux.Handle("DELETE /api/users/{id}", adminOnly(userHandler.DeleteUser))
}
<%- else%>

func registerAPIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		writeStatusJSON(w, http.StatusOK, "ok")
	})
}
<%- end%>

func writeStatusJSON(w http.ResponseWriter, status int, value string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": value})
}
`

const backendRouterTestGoTmpl = `package router

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
<%- if .Features.Backend.Auth%>
	"time"
<%- end%>

	"<%.Module%>/internal/adapter/http/middleware"
<%- if .Features.Backend.Auth%>
	appauth "<%.Module%>/internal/auth"
	"<%.Module%>/internal/user"
<%- end%>
)
<%- if .Features.Backend.Auth%>

type usersFake struct {
	verified     time.Time
	getByIDCalls int
}

func (*usersFake) Create(context.Context, *user.User) error { return nil }
func (u *usersFake) List(_ context.Context, opts user.ListOptions) (user.ListResult, error) {
	result := user.ListResult{
		Users: []*user.User{{ID: 2, Role: user.RoleUser, EmailVerifiedAt: &u.verified}},
	}

	if opts.IncludeTotal {
		total := int64(1)
		result.Total = &total
	}

	return result, nil
}
func (u *usersFake) GetByID(_ context.Context, id int) (*user.User, error) {
	u.getByIDCalls++

	role := user.Role(user.RoleUser)
	if id == 1 {
		role = user.RoleAdmin
	}

	return &user.User{
		ID: id, Username: "user_name", Email: "user@example.com", Role: role,
		TokenVersion: 1, EmailVerifiedAt: &u.verified,
	}, nil
}
func (*usersFake) UpdateProfile(_ context.Context, id int, username, email string) (*user.User, error) {
	return &user.User{ID: id, Username: username, Email: email}, nil
}
func (*usersFake) ChangePassword(context.Context, int, string, string) error { return nil }
func (*usersFake) ChangeRole(context.Context, int, int, string) error        { return nil }
func (*usersFake) Delete(context.Context, int, int) error                    { return nil }
func (*usersFake) DeleteSelf(context.Context, int, string) error             { return nil }

type authFake struct{}

func (authFake) Register(context.Context, *user.User) error { return nil }
func (authFake) Login(context.Context, string, string) (*appauth.Tokens, error) {
	now := time.Now()

	return &appauth.Tokens{
		AccessToken: "access", AccessExpiresAt: now.Add(time.Minute),
		RefreshToken: "refresh", RefreshExpiresAt: now.Add(time.Hour),
	}, nil
}
func (authFake) Refresh(context.Context, string) (*appauth.Tokens, error) { return nil, nil }
func (authFake) Logout(context.Context, string) error                     { return nil }
func (authFake) VerifyEmail(context.Context, string) error                { return nil }
func (authFake) ResendVerification(context.Context, string) error         { return nil }
func (authFake) SendVerificationForUser(context.Context, int) error       { return nil }
func (authFake) Me(context.Context, int) (*user.User, error)              { return nil, nil }

type tokensFake struct{}

func (tokensFake) ValidateAccessToken(token string) (appauth.Claims, error) {
	if token == "admin" {
		return appauth.Claims{UserID: 1, TokenVersion: 1}, nil
	}

	return appauth.Claims{UserID: 2, TokenVersion: 1}, nil
}

func newTestHandler(readiness ReadinessCheck) http.Handler {
	return New(Dependencies{
		Users:     &usersFake{verified: time.Now()},
		Auth:      authFake{},
		Tokens:    tokensFake{},
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Readiness: readiness,
	})
}

func addSession(r *http.Request, accessToken string) {
	r.AddCookie(&http.Cookie{Name: middleware.AccessCookieName, Value: accessToken})
	r.AddCookie(&http.Cookie{Name: middleware.CSRFCookieName, Value: "csrf"})
	r.Header.Set(middleware.CSRFHeaderName, "csrf")
}

func TestSessionRoutesRejectMissingCSRFToken(t *testing.T) {
	users := &usersFake{verified: time.Now()}
	h := New(Dependencies{
		Users:  users,
		Auth:   authFake{},
		Tokens: tokensFake{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	request := httptest.NewRequest(http.MethodPatch, "/api/users/me", bytes.NewBufferString(` + "`" + `{"username":"new_name"}` + "`" + `))
	request.Header.Set("Content-Type", "application/json")
	addSession(request, "user")
	request.Header.Del(middleware.CSRFHeaderName)

	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}

	if users.getByIDCalls != 0 {
		t.Fatalf("expected CSRF rejection before DB lookup, got %d GetByID calls", users.getByIDCalls)
	}
}

func TestUserRouteAuthorizationMatrix(t *testing.T) {
	h := newTestHandler(nil)

	tests := []struct {
		name   string
		method string
		path   string
		token  string
		body   string
		want   int
	}{
		{"logout without csrf token", http.MethodPost, "/api/auth/logout", "", "", http.StatusForbidden},
		{"logout", http.MethodPost, "/api/auth/logout", "user", "", http.StatusOK},
		{"anonymous admin list", http.MethodGet, "/api/users", "", "", http.StatusUnauthorized},
		{"normal user admin list", http.MethodGet, "/api/users", "user", "", http.StatusForbidden},
		{"admin list", http.MethodGet, "/api/users", "admin", "", http.StatusOK},
		{"admin list with trailing slash", http.MethodGet, "/api/users/", "admin", "", http.StatusOK},
		{"admin get by id", http.MethodGet, "/api/users/2", "admin", "", http.StatusOK},
		{"normal user self update", http.MethodPatch, "/api/users/me", "user", ` + "`" + `{"username":"new_name"}` + "`" + `, http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, bytes.NewBufferString(test.body))
			if test.token != "" {
				addSession(request, test.token)
			}

			if test.body != "" {
				request.Header.Set("Content-Type", "application/json")
			}

			recorder := httptest.NewRecorder()
			h.ServeHTTP(recorder, request)

			if recorder.Code != test.want {
				t.Fatalf("status = %d, want %d", recorder.Code, test.want)
			}
		})
	}
}
<%- else%>

func newTestHandler(readiness ReadinessCheck) http.Handler {
	return New(Dependencies{
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Readiness: readiness,
	})
}
<%- end%>

func TestHealthRoutes(t *testing.T) {
	okHandler := newTestHandler(func(context.Context) error { return nil })

	for _, path := range []string{"/health/live", "/health/ready"<%if not .Features.Backend.Auth%>, "/api/health"<%end%>} {
		rec := httptest.NewRecorder()
		okHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", path, rec.Code, http.StatusOK)
		}
	}

	unreadyHandler := newTestHandler(func(context.Context) error { return errors.New("db down") })
	rec := httptest.NewRecorder()
	unreadyHandler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("/health/ready status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func TestCompressedRequestBodiesAreRejected(t *testing.T) {
	h := newTestHandler(nil)

	for _, encoding := range []string{"br", "zstd", "gzip", "deflate", "gzip, br"} {
		t.Run(encoding, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/health/live", bytes.NewBufferString("{}"))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Content-Encoding", encoding)

			recorder := httptest.NewRecorder()
			h.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusUnsupportedMediaType {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnsupportedMediaType)
			}
		})
	}
}

func TestHandlerPanicReturnsServerError(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := middleware.Recover(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	for range 2 {
		recorder := httptest.NewRecorder()
		h.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))

		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
		}
	}
}
`

const backendJobsGoTmpl = `package jobs

const (
	TypeDemoLog = "demo:log"
<%- if .Features.Backend.Auth%>
	TypeCleanupRefreshToken = "auth:cleanup-refresh-tokens"
<%- end%>
)

type DemoLog struct {
	Message string ` + "`json:\"message\"`" + `
}

func (DemoLog) Type() string   { return TypeDemoLog }
func (j DemoLog) Payload() any { return j }
<%- if .Features.Backend.Auth%>

type CleanupRefreshTokens struct{}

func (CleanupRefreshTokens) Type() string   { return TypeCleanupRefreshToken }
func (j CleanupRefreshTokens) Payload() any { return j }
<%- end%>
`

const backendJobsHandlersGoTmpl = `package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
<%- if .Features.Backend.Auth%>
	"time"
<%- end%>

<%if .Features.Backend.Auth -%>
	"<%.Module%>/internal/auth"
<%end -%>
<%if .Features.Backend.Mail -%>
	appmail "<%.Module%>/internal/mail"
<%end -%>
	"<%.Module%>/internal/queue"
)

func RegisterHandlers(registry *queue.HandlerRegistry<%if .Features.Backend.Auth%>, maintenance *auth.MaintenanceService<%end%><%if .Features.Backend.Mail%>, mailTransport appmail.Transport<%end%>, logger *slog.Logger) error {
	if err := registry.Register(TypeDemoLog, func(ctx context.Context, payload json.RawMessage) error {
		var job DemoLog
		if err := json.Unmarshal(payload, &job); err != nil {
			return fmt.Errorf("decode demo log job: %w", err)
		}

		logger.InfoContext(ctx, "demo job", "message", job.Message)

		return nil
	}); err != nil {
		return err
	}
<%- if .Features.Backend.Auth%>

	if err := registry.Register(TypeCleanupRefreshToken, func(ctx context.Context, payload json.RawMessage) error {
		var job CleanupRefreshTokens
		if err := json.Unmarshal(payload, &job); err != nil {
			return fmt.Errorf("decode cleanup refresh tokens job: %w", err)
		}

		deleted, err := maintenance.CleanupRefreshTokens(ctx, time.Now())
		if err != nil {
			return err
		}

		logger.InfoContext(ctx, "deleted expired or revoked refresh tokens", "count", deleted)

		return nil
	}); err != nil {
		return err
	}
<%- end%>
<%- if .Features.Backend.Mail%>

	if err := registry.Register(appmail.TypeSend, func(ctx context.Context, payload json.RawMessage) error {
		var job appmail.SendJob
		if err := json.Unmarshal(payload, &job); err != nil {
			return fmt.Errorf("decode send mail job: %w", err)
		}

		if mailTransport == nil {
			return fmt.Errorf("mail transport is not configured")
		}

		return mailTransport.Send(ctx, job.Message)
	}); err != nil {
		return err
	}
<%- end%>

	return nil
}
`

const backendJobsHandlersTestGoTmpl = `package jobs

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
<%- if .Features.Backend.Auth%>
	"time"
<%- end%>

<%if .Features.Backend.Auth -%>
	"<%.Module%>/internal/auth"
<%end -%>
<%if .Features.Backend.Mail -%>
	appmail "<%.Module%>/internal/mail"
<%end -%>
	"<%.Module%>/internal/queue"
)
<%- if .Features.Backend.Auth%>

type maintenanceRepositoryFake struct{}

func (maintenanceRepositoryFake) DeleteExpiredOrRevokedRefreshTokens(context.Context, time.Time) (int64, error) {
	return 0, nil
}
<%- end%>
<%- if .Features.Backend.Mail%>

type mailTransportFake struct {
	message appmail.Message
}

func (f *mailTransportFake) Send(_ context.Context, message appmail.Message) error {
	f.message = message
	return nil
}
<%- end%>

func TestDemoHandlerRejectsMalformedPayload(t *testing.T) {
	registry := queue.NewHandlerRegistry()
	if err := RegisterHandlers(registry<%if .Features.Backend.Auth%>, auth.NewMaintenanceService(maintenanceRepositoryFake{})<%end%><%if .Features.Backend.Mail%>, &mailTransportFake{}<%end%>, slog.Default()); err != nil {
		t.Fatal(err)
	}

	handler := registry.Handlers()[TypeDemoLog]
	if err := handler(context.Background(), json.RawMessage("{")); err == nil {
		t.Fatal("expected malformed payload error")
	}
}
<%- if .Features.Backend.Mail%>

func TestMailHandlerForwardsRenderedMessage(t *testing.T) {
	transport := &mailTransportFake{}

	registry := queue.NewHandlerRegistry()
	if err := RegisterHandlers(registry<%if .Features.Backend.Auth%>, auth.NewMaintenanceService(maintenanceRepositoryFake{})<%end%>, transport, slog.Default()); err != nil {
		t.Fatal(err)
	}

	payload, err := json.Marshal(appmail.SendJob{Message: appmail.Message{
		Envelope: appmail.Envelope{Subject: "Welcome"},
		Content:  appmail.Content{Text: "Hello"},
	}})
	if err != nil {
		t.Fatal(err)
	}

	if err := registry.Handlers()[appmail.TypeSend](context.Background(), payload); err != nil {
		t.Fatal(err)
	}

	if transport.message.Envelope.Subject != "Welcome" || transport.message.Content.Text != "Hello" {
		t.Fatalf("unexpected message: %+v", transport.message)
	}
}
<%- end%>
`

const backendVerificationNotifierGoTmpl = `package jobs

import (
	"context"
	"log/slog"
	"net/url"

	appmail "<%.Module%>/internal/mail"
	"<%.Module%>/internal/user"
)

type VerificationNotifier struct {
	mailer      *appmail.Mailer
	frontendURL string
	logger      *slog.Logger
}

func NewVerificationNotifier(mailer *appmail.Mailer, frontendURL string, logger *slog.Logger) *VerificationNotifier {
	return &VerificationNotifier{mailer: mailer, frontendURL: frontendURL, logger: logger}
}

func (n *VerificationNotifier) NotifyVerification(ctx context.Context, account user.User, token string) error {
	mailable := appmail.EmailVerification{
		Username: account.Username,
		Email:    account.Email,
		URL:      n.frontendURL + "/verify-email#token=" + url.QueryEscape(token),
	}
<%- if .Features.HasQueue%>

	if _, err := n.mailer.Queue(ctx, mailable, appmail.QueueOptions{}); err != nil {
		n.logger.WarnContext(ctx, "queue email verification failed", "user_id", account.ID, "error", err)
		return err
	}
<%- else%>

	if err := n.mailer.Send(ctx, mailable); err != nil {
		n.logger.WarnContext(ctx, "send email verification failed", "user_id", account.ID, "error", err)
		return err
	}
<%- end%>

	return nil
}
`

const backendVerificationNotifierTestGoTmpl = `package jobs

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	appmail "<%.Module%>/internal/mail"
	"<%.Module%>/internal/user"
)
<%- if .Features.HasQueue%>

type verificationDispatcherFake struct {
	message appmail.Message
}

func (d *verificationDispatcherFake) DispatchMessage(_ context.Context, job appmail.SendJob, _ appmail.QueueOptions) (*appmail.QueuedMessageInfo, error) {
	d.message = job.Message
	return &appmail.QueuedMessageInfo{}, nil
}
<%- else%>

type verificationTransportFake struct {
	message appmail.Message
}

func (f *verificationTransportFake) Send(_ context.Context, message appmail.Message) error {
	f.message = message
	return nil
}
<%- end%>

func TestVerificationNotifierLinksToFrontend(t *testing.T) {
<%- if .Features.HasQueue%>
	sink := &verificationDispatcherFake{}
	mailer := appmail.NewMailer(appmail.Address{Address: "hello@example.com"}, nil, sink)
<%- else%>
	sink := &verificationTransportFake{}
	mailer := appmail.NewMailer(appmail.Address{Address: "hello@example.com"}, sink, nil)
<%- end%>
	notifier := NewVerificationNotifier(mailer, "https://app.example.com", slog.New(slog.DiscardHandler))

	account := user.User{ID: 1, Username: "rifki", Email: "rifki@example.com"}
	if err := notifier.NotifyVerification(context.Background(), account, "to+ken"); err != nil {
		t.Fatal(err)
	}

	const link = "https://app.example.com/verify-email#token=to%2Bken"
	if !strings.Contains(sink.message.Content.Text, link) || !strings.Contains(sink.message.Content.HTML, link) {
		t.Fatalf("verification content does not link to the frontend: %+v", sink.message.Content)
	}
}
`

const backendWelcomeNotifierGoTmpl = `package jobs

import (
	"context"
	"log/slog"

	appmail "<%.Module%>/internal/mail"
	"<%.Module%>/internal/user"
)

type WelcomeNotifier struct {
	mailer *appmail.Mailer
	logger *slog.Logger
}

func NewWelcomeNotifier(mailer *appmail.Mailer, logger *slog.Logger) *WelcomeNotifier {
	return &WelcomeNotifier{mailer: mailer, logger: logger}
}

func (n *WelcomeNotifier) NotifyWelcome(ctx context.Context, account user.User) error {
	mailable := appmail.Welcome{
		Username: account.Username,
		Email:    account.Email,
	}
<%- if .Features.HasQueue%>

	if _, err := n.mailer.Queue(ctx, mailable, appmail.QueueOptions{}); err != nil {
		n.logger.WarnContext(ctx, "queue welcome email failed", "user_id", account.ID, "error", err)
		return err
	}
<%- else%>

	if err := n.mailer.Send(ctx, mailable); err != nil {
		n.logger.WarnContext(ctx, "send welcome email failed", "user_id", account.ID, "error", err)
		return err
	}
<%- end%>

	return nil
}
`

const backendWelcomeNotifierTestGoTmpl = `package jobs

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	appmail "<%.Module%>/internal/mail"
	"<%.Module%>/internal/user"
)
<%- if .Features.HasQueue%>

type failingMailDispatcher struct{}

func (failingMailDispatcher) DispatchMessage(context.Context, appmail.SendJob, appmail.QueueOptions) (*appmail.QueuedMessageInfo, error) {
	return nil, errors.New("queue unavailable")
}
<%- else%>

type failingMailTransport struct{}

func (failingMailTransport) Send(context.Context, appmail.Message) error {
	return errors.New("smtp unavailable")
}
<%- end%>

func TestWelcomeNotifierReturnsDeliveryErrors(t *testing.T) {
	mailer := appmail.NewMailer(
		appmail.Address{Address: "hello@example.com"},
<%- if .Features.HasQueue%>
		nil,
		failingMailDispatcher{},
<%- else%>
		failingMailTransport{},
		nil,
<%- end%>
	)

	notifier := NewWelcomeNotifier(mailer, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := notifier.NotifyWelcome(context.Background(), user.User{
		ID: 42, Username: "rifki", Email: "rifki@example.com",
	}); err == nil {
		t.Fatal("expected delivery error")
	}
}
`
