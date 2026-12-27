package scaffold

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func generateWithFeatures(t *testing.T, name string, features Features) string {
	t.Helper()

	destination, err := Generate(Options{
		Name:      name,
		Module:    "github.com/acme/" + name + "/backend",
		Directory: t.TempDir(),
		Features:  features,
	})
	if err != nil {
		t.Fatal(err)
	}

	return destination
}

func read(t *testing.T, elements ...string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(elements...))
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

func assertExists(t *testing.T, elements ...string) {
	t.Helper()

	path := filepath.Join(elements...)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s to exist: %v", path, err)
	}
}

func assertNotExists(t *testing.T, elements ...string) {
	t.Helper()

	path := filepath.Join(elements...)
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("expected %s not to exist", path)
	}
}

func TestFeaturesResolveDependencies(t *testing.T) {
	t.Run("auth auto-enables query, tailwind, shadcn", func(t *testing.T) {
		resolved, notes, err := Features{
			Backend: BackendOptions{Auth: true},
		}.Resolve()
		if err != nil {
			t.Fatal(err)
		}

		if !resolved.Frontend.TanStack.Query || !resolved.Frontend.Tailwind || !resolved.Frontend.Shadcn {
			t.Fatalf("expected frontend auth dependencies to be auto-enabled: %+v", resolved)
		}

		if resolved.Backend.Framework != FrameworkNetHTTP || resolved.Backend.Database != DatabaseSQLite {
			t.Fatalf("expected default go-craft backend axes: %+v", resolved.Backend)
		}

		if len(notes) == 0 {
			t.Fatal("expected resolution notes")
		}
	})

	t.Run("scheduler auto-enables database queue when none selected", func(t *testing.T) {
		resolved, notes, err := Features{
			Backend: BackendOptions{Scheduler: true},
		}.Resolve()
		if err != nil {
			t.Fatal(err)
		}

		if resolved.Backend.Queue != QueueDatabase {
			t.Fatalf("expected database queue to be enabled: %+v", resolved)
		}

		if len(notes) != 1 {
			t.Fatalf("unexpected notes: %v", notes)
		}
	})

	t.Run("scheduler keeps redis queue when already selected", func(t *testing.T) {
		resolved, notes, err := Features{
			Backend: BackendOptions{Queue: QueueRedis, Scheduler: true},
		}.Resolve()
		if err != nil {
			t.Fatal(err)
		}

		if resolved.Backend.Queue != QueueRedis {
			t.Fatalf("unexpected resolved features: %+v", resolved)
		}

		if len(notes) != 0 {
			t.Fatalf("expected no auto-enable notes, got %v", notes)
		}
	})

	t.Run("shadcn auto-enables tailwind", func(t *testing.T) {
		resolved, notes, err := Features{
			Frontend: FrontendOptions{Shadcn: true},
		}.Resolve()
		if err != nil {
			t.Fatal(err)
		}

		if !resolved.Frontend.Tailwind || len(notes) != 1 {
			t.Fatalf("unexpected resolution: %+v, notes=%v", resolved, notes)
		}
	})

	t.Run("invalid backend drivers are rejected", func(t *testing.T) {
		for _, features := range []Features{
			{Backend: BackendOptions{Framework: "chi"}},
			{Backend: BackendOptions{Database: "oracle"}},
			{Backend: BackendOptions{Queue: "sqs"}},
			{Backend: BackendOptions{Search: "solr"}},
		} {
			if _, _, err := features.Resolve(); err == nil {
				t.Fatalf("expected invalid features error for %+v", features.Backend)
			}
		}
	})
}

