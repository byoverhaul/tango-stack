package scaffold

import "strings"

// shouldInclude reports whether a file or directory inside _template (using
// slash-separated relative paths) should be copied for the given features.
func shouldInclude(rel string, f Features) bool {
	if rel == "." || rel == "" {
		return true
	}

	if !f.Backend.CI && (rel == ".github" || strings.HasPrefix(rel, ".github/")) {
		return false
	}

	if strings.HasPrefix(rel, "frontend/") {
		return shouldIncludeFrontend(rel, f)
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
