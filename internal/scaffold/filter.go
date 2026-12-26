package scaffold

import (
	"path"
	"strings"
)

// shouldInclude reports whether a file or directory inside _template (using
// slash-separated relative paths) should be copied for the given features.
func shouldInclude(rel string, f Features) bool {
	if rel == "." || rel == "" {
		return true
	}

	if !f.Backend.CI && (rel == ".github" || strings.HasPrefix(rel, ".github/")) {
		return false
	}

	if strings.HasPrefix(rel, "backend/") {
		return shouldIncludeBackend(rel, f)
	}

	if strings.HasPrefix(rel, "frontend/") {
		return shouldIncludeFrontend(rel, f)
	}

	return true
}

func shouldIncludeBackend(rel string, f Features) bool {
	if !f.Backend.Database {
		if rel == "backend/internal/adapter/database" ||
			strings.HasPrefix(rel, "backend/internal/adapter/database/") ||
			rel == "backend/internal/adapter/mysql" ||
			strings.HasPrefix(rel, "backend/internal/adapter/mysql/") ||
			rel == "backend/internal/bootstrap/mysql.go" {
			return false
		}
	}

	if !f.Backend.Auth {
		if containsAny(rel,
			"backend/internal/auth",
			"backend/internal/user",
			"backend/internal/clock",
			"backend/internal/adapter/jwt",
			"backend/internal/adapter/password",
			"backend/internal/adapter/mysql/identity",
			"backend/internal/adapter/http/dto",
			"backend/internal/adapter/http/handler",
		) {
			return false
		}

		switch rel {
		case "backend/internal/adapter/http/middleware/jwt_middleware.go",
			"backend/internal/adapter/http/middleware/jwt_middleware_test.go",
			"backend/internal/adapter/http/middleware/csrf_middleware.go",
			"backend/internal/adapter/http/middleware/csrf_middleware_test.go",
			"backend/internal/adapter/jobs/verification_notifier.go",
			"backend/internal/adapter/jobs/verification_notifier_test.go",
			"backend/internal/adapter/jobs/welcome_notifier.go",
			"backend/internal/adapter/jobs/welcome_notifier_test.go",
			"backend/internal/bootstrap/mysql.go",
			"backend/internal/bootstrap/server.go",
			"backend/docs/specs/glossary.md",
			"backend/docs/specs/identity-and-auth.md":
			return false
		}

		if strings.HasPrefix(rel, "backend/internal/adapter/mysql/migrations/") {
			base := path.Base(rel)
			if strings.HasPrefix(base, "000001_") ||
				strings.HasPrefix(base, "000002_") ||
				strings.HasPrefix(base, "000004_") ||
				strings.HasPrefix(base, "000005_") {
				return false
			}
		}
	}

	if !f.Backend.Mail {
		if rel == "backend/internal/mail" ||
			strings.HasPrefix(rel, "backend/internal/mail/") ||
			rel == "backend/internal/adapter/smtp" ||
			strings.HasPrefix(rel, "backend/internal/adapter/smtp/") ||
			rel == "backend/internal/adapter/queue/mail_dispatcher.go" {
			return false
		}
	}

	if !f.HasQueue() {
		if rel == "backend/internal/queue" ||
			strings.HasPrefix(rel, "backend/internal/queue/") ||
			rel == "backend/internal/adapter/queue" ||
			strings.HasPrefix(rel, "backend/internal/adapter/queue/") {
			return false
		}

		switch rel {
		case "backend/cmd/app/worker.go",
			"backend/cmd/app/queue.go",
			"backend/cmd/app/queue_test.go",
			"backend/cmd/app/all.go",
			"backend/.air.worker.toml",
			"backend/internal/adapter/jobs/jobs.go",
			"backend/internal/adapter/jobs/handlers.go",
			"backend/internal/adapter/jobs/handlers_test.go",
			"backend/internal/bootstrap/bootstrap.go":
			return false
		}

		if !f.Backend.Auth && (rel == "backend/internal/adapter/jobs" || strings.HasPrefix(rel, "backend/internal/adapter/jobs/")) {
			return false
		}
	}

	if f.HasQueue() && !f.HasRedisQueue() {
		switch rel {
		case "backend/internal/adapter/queue/asynq.go",
			"backend/internal/adapter/queue/asynq_test.go":
			return false
		}
	}

	if !f.HasDatabaseQueue() {
		switch rel {
		case "backend/internal/adapter/queue/database.go",
			"backend/internal/adapter/queue/database_models.go",
			"backend/internal/adapter/queue/database_reservation.go",
			"backend/internal/adapter/queue/database_test.go",
			"backend/internal/adapter/queue/database_integration_test.go":
			return false
		}

		if strings.HasPrefix(rel, "backend/internal/adapter/mysql/migrations/000003_") {
			return false
		}
	}

	if !f.Backend.Scheduler {
		if rel == "backend/internal/scheduler" ||
			strings.HasPrefix(rel, "backend/internal/scheduler/") ||
			rel == "backend/internal/adapter/cron" ||
			strings.HasPrefix(rel, "backend/internal/adapter/cron/") {
			return false
		}

		switch rel {
		case "backend/cmd/app/scheduler.go",
			"backend/cmd/app/schedule.go":
			return false
		}
	}

	if !f.HasQueue() && !f.Backend.Mail && !f.Backend.Scheduler && rel == "backend/docs/specs/queue-and-scheduling.md" {
		return false
	}

	if !f.HasBootstrap() && (rel == "backend/internal/bootstrap" || strings.HasPrefix(rel, "backend/internal/bootstrap/")) {
		return false
	}

	return true
}

