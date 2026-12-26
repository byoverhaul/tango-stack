package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type setupStep struct {
	name string
	run  func(ctx context.Context, destination string) error
}

func setupSteps(options newOptions) []setupStep {
	var steps []setupStep

	if !options.skipGit {
		steps = append(steps, setupStep{"create a Git repository", initGit})
	}

	if !options.skipInstall {
		steps = append(steps,
			setupStep{"tidy backend modules", tidyBackend},
			setupStep{"install frontend packages", installPackages},
		)
	}

	return steps
}

func initGit(ctx context.Context, destination string) error {
	if run(ctx, destination, "git", "rev-parse", "--is-inside-work-tree") == nil {
		return errors.New("the project is already inside a Git repository")
	}

	return run(ctx, destination, "git", "init", "--initial-branch=main")
}

func tidyBackend(ctx context.Context, destination string) error {
	return run(ctx, filepath.Join(destination, "backend"), "go", "mod", "tidy")
}

func installPackages(ctx context.Context, destination string) error {
	frontendDir := filepath.Join(destination, "frontend")
	if _, err := os.Stat(filepath.Join(frontendDir, "bun.lock")); err == nil {
		return run(ctx, frontendDir, "bun", "install", "--frozen-lockfile")
	}

	return run(ctx, frontendDir, "bun", "install")
}

func run(ctx context.Context, directory, name string, args ...string) error {
	command := exec.CommandContext(ctx, name, args...)
	command.Dir = directory

	output, err := command.CombinedOutput()
	if err == nil {
		return nil
	}

	if detail := bytes.TrimSpace(output); len(detail) > 0 {
		return fmt.Errorf("%w: %s", err, detail)
	}

	return err
}
