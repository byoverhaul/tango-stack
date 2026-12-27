package scaffold

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// TanStackCLIVersion pins @tanstack/cli so upstream CLI changes cannot break
	// project generation unexpectedly.
	TanStackCLIVersion = "0.73.7"

	tanStackCLITimeout = 2 * time.Minute
)

func tanStackCLIArgs(frontendDir string, f Features) []string {
	args := []string{
		"@tanstack/cli@" + TanStackCLIVersion,
		"create",
		"frontend",
		"--target-dir", frontendDir,
		"--package-manager", "bun",
		"--deployment", "nitro",
		"--no-examples",
		"--no-git",
		"--no-install",
		"--no-intent",
		"--non-interactive",
		"-y",
	}

	if f.UseBlankTanStack() {
		args = append(args, "--blank", "--no-toolchain")
		return args
	}

	if f.Frontend.Biome {
		args = append(args, "--toolchain", "biome")
	} else {
		args = append(args, "--no-toolchain")
	}

	if addons := f.TanStackCLIAddons(); len(addons) > 0 {
		args = append(args, "--add-ons", strings.Join(addons, ","))
	}

	return args
}

func generateFrontend(ctx context.Context, project string, options Options) error {
	bunxPath, err := exec.LookPath("bunx")
	if err != nil {
		return fmt.Errorf("bunx is required to scaffold the TanStack Start frontend (install Bun from https://bun.sh): %w", err)
	}

	frontendDir := filepath.Join(project, "frontend")

	runCtx, cancel := context.WithTimeout(ctx, tanStackCLITimeout)
	defer cancel()

	args := tanStackCLIArgs(frontendDir, options.Features)
	command := exec.CommandContext(runCtx, bunxPath, args...)
	command.Dir = project
	// Bind stdin to /dev/null so an unexpected upstream prompt fails fast
	// instead of hanging CI or non-interactive terminals.
	command.Stdin = nil

	output, err := command.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail != "" {
			return fmt.Errorf("generate frontend with @tanstack/cli@%s: %w: %s", TanStackCLIVersion, err, detail)
		}

		return fmt.Errorf("generate frontend with @tanstack/cli@%s: %w", TanStackCLIVersion, err)
	}

	if err := verifyTanStackContract(frontendDir); err != nil {
		return err
	}

	if err := patchFrontendPackageJSON(frontendDir, options.Features); err != nil {
		return err
	}

	if err := patchFrontendViteConfig(frontendDir); err != nil {
		return err
	}

	if err := patchFrontendRootRoute(frontendDir); err != nil {
		return err
	}

	if options.Features.Frontend.Biome {
		if err := patchFrontendBiomeConfig(frontendDir); err != nil {
			return err
		}
	}

	return nil
}

func verifyTanStackContract(frontendDir string) error {
	required := []string{
		"package.json",
		"vite.config.ts",
		"tsconfig.json",
		filepath.Join("src", "routes", "__root.tsx"),
	}

	for _, rel := range required {
		if _, err := os.Stat(filepath.Join(frontendDir, rel)); err != nil {
			return fmt.Errorf("@tanstack/cli@%s output missing expected file frontend/%s: %w", TanStackCLIVersion, filepath.ToSlash(rel), err)
		}
	}

	return nil
}

func patchFrontendPackageJSON(frontendDir string, f Features) error {
	pkgPath := filepath.Join(frontendDir, "package.json")

	raw, err := os.ReadFile(pkgPath)
	if err != nil {
		return fmt.Errorf("read frontend package.json: %w", err)
	}

	var pkg map[string]any
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return fmt.Errorf("parse frontend package.json: %w", err)
	}

	scripts := ensureStringMap(pkg, "scripts")
	scripts["generate-routes"] = "tsr generate"
	scripts["start"] = "bun .output/server/index.mjs"
	scripts["typecheck"] = "tsr generate && tsc --noEmit"

	if f.Frontend.Biome {
		scripts["lint"] = "biome lint ."
		scripts["format"] = "biome check --write ."
		scripts["check"] = "biome check ."
	}

	if f.Frontend.Vitest {
		scripts["test"] = "vitest run"
	}

	if f.Frontend.Playwright {
		scripts["test:e2e"] = "playwright test"
	}

	devDeps := ensureStringMap(pkg, "devDependencies")
	setIfMissing(devDeps, "@tanstack/router-cli", "^1.168.2")

	if f.Frontend.Vitest {
		setIfMissing(devDeps, "@testing-library/dom", "^10.4.2")
		setIfMissing(devDeps, "@testing-library/react", "^16.3.3")
		setIfMissing(devDeps, "jsdom", "^31.0.1")
		setIfMissing(devDeps, "vitest", "^5.1.2")
	}

	if f.Frontend.Playwright {
		setIfMissing(devDeps, "@playwright/test", "^1.65.1")
	}

	var trusted []string
	if existing, ok := pkg["trustedDependencies"].([]any); ok {
		for _, item := range existing {
			if name, ok := item.(string); ok {
				trusted = append(trusted, name)
			}
		}
	}

	for _, name := range []string{"esbuild", "lightningcss"} {
		if name == "lightningcss" && f.UseBlankTanStack() {
			continue
		}

		if !slices.Contains(trusted, name) {
			trusted = append(trusted, name)
		}
	}

	pkg["trustedDependencies"] = trusted

	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(pkg); err != nil {
		return fmt.Errorf("encode frontend package.json: %w", err)
	}

	return os.WriteFile(pkgPath, buf.Bytes(), 0o644)
}

