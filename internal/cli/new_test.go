package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func execute(args ...string) (string, error) {
	var out bytes.Buffer

	root := NewRootCommand()
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(&out)

	err := root.Execute()

	return out.String(), err
}

func TestNewRejectsIncompleteOrInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing name", []string{"--owner=acme"}, "project name is required"},
		{"missing module", []string{"demo"}, "pass --owner or --module"},
		{"invalid name", []string{"Demo", "--owner=acme"}, "project name"},
		{"invalid owner", []string{"demo", "--owner=acme/team"}, "GitHub owner"},
		{"owner and module", []string{"demo", "--owner=acme", "--module=example.com/demo"}, "none of the others can be"},
		{"invalid preset", []string{"demo", "--owner=acme", "--preset=enterprise"}, "unknown preset"},
		{"invalid framework", []string{"demo", "--owner=acme", "--framework=chi"}, "unknown framework"},
		{"invalid database", []string{"demo", "--owner=acme", "--database=oracle"}, "unknown database"},
		{"invalid search", []string{"demo", "--owner=acme", "--search=solr"}, "unknown search driver"},
		{"invalid tanstack tool", []string{"demo", "--owner=acme", "--tanstack=charts"}, "unknown TanStack tool"},
		{"invalid tanstack addon", []string{"demo", "--owner=acme", "--tanstack-addons=../evil"}, "invalid @tanstack/cli add-on id"},
		{"invalid frontend tool", []string{"demo", "--owner=acme", "--frontend=webpack"}, "unknown frontend tool"},
		{"invalid backend capability", []string{"demo", "--owner=acme", "--backend=kafka"}, "unknown backend capability"},
		{"invalid queue driver", []string{"demo", "--owner=acme", "--queue=sqs"}, "unknown queue driver"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			directory := t.TempDir()

			args := append([]string{"new", "--no-interaction", "--directory", directory}, tc.args...)
			if _, err := execute(args...); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.want)
			}

			entries, err := os.ReadDir(directory)
			if err != nil {
				t.Fatal(err)
			}

			if len(entries) != 0 {
				t.Fatalf("a failed command left files behind: %v", entries)
			}
		})
	}
}

func TestNewDefaultsToMinimalInNoInteractionMode(t *testing.T) {
	directory := t.TempDir()

	out, err := execute("new", "demo", "--owner=acme", "--no-interaction", "--skip-install", "--skip-git", "--directory", directory)
	if err != nil {
		t.Fatal(err)
	}

	goMod, err := os.ReadFile(filepath.Join(directory, "demo", "backend", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(string(goMod), "module github.com/acme/demo/backend\n") {
		t.Fatalf("unexpected go.mod:\n%s", goMod)
	}

	if !strings.Contains(string(goMod), "go-sqlite3/gormlite") {
		t.Fatalf("minimal go.mod should include sqlite:\n%s", goMod)
	}

	if !strings.Contains(out, "TanStack: core only") {
		t.Fatalf("expected minimal summary in output:\n%s", out)
	}

	if !strings.Contains(out, "docker compose --profile dev up") {
		t.Fatalf("output does not show the next step:\n%s", out)
	}
}

func TestNewSupportsCustomToolSelectionAndDependencyResolution(t *testing.T) {
	directory := t.TempDir()

	out, err := execute(
		"new", "demo",
		"--owner=acme",
		"--framework=gin",
		"--database=postgres",
		"--queue=redis",
		"--search=elasticsearch",
		"--tanstack=form,table,store",
		"--tanstack-addons=t3env",
		"--frontend=biome",
		"--backend=auth",
		"--no-interaction",
		"--skip-install",
		"--skip-git",
		"--directory", directory,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out, "Note: auth enabled") {
		t.Fatalf("expected auto-enabled dependency note:\n%s", out)
	}

	if !strings.Contains(out, "framework:gin") || !strings.Contains(out, "database:postgres") || !strings.Contains(out, "search:elasticsearch") {
		t.Fatalf("expected go-craft choices in summary:\n%s", out)
	}

	goMod, err := os.ReadFile(filepath.Join(directory, "demo", "backend", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"github.com/gin-gonic/gin", "gorm.io/driver/postgres", "github.com/hibiken/asynq", "github.com/elastic/go-elasticsearch/v9"} {
		if !strings.Contains(string(goMod), want) {
			t.Errorf("backend go.mod missing %q", want)
		}
	}

	pkg, err := os.ReadFile(filepath.Join(directory, "demo", "frontend", "package.json"))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"@tanstack/react-query", "@tanstack/react-form", "@tanstack/react-table", "@tanstack/react-store", "@t3-oss/env-core", "@biomejs/biome", "tailwind-merge"} {
		if !strings.Contains(string(pkg), want) {
			t.Errorf("package.json missing %q", want)
		}
	}
}

func TestNewSupportsFullPreset(t *testing.T) {
	directory := t.TempDir()

	out, err := execute("new", "demo", "--owner=acme", "--preset=full", "--no-interaction", "--skip-install", "--skip-git", "--directory", directory)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(directory, "demo", "frontend", ".cta.json")); err != nil {
		t.Fatalf("expected full preset to include @tanstack/cli .cta.json: %v", err)
	}

	if !strings.Contains(out, "database:mysql") || !strings.Contains(out, "queue:database") {
		t.Fatalf("expected full preset summary to list database:mysql and queue:database:\n%s", out)
	}
}

func TestInitGitSkipsExistingRepository(t *testing.T) {
	directory := t.TempDir()

	if err := initGit(t.Context(), directory); err != nil {
		t.Fatal(err)
	}

	if err := initGit(t.Context(), directory); err == nil {
		t.Fatal("expected an existing repository to be left alone")
	}
}

func TestSetupStepsIncludeTidyAndInstallUnlessSkipped(t *testing.T) {
	all := setupSteps(newOptions{})
	if len(all) != 3 || all[0].name != "create a Git repository" || all[1].name != "tidy backend modules" || all[2].name != "install frontend packages" {
		t.Fatalf("unexpected default setup steps: %+v", all)
	}

	skipped := setupSteps(newOptions{skipGit: true, skipInstall: true})
	if len(skipped) != 0 {
		t.Fatalf("expected no setup steps when skipped, got %d", len(skipped))
	}
}
