package scaffold

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gocraft "github.com/rifkifajarramadhani/go-craft/pkg/scaffold"
)

func generateBackend(ctx context.Context, project string, options Options) error {
	backendStaging, err := os.MkdirTemp(filepath.Dir(project), ".go-craft-")
	if err != nil {
		return fmt.Errorf("create backend staging directory: %w", err)
	}

	defer func() { _ = os.RemoveAll(backendStaging) }()

	result, err := gocraft.Generate(ctx, gocraft.Options{
		Name:          options.Name,
		Module:        options.Module,
		Directory:     backendStaging,
		Framework:     string(options.Features.Backend.Framework),
		Database:      string(options.Features.Backend.Database),
		Queue:         string(options.Features.Backend.Queue),
		Search:        string(options.Features.Backend.Search),
		AuthTransport: "cookie",
		Scheduler:     options.Features.Backend.Scheduler,
		SkipTidy:      true,
	})
	if err != nil {
		return fmt.Errorf("generate backend with go-craft: %w", err)
	}

	for _, standalone := range []string{"docker-compose.yml", ".github", ".env.example"} {
		if err := os.RemoveAll(filepath.Join(result.Destination, standalone)); err != nil {
			return fmt.Errorf("remove standalone backend %s: %w", standalone, err)
		}
	}

	if err := adaptBackendForMonorepo(result.Destination); err != nil {
		return err
	}

	return os.Rename(result.Destination, filepath.Join(project, "backend"))
}

func adaptBackendForMonorepo(backendDir string) error {
	if err := patchFile(filepath.Join(backendDir, "Dockerfile"), func(content string) string {
		content = strings.Replace(content, "COPY go.mod go.sum ./", "COPY go.mod go.sum* ./", 1)
		content = strings.Replace(
			content,
			"RUN go mod download",
			"RUN if [ -f go.sum ]; then go mod download; else go mod tidy && go mod download; fi",
			1,
		)
		content = strings.Replace(
			content,
			"FROM alpine:3.25 AS production\n",
			"FROM alpine:3.25 AS production\nENV APP_ENVIRONMENT=production\n",
			1,
		)

		return content
	}); err != nil {
		return fmt.Errorf("adapt backend Dockerfile: %w", err)
	}

	if err := patchFile(filepath.Join(backendDir, "Makefile"), func(content string) string {
		content = strings.Replace(content, "-include .env", "-include ../.env", 1)
		content = strings.ReplaceAll(content, "docker compose exec server ", "docker compose exec server-dev ")

		return content
	}); err != nil {
		return fmt.Errorf("adapt backend Makefile: %w", err)
	}

	if err := patchFile(filepath.Join(backendDir, "AGENTS.md"), func(content string) string {
		const header = "> Monorepo context: This backend is part of a fullstack repository. Also follow the [root guide](../AGENTS.md) and [fullstack contract](../docs/fullstack-contract.md).\n\n"
		if strings.HasPrefix(content, header) {
			return content
		}

		return header + content
	}); err != nil {
		return fmt.Errorf("adapt backend AGENTS.md: %w", err)
	}

	return nil
}

func patchFile(path string, transform func(string) string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	return os.WriteFile(path, []byte(transform(string(raw))), 0o644)
}