func shouldIncludeFrontend(rel string, f Features) bool {
	if rel == "frontend/bun.lock" && !f.MatchesEmbeddedBunLock() {
		return false
	}

	if !f.Frontend.TanStack.Query {
		if rel == "frontend/src/integrations/tanstack-query" ||
			strings.HasPrefix(rel, "frontend/src/integrations/tanstack-query/") {
			return false
		}

		if !f.Frontend.TanStack.Form && !f.Frontend.TanStack.Table && !f.Frontend.TanStack.Store &&
			rel == "frontend/src/integrations" {
			return false
		}
	}

	if !f.Frontend.TanStack.Devtools && rel == "frontend/src/integrations/tanstack-query/devtools.tsx" {
		return false
	}

	if !f.Backend.Auth {
		if rel == "frontend/src/features" || strings.HasPrefix(rel, "frontend/src/features/") {
			return false
		}

		switch rel {
		case "frontend/src/routes/_authed.tsx",
			"frontend/src/routes/_authed.dashboard.tsx",
			"frontend/src/routes/login.tsx",
			"frontend/src/routes/register.tsx",
			"frontend/src/routes/verify-email.tsx",
			"frontend/src/components/form-field.tsx",
			"frontend/e2e/auth.spec.ts":
			return false
		}
	}

	if !f.Frontend.Shadcn {
		if rel == "frontend/components.json" ||
			rel == "frontend/src/components/ui" ||
			strings.HasPrefix(rel, "frontend/src/components/ui/") {
			return false
		}
	}

	if !f.Frontend.Biome {
		if rel == "frontend/biome.json" ||
			rel == "frontend/.vscode" ||
			strings.HasPrefix(rel, "frontend/.vscode/") {
			return false
		}
	}

	if !f.Frontend.Vitest {
		if strings.HasSuffix(rel, ".test.ts") || strings.HasSuffix(rel, ".test.tsx") {
			return false
		}
	}

	if !f.Frontend.Playwright {
		if rel == "frontend/playwright.config.ts" ||
			rel == "frontend/e2e" ||
			strings.HasPrefix(rel, "frontend/e2e/") {
			return false
		}
	}

	return true
}