func TestGenerateReplacesEveryPlaceholder(t *testing.T) {
	project := generateWithFeatures(t, "my-app", FullFeatures())

	err := filepath.WalkDir(project, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		content := read(t, path)
		if strings.Contains(content, "__TANGO_") || strings.Contains(content, "__GO_CRAFT_") || strings.Contains(content, "golang-clean-architecture") {
			t.Errorf("%s still contains template placeholders", path)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{
		"backend/go.mod":                          "module github.com/acme/my-app/backend\n",
		"backend/.go-craft.json":                  `"auth_transport": "cookie"`,
		"backend/AGENTS.md":                       "docs/fullstack-contract.md",
		"backend/docs/ARCHITECTURE.md":            "Clean Architecture",
		"backend/docs/specs/identity-and-auth.md": "my-app_access",
		"docs/fullstack-contract.md":              "my-app_csrf",
		"docker-compose.yml":                      "name: my-app\n",
		"frontend/.cta.json":                      `"nitro"`,
		"frontend/vite.config.ts":                 "VITE_USE_POLLING",
		"frontend/src/routes/__root.tsx":          "<SiteHeader />",
		"frontend/src/lib/app.ts":                 "'My App'",
		"frontend/src/lib/api.ts":                 "'my-app_csrf'",
		"frontend/src/lib/utils.ts":               "twMerge",
		"frontend/vitest.config.ts":               "environment: 'jsdom'",
		"backend/configs/config.yaml":             "issuer: my-app\n",
	} {
		if !strings.Contains(read(t, project, path), want) {
			t.Errorf("%s does not contain %q", path, want)
		}
	}

	assertNotExists(t, project, "backend", "docker-compose.yml")
	assertNotExists(t, project, "backend", ".github")
	assertNotExists(t, project, "backend", ".env.example")
}

func TestGenerateMinimalExcludesOptionalTools(t *testing.T) {
	project := generateWithFeatures(t, "demo", MinimalFeatures())

	assertExists(t, project, "backend", "go.mod")
	assertExists(t, project, "backend", ".go-craft.json")
	assertExists(t, project, "backend", "cmd", "app", "serve.go")
	assertExists(t, project, "backend", "AGENTS.md")
	assertExists(t, project, "backend", "docs", "ARCHITECTURE.md")
	assertExists(t, project, "backend", "docs", "specs", "identity-and-auth.md")
	assertExists(t, project, "docs", "fullstack-contract.md")
	assertExists(t, project, "frontend", "package.json")
	assertExists(t, project, "frontend", ".cta.json")
	assertExists(t, project, "frontend", "src", "routes", "index.tsx")
	assertExists(t, project, "docker-compose.yml")

	assertNotExists(t, project, ".github")
	assertNotExists(t, project, "backend", "internal", "adapter", "queue")
	assertNotExists(t, project, "backend", "internal", "scheduler")
	assertNotExists(t, project, "backend", "internal", "adapter", "mysql")
	assertNotExists(t, project, "backend", "docs", "specs", "queue-and-scheduling.md")
	assertNotExists(t, project, "frontend", "biome.json")
	assertNotExists(t, project, "frontend", "components.json")
	assertNotExists(t, project, "frontend", "vitest.config.ts")
	assertNotExists(t, project, "frontend", "playwright.config.ts")
	assertNotExists(t, project, "frontend", "src", "features")
	assertNotExists(t, project, "frontend", "src", "integrations")

	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
		Scripts         map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal([]byte(read(t, project, "frontend", "package.json")), &pkg); err != nil {
		t.Fatal(err)
	}

	for _, forbidden := range []string{"@tanstack/react-query", "@tanstack/react-form", "tailwindcss", "lucide-react"} {
		if _, ok := pkg.Dependencies[forbidden]; ok {
			t.Errorf("minimal package.json unexpectedly includes %s", forbidden)
		}
	}

	for _, forbidden := range []string{"@biomejs/biome", "vitest", "@playwright/test", "@tanstack/react-devtools"} {
		if _, ok := pkg.DevDependencies[forbidden]; ok {
			t.Errorf("minimal package.json unexpectedly includes %s", forbidden)
		}
	}
}

func TestGenerateSelectedTanStackAddons(t *testing.T) {
	features := MinimalFeatures()
	features.Frontend.TanStack = TanStackOptions{
		Query:    true,
		Devtools: true,
		Form:     true,
		Table:    true,
		Store:    true,
	}
	features.Frontend.ExtraAddons = []string{"t3env"}
	features.Frontend.Tailwind = true
	features.Frontend.Biome = true
	features.Frontend.Vitest = true

	project := generateWithFeatures(t, "demo", features)

	assertExists(t, project, "frontend", ".cta.json")
	assertExists(t, project, "frontend", "biome.json")
	assertExists(t, project, "frontend", "vitest.config.ts")
	assertExists(t, project, "frontend", "src", "integrations", "tanstack-query", "root-provider.tsx")
	assertExists(t, project, "frontend", "src", "integrations", "tanstack-query", "devtools.tsx")

	pkgRaw := read(t, project, "frontend", "package.json")
	for _, want := range []string{
		"@tanstack/react-query",
		"@tanstack/react-devtools",
		"@tanstack/react-form",
		"@tanstack/react-table",
		"@tanstack/react-store",
		"@t3-oss/env-core",
		"tailwindcss",
		"@biomejs/biome",
		"vitest",
	} {
		if !strings.Contains(pkgRaw, want) {
			t.Errorf("package.json missing %q", want)
		}
	}
}

func TestGenerateCreatesUniqueSecrets(t *testing.T) {
	features := FullFeatures()
	first, second := generateWithFeatures(t, "demo", features), generateWithFeatures(t, "demo", features)
	secretKeys := features.SecretKeys()

	values := func(path string) []string {
		var secrets []string

		for line := range strings.Lines(read(t, path)) {
			key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
			if slices.Contains(secretKeys, key) {
				secrets = append(secrets, value)
			}
		}

		return secrets
	}

	secrets := append(values(filepath.Join(first, ".env")), values(filepath.Join(second, ".env"))...)
	slices.Sort(secrets)

	if len(secrets) != 6 || len(slices.Compact(secrets)) != 6 {
		t.Fatalf("secrets are missing or reused: %d values", len(secrets))
	}

	for _, value := range values(filepath.Join(first, ".env.example")) {
		if !strings.HasPrefix(value, "local-development") {
			t.Fatalf(".env.example contains a real secret")
		}
	}

	info, err := os.Stat(filepath.Join(first, ".env"))
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o600 {
		t.Fatalf(".env mode = %v", info.Mode().Perm())
	}
}

func TestGenerateRejectsInvalidOptions(t *testing.T) {
	const module = "example.com/demo"

	tests := []struct {
		name    string
		options Options
	}{
		{"empty name", Options{Module: module}},
		{"uppercase", Options{Name: "Demo", Module: module}},
		{"leading digit", Options{Name: "1demo", Module: module}},
		{"trailing hyphen", Options{Name: "demo-", Module: module}},
		{"path traversal", Options{Name: "../demo", Module: module}},
		{"too long", Options{Name: strings.Repeat("a", maxNameLength+1), Module: module}},
		{"module without a domain", Options{Name: "demo", Module: "demo/backend"}},
		{"malformed module", Options{Name: "demo", Module: "example.com/a b"}},
		{"invalid framework", Options{Name: "demo", Module: module, Features: Features{Backend: BackendOptions{Framework: "chi"}}}},
		{"invalid database", Options{Name: "demo", Module: module, Features: Features{Backend: BackendOptions{Database: "oracle"}}}},
		{"invalid queue", Options{Name: "demo", Module: module, Features: Features{Backend: BackendOptions{Queue: "sqs"}}}},
		{"invalid search", Options{Name: "demo", Module: module, Features: Features{Backend: BackendOptions{Search: "solr"}}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.options.Directory = t.TempDir()
			if _, err := Generate(tc.options); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestGenerateKeepsExistingDestination(t *testing.T) {
	parent := t.TempDir()

	existing := filepath.Join(parent, "demo", "keep.txt")
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(existing, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Generate(Options{Name: "demo", Module: "example.com/demo", Directory: parent}); err == nil {
		t.Fatal("expected an existing destination to be rejected")
	}

	if read(t, existing) != "mine" {
		t.Fatal("the existing destination was changed")
	}
}

func TestGenerateRemovesStagingDirectory(t *testing.T) {
	entries, err := os.ReadDir(filepath.Dir(generateWithFeatures(t, "demo", MinimalFeatures())))
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 {
		t.Fatalf("unexpected files beside the project: %v", entries)
	}
}

// Running tools inside the template leaves files that would ship to everyone.
func TestTemplateContainsNoLocalArtifacts(t *testing.T) {
	artifacts := []string{"node_modules", ".output", ".nitro", ".tanstack", ".env", "tmp", "test-results"}

	err := fs.WalkDir(templateFS, templateRoot, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && slices.Contains(artifacts, entry.Name()) {
			t.Errorf("remove %s from the template", path)
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGeneratedBackendMatrixPassesItsOwnTests(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles the generated backend")
	}

	matrix := []struct {
		name     string
		features Features
	}{
		{"minimal-nethttp-sqlite", MinimalFeatures()},
		{"full-nethttp-mysql", FullFeatures()},
		{
			"fiber-postgres-redis-scheduler",
			Features{Backend: BackendOptions{
				Framework: FrameworkFiber,
				Database:  DatabasePostgres,
				Queue:     QueueRedis,
				Scheduler: true,
				Auth:      true,
			}},
		},
		{
			"gin-sqlite-elasticsearch",
			Features{Backend: BackendOptions{
				Framework: FrameworkGin,
				Database:  DatabaseSQLite,
				Queue:     QueueNone,
				Search:    SearchElasticsearch,
			}},
		},
		{
			"echo-mysql-dbqueue",
			Features{Backend: BackendOptions{
				Framework: FrameworkEcho,
				Database:  DatabaseMySQL,
				Queue:     QueueDatabase,
			}},
		},
	}

	for _, tc := range matrix {
		t.Run(tc.name, func(t *testing.T) {
			backend := filepath.Join(generateWithFeatures(t, "demo", tc.features), "backend")

			for _, args := range [][]string{{"mod", "tidy"}, {"vet", "./..."}, {"test", "./..."}} {
				command := exec.CommandContext(t.Context(), "go", args...)
				command.Dir = backend

				if output, err := command.CombinedOutput(); err != nil {
					t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, output)
				}
			}
		})
	}
}
