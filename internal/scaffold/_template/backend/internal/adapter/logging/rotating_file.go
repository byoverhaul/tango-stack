package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const backupTimeLayout = "2006-01-02T15-04-05.000000000"

type rotatingFile struct {
	mu         sync.Mutex
	path       string
	maxBytes   int64
	maxBackups int
	maxAge     time.Duration
	now        func() time.Time
	file       *os.File
	size       int64
}

type rotatedBackup struct {
	name      string
	timestamp time.Time
}

func openRotatingFile(
	path string,
	maxBytes int64,
	maxBackups int,
	maxAge time.Duration,
	now func() time.Time,
) (*rotatingFile, error) {
	if now == nil {
		now = time.Now
	}

	writer := &rotatingFile{
		path:       path,
		maxBytes:   maxBytes,
		maxBackups: maxBackups,
		maxAge:     maxAge,
		now:        now,
	}

	if err := writer.openLocked(); err != nil {
		return nil, err
	}

	writer.pruneLocked()

	return writer, nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.file == nil {
		if err := r.openLocked(); err != nil {
			return 0, err
		}
	}

	if r.maxBytes > 0 && r.size > 0 && r.size+int64(len(p)) > r.maxBytes {
		if err := r.rotateLocked(); err != nil {
			return 0, err
		}
	}

	written, err := r.file.Write(p)
	r.size += int64(written)

	return written, err
}

func (r *rotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.file == nil {
		return nil
	}

	err := r.file.Close()
	r.file = nil

	return err
}

func (r *rotatingFile) openLocked() error {
	if err := os.MkdirAll(filepath.Dir(r.path), 0o750); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}

	file, err := os.OpenFile(r.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("stat log file: %w", err)
	}

	r.file = file
	r.size = info.Size()

	return nil
}

func (r *rotatingFile) rotateLocked() error {
	if r.file != nil {
		if err := r.file.Close(); err != nil {
			return err
		}

		r.file = nil
	}

	backupPath := r.nextBackupPathLocked()
	if err := os.Rename(r.path, backupPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("rotate log file: %w", err)
	}

	if err := r.openLocked(); err != nil {
		return err
	}

	r.pruneLocked()

	return nil
}

func (r *rotatingFile) nextBackupPathLocked() string {
	dir, prefix, ext := backupNameParts(r.path)
	stamp := r.now().UTC().Format(backupTimeLayout)
	candidate := filepath.Join(dir, prefix+stamp+ext)

	for suffix := 1; ; suffix++ {
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}

		candidate = filepath.Join(dir, fmt.Sprintf("%s%s-%d%s", prefix, stamp, suffix, ext))
	}
}

func (r *rotatingFile) pruneLocked() {
	if r.maxBackups <= 0 && r.maxAge <= 0 {
		return
	}

	dir, prefix, ext := backupNameParts(r.path)

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	var backups []rotatedBackup

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		timestamp, ok := parseBackupTimestamp(entry.Name(), prefix, ext)
		if !ok {
			continue
		}

		backups = append(backups, rotatedBackup{name: entry.Name(), timestamp: timestamp})
	}

	sort.Slice(backups, func(i, j int) bool {
		if !backups[i].timestamp.Equal(backups[j].timestamp) {
			return backups[i].timestamp.After(backups[j].timestamp)
		}

		return backups[i].name > backups[j].name
	})

	cutoff := r.now().UTC().Add(-r.maxAge)

	for i, backup := range backups {
		exceedsCount := r.maxBackups > 0 && i >= r.maxBackups
		exceedsAge := r.maxAge > 0 && backup.timestamp.Before(cutoff)

		if exceedsCount || exceedsAge {
			_ = os.Remove(filepath.Join(dir, backup.name))
		}
	}
}

func backupNameParts(path string) (string, string, string) {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	return dir, stem + "-", ext
}

func parseBackupTimestamp(name, prefix, ext string) (time.Time, bool) {
	if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ext) {
		return time.Time{}, false
	}

	raw := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ext)
	if len(raw) < len(backupTimeLayout) {
		return time.Time{}, false
	}

	parsed, err := time.Parse(backupTimeLayout, raw[:len(backupTimeLayout)])
	if err != nil {
		return time.Time{}, false
	}

	return parsed, true
}
