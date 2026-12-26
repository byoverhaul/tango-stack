package logging

import (
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"__TANGO_MODULE__/internal/config"
)

type Logger struct {
	*slog.Logger
	closer io.Closer
}

func New(cfg config.LoggingConfig) (*Logger, error) {
	var (
		writer io.Writer = os.Stdout
		closer io.Closer
	)

	filePath := strings.TrimSpace(cfg.File)
	if filePath != "" {
		maxBytes := int64(cfg.MaxSizeMB) * 1024 * 1024
		maxAge := time.Duration(cfg.MaxAgeDays) * 24 * time.Hour

		file, err := openRotatingFile(filePath, maxBytes, cfg.MaxBackups, maxAge, time.Now)
		if err != nil {
			return nil, err
		}

		writer = io.MultiWriter(os.Stdout, file)
		closer = file
	}

	level := slog.LevelInfo

	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	handler := slog.NewJSONHandler(writer, &slog.HandlerOptions{Level: level})

	return &Logger{Logger: slog.New(handler), closer: closer}, nil
}

func (l *Logger) Close() error {
	if l == nil || l.closer == nil {
		return nil
	}

	return l.closer.Close()
}