func ensureStringMap(parent map[string]any, key string) map[string]any {
	if existing, ok := parent[key].(map[string]any); ok {
		return existing
	}

	created := map[string]any{}
	parent[key] = created

	return created
}

func setIfMissing(target map[string]any, key, value string) {
	if _, exists := target[key]; !exists {
		target[key] = value
	}
}

func patchFrontendViteConfig(frontendDir string) error {
	vitePath := filepath.Join(frontendDir, "vite.config.ts")

	return patchFile(vitePath, func(content string) string {
		if strings.Contains(content, "VITE_USE_POLLING") {
			return content
		}

		const serverBlock = `  server: {
    watch: {
      // Bind mounts can drop inotify events, so Docker development polls.
      usePolling: process.env.VITE_USE_POLLING === 'true',
      interval: 300,
    },
  },
`

		if strings.Contains(content, "defineConfig({\n") {
			return strings.Replace(content, "defineConfig({\n", "defineConfig({\n"+serverBlock, 1)
		}

		return content
	})
}

func patchFrontendRootRoute(frontendDir string) error {
	rootPath := filepath.Join(frontendDir, "src", "routes", "__root.tsx")

	return patchFile(rootPath, func(content string) string {
		if !strings.Contains(content, "#/components/site-header") {
			const imports = "import { SiteHeader } from '#/components/site-header'\nimport { APP_NAME } from '#/lib/app'\n"
			if idx := strings.Index(content, "import appCss"); idx >= 0 {
				content = content[:idx] + imports + content[idx:]
			} else {
				content = imports + content
			}
		}

		content = strings.Replace(content, "title: 'TanStack Start Starter'", "title: APP_NAME", 1)
		content = strings.Replace(content, `title: "TanStack Start Starter"`, "title: APP_NAME", 1)

		if !strings.Contains(content, "<SiteHeader") {
			content = strings.Replace(content, "<body>\n        {children}", "<body>\n        <SiteHeader />\n        {children}", 1)
		}

		return content
	})
}

func patchFrontendBiomeConfig(frontendDir string) error {
	biomePath := filepath.Join(frontendDir, "biome.json")
	if _, err := os.Stat(biomePath); err != nil {
		return nil
	}

	raw, err := os.ReadFile(biomePath)
	if err != nil {
		return fmt.Errorf("read frontend biome.json: %w", err)
	}

	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return fmt.Errorf("parse frontend biome.json: %w", err)
	}

	// Align Biome formatting with @tanstack/cli's own generated TSX templates
	// (2-space indent, single quotes, optional semicolons) so `bun run check`
	// passes cleanly on fresh projects without manual reformatting.
	formatter := ensureStringMap(cfg, "formatter")
	formatter["indentStyle"] = "space"
	formatter["indentWidth"] = 2

	javascript := ensureStringMap(cfg, "javascript")
	jsFormatter := ensureStringMap(javascript, "formatter")
	jsFormatter["quoteStyle"] = "single"
	jsFormatter["semicolons"] = "asNeeded"

	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(cfg); err != nil {
		return fmt.Errorf("encode frontend biome.json: %w", err)
	}

	return os.WriteFile(biomePath, buf.Bytes(), 0o644)
}

func formatFrontendWithBiome(ctx context.Context, project string) error {
	frontendDir := filepath.Join(project, "frontend")
	if _, err := os.Stat(filepath.Join(frontendDir, "biome.json")); err != nil {
		return nil
	}

	bunxPath, err := exec.LookPath("bunx")
	if err != nil {
		return nil
	}

	version := readPackageDevDep(filepath.Join(frontendDir, "package.json"), "@biomejs/biome", "2.4.5")

	runCtx, cancel := context.WithTimeout(ctx, tanStackCLITimeout)
	defer cancel()

	command := exec.CommandContext(runCtx, bunxPath, "@biomejs/biome@"+version, "check", "--write", ".")
	command.Dir = frontendDir
	command.Stdin = nil

	if output, err := command.CombinedOutput(); err != nil {
		// Formatting is best-effort for safe fixes; keep going if only lint warnings remain.
		if _, statErr := os.Stat(filepath.Join(frontendDir, "package.json")); statErr != nil {
			return fmt.Errorf("format frontend with biome: %w: %s", err, strings.TrimSpace(string(output)))
		}
	}

	return nil
}

func readPackageDevDep(pkgPath, name, fallback string) string {
	raw, err := os.ReadFile(pkgPath)
	if err != nil {
		return fallback
	}

	var pkg struct {
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(raw, &pkg); err != nil {
		return fallback
	}

	if value := strings.TrimPrefix(strings.TrimSpace(pkg.DevDependencies[name]), "^"); value != "" {
		return value
	}

	return fallback
}
