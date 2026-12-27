// Package scaffold writes a new project by composing go-craft for the
// backend with the embedded monorepo and frontend templates.
package scaffold

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/mod/module"
)

//go:embed all:_template
var templateFS embed.FS

const (
	templateRoot = "_template"

	// Longer names would push generated lines past the formatter's line width.
	maxNameLength = 40
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

type Options struct {
	Name      string
	Module    string
	Directory string
	Features  Features
}

func ValidateName(name string) error {
	if len(name) > maxNameLength || !namePattern.MatchString(name) {
		return fmt.Errorf("a project name has at most %d lowercase letters, digits, and single hyphens, and starts with a letter", maxNameLength)
	}

	return nil
}

// Generate writes the project and returns its absolute path. The destination
// appears only when it is complete.
func Generate(options Options) (string, error) {
	return GenerateContext(context.Background(), options)
}

// GenerateContext writes the project using the supplied context and returns its
// absolute path. The destination appears only when it is complete.
func GenerateContext(ctx context.Context, options Options) (string, error) {
	if err := ValidateName(options.Name); err != nil {
		return "", err
	}

	if err := module.CheckPath(options.Module); err != nil {
		return "", fmt.Errorf("invalid Go module: %w", err)
	}

	resolved, _, err := options.Features.Resolve()
	if err != nil {
		return "", fmt.Errorf("invalid features: %w", err)
	}

	options.Features = resolved

	parent, err := filepath.Abs(options.Directory)
	if err != nil {
		return "", fmt.Errorf("resolve parent directory: %w", err)
	}

	destination := filepath.Join(parent, options.Name)
	if _, err := os.Lstat(destination); err == nil {
		return "", fmt.Errorf("destination already exists: %s", destination)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("inspect destination: %w", err)
	}

	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", fmt.Errorf("create parent directory: %w", err)
	}

	// Staging beside the destination keeps the final rename on one filesystem.
	staging, err := os.MkdirTemp(parent, ".tango-stack-")
	if err != nil {
		return "", fmt.Errorf("create staging directory: %w", err)
	}

	defer func() { _ = os.RemoveAll(staging) }()

	project := filepath.Join(staging, options.Name)
	if err := os.MkdirAll(project, 0o755); err != nil {
		return "", fmt.Errorf("create project staging directory: %w", err)
	}

	if err := generateBackend(ctx, project, options); err != nil {
		return "", err
	}

	if err := generateFrontend(ctx, project, options); err != nil {
		return "", err
	}

	if err := writeTemplate(project, options); err != nil {
		return "", fmt.Errorf("write template: %w", err)
	}

	if options.Features.Frontend.Biome {
		if err := formatFrontendWithBiome(ctx, project); err != nil {
			return "", err
		}
	}

	if err := writeEnvironment(project, options.Features); err != nil {
		return "", fmt.Errorf("write .env: %w", err)
	}

	if err := os.Rename(project, destination); err != nil {
		return "", fmt.Errorf("move project into place: %w", err)
	}

	return destination, nil
}

func writeTemplate(project string, options Options) error {
	data := renderData{
		Name:     options.Name,
		Title:    title(options.Name),
		Module:   options.Module,
		Features: options.Features,
	}

	rendered, err := dynamicFiles(data)
	if err != nil {
		return err
	}

	overridden := make(map[string]bool, len(rendered))
	for _, file := range rendered {
		overridden[file.path] = true
	}

	replacer := strings.NewReplacer(
		"__TANGO_MODULE__", options.Module,
		"__TANGO_NAME__", options.Name,
		"__TANGO_TITLE__", data.Title,
	)

	err = fs.WalkDir(templateFS, templateRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relative, err := filepath.Rel(templateRoot, filepath.FromSlash(path))
		if err != nil {
			return err
		}

		slashRel := filepath.ToSlash(relative)
		if !shouldInclude(slashRel, options.Features) {
			if entry.IsDir() {
				return fs.SkipDir
			}

			return nil
		}

		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(project, relative), 0o755)
		}

		if overridden[slashRel] {
			return nil
		}

		content, err := templateFS.ReadFile(path)
		if err != nil {
			return err
		}

		content = []byte(replacer.Replace(string(content)))

		return writeProjectFile(project, slashRel, content)
	})
	if err != nil {
		return err
	}

	for _, file := range rendered {
		if err := writeProjectFile(project, file.path, []byte(file.content)); err != nil {
			return err
		}
	}

	return nil
}

func writeProjectFile(project, slashRel string, content []byte) error {
	fullPath := filepath.Join(project, filepath.FromSlash(slashRel))
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return err
	}

	return os.WriteFile(fullPath, content, 0o644)
}

// writeEnvironment turns .env.example into a ready-to-use .env.
func writeEnvironment(project string, features Features) error {
	example, err := os.ReadFile(filepath.Join(project, ".env.example"))
	if err != nil {
		return err
	}

	lines := strings.Split(string(example), "\n")
	for _, key := range features.SecretKeys() {
		if err := setSecret(lines, key); err != nil {
			return err
		}
	}

	return os.WriteFile(filepath.Join(project, ".env"), []byte(strings.Join(lines, "\n")), 0o600)
}

func setSecret(lines []string, key string) error {
	for i, line := range lines {
		if !strings.HasPrefix(line, key+"=") {
			continue
		}

		secret := make([]byte, 32)
		_, _ = rand.Read(secret)
		lines[i] = key + "=" + hex.EncodeToString(secret)

		return nil
	}

	return fmt.Errorf("%s is missing from .env.example", key)
}

func title(name string) string {
	words := strings.Split(name, "-")
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}

	return strings.Join(words, " ")
}
