package logging

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"__TANGO_MODULE__/internal/config"
)

func TestLoggerWritesAndClosesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "app.log")

	logger, err := New(config.LoggingConfig{Level: "info", File: path, MaxSizeMB: 1, MaxBackups: 2, MaxAgeDays: 7})
	if err != nil {
		t.Fatal(err)
	}

	logger.Info("hello", "component", "test")

	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(content), `"msg":"hello"`) {
		t.Fatalf("log content = %s", content)
	}
}

func TestLoggerStdoutOnlyCreatesNoFile(t *testing.T) {
	logger, err := New(config.LoggingConfig{Level: "debug", File: ""})
	if err != nil {
		t.Fatal(err)
	}

	if logger.closer != nil {
		t.Fatal("expected nil file closer in stdout-only mode")
	}

	if err := logger.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRotatingFileRotatesBySizeAndPrunesBackupsAndAge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	unrelated := filepath.Join(dir, "keep.log")

	if err := os.WriteFile(unrelated, []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	current := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	staleBackup := filepath.Join(dir, "app-"+current.Add(-10*24*time.Hour).Format(backupTimeLayout)+".log")

	if err := os.WriteFile(staleBackup, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	writer, err := openRotatingFile(path, 20, 2, 7*24*time.Hour, func() time.Time {
		current = current.Add(time.Second)
		return current
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(staleBackup); !os.IsNotExist(err) {
		t.Fatalf("expected stale backup to be pruned on startup, err=%v", err)
	}

	for range 5 {
		if _, err := writer.Write([]byte("012345678901234\n")); err != nil {
			t.Fatal(err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	var (
		backupCount             int
		hasActive, hasUnrelated bool
	)

	for _, entry := range entries {
		switch {
		case entry.Name() == "app.log":
			hasActive = true
		case entry.Name() == "keep.log":
			hasUnrelated = true
		case strings.HasPrefix(entry.Name(), "app-") && strings.HasSuffix(entry.Name(), ".log"):
			backupCount++
		}
	}

	if !hasActive || !hasUnrelated || backupCount != 2 {
		t.Fatalf("active=%t unrelated=%t backups=%d, want true/true/2", hasActive, hasUnrelated, backupCount)
	}
}

func TestRotatingFileConcurrentWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concurrent.log")

	writer, err := openRotatingFile(path, 64, 3, time.Hour, time.Now)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			for range 10 {
				if _, writeErr := writer.Write([]byte("concurrent-log-entry\n")); writeErr != nil {
					t.Errorf("write failed: %v", writeErr)
				}
			}
		}()
	}

	wg.Wait()

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}
