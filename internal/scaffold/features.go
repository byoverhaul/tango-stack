package scaffold

import (
	"fmt"
	"slices"
	"strings"
)

type Preset string

const (
	PresetMinimal Preset = "minimal"
	PresetFull    Preset = "full"
)

type QueueDriver string

const (
	QueueNone     QueueDriver = "none"
	QueueDatabase QueueDriver = "database"
	QueueRedis    QueueDriver = "redis"
)

var (
	ValidPresets       = []string{string(PresetMinimal), string(PresetFull)}
	ValidTanStackTools = []string{"query", "devtools", "form", "table", "store"}
	ValidFrontendTools = []string{"tailwind", "shadcn", "biome", "vitest", "playwright"}
	ValidBackendTools  = []string{"database", "auth", "mail", "scheduler", "ci"}
	ValidQueueDrivers  = []string{string(QueueNone), string(QueueDatabase), string(QueueRedis)}
)

type TanStackOptions struct {
	Query    bool
	Devtools bool
	Form     bool
	Table    bool
	Store    bool
}

type FrontendOptions struct {
	TanStack   TanStackOptions
	Tailwind   bool
	Shadcn     bool
	Biome      bool
	Vitest     bool
	Playwright bool
}

type BackendOptions struct {
	Database  bool
	Auth      bool
	Mail      bool
	Queue     QueueDriver
	Scheduler bool
	CI        bool
}

type Features struct {
	Frontend FrontendOptions
	Backend  BackendOptions
}

func MinimalFeatures() Features {
	return Features{
		Backend: BackendOptions{
			Queue: QueueNone,
		},
	}
}

func FullFeatures() Features {
	return Features{
		Frontend: FrontendOptions{
			TanStack: TanStackOptions{
				Query:    true,
				Devtools: true,
			},
			Tailwind:   true,
			Shadcn:     true,
			Biome:      true,
			Vitest:     true,
			Playwright: true,
		},
		Backend: BackendOptions{
			Database:  true,
			Auth:      true,
			Mail:      true,
			Queue:     QueueDatabase,
			Scheduler: true,
			CI:        true,
		},
	}
}

func FeaturesForPreset(name string) (Features, error) {
	switch Preset(strings.ToLower(strings.TrimSpace(name))) {
	case "", PresetMinimal:
		return MinimalFeatures(), nil
	case PresetFull:
		return FullFeatures(), nil
	default:
		return Features{}, fmt.Errorf("unknown preset %q (valid: %s)", name, strings.Join(ValidPresets, ", "))
	}
}

func ParseQueueDriver(value string) (QueueDriver, error) {
	driver := QueueDriver(strings.ToLower(strings.TrimSpace(value)))
	if driver == "" {
		return QueueNone, nil
	}

	switch driver {
	case QueueNone, QueueDatabase, QueueRedis:
		return driver, nil
	default:
		return "", fmt.Errorf("unknown queue driver %q (valid: %s)", value, strings.Join(ValidQueueDrivers, ", "))
	}
}

func ApplyTanStackTools(f *Features, values []string) error {
	f.Frontend.TanStack = TanStackOptions{}

	for _, raw := range values {
		item := strings.ToLower(strings.TrimSpace(raw))
		switch item {
		case "", "none":
			continue
		case "all":
			f.Frontend.TanStack = TanStackOptions{Query: true, Devtools: true, Form: true, Table: true, Store: true}
		case "query":
			f.Frontend.TanStack.Query = true
		case "devtools":
			f.Frontend.TanStack.Devtools = true
		case "form":
			f.Frontend.TanStack.Form = true
		case "table":
			f.Frontend.TanStack.Table = true
		case "store":
			f.Frontend.TanStack.Store = true
		default:
			return fmt.Errorf("unknown TanStack tool %q (valid: %s, all, none)", raw, strings.Join(ValidTanStackTools, ", "))
		}
	}

	return nil
}

func ApplyFrontendTools(f *Features, values []string) error {
	f.Frontend.Tailwind = false
	f.Frontend.Shadcn = false
	f.Frontend.Biome = false
	f.Frontend.Vitest = false
	f.Frontend.Playwright = false

	for _, raw := range values {
		item := strings.ToLower(strings.TrimSpace(raw))
		switch item {
		case "", "none":
			continue
		case "all":
			f.Frontend.Tailwind = true
			f.Frontend.Shadcn = true
			f.Frontend.Biome = true
			f.Frontend.Vitest = true
			f.Frontend.Playwright = true
		case "tailwind":
			f.Frontend.Tailwind = true
		case "shadcn":
			f.Frontend.Shadcn = true
		case "biome":
			f.Frontend.Biome = true
		case "vitest":
			f.Frontend.Vitest = true
		case "playwright":
			f.Frontend.Playwright = true
		default:
			return fmt.Errorf("unknown frontend tool %q (valid: %s, all, none)", raw, strings.Join(ValidFrontendTools, ", "))
		}
	}

	return nil
}

func ApplyBackendTools(f *Features, values []string) error {
	f.Backend.Database = false
	f.Backend.Auth = false
	f.Backend.Mail = false
	f.Backend.Scheduler = false
	f.Backend.CI = false

	for _, raw := range values {
		item := strings.ToLower(strings.TrimSpace(raw))
		switch item {
		case "", "none":
			continue
		case "all":
			f.Backend.Database = true
			f.Backend.Auth = true
			f.Backend.Mail = true
			f.Backend.Scheduler = true
			f.Backend.CI = true
		case "database":
			f.Backend.Database = true
		case "auth":
			f.Backend.Auth = true
		case "mail":
			f.Backend.Mail = true
		case "scheduler":
			f.Backend.Scheduler = true
		case "ci":
			f.Backend.CI = true
		default:
			return fmt.Errorf("unknown backend capability %q (valid: %s, all, none)", raw, strings.Join(ValidBackendTools, ", "))
		}
	}

	return nil
}

func (f Features) HasQueue() bool {
	return f.Backend.Queue == QueueDatabase || f.Backend.Queue == QueueRedis
}

func (f Features) HasDatabaseQueue() bool {
	return f.Backend.Queue == QueueDatabase
}

func (f Features) HasRedisQueue() bool {
	return f.Backend.Queue == QueueRedis
}

func (f Features) HasMigrations() bool {
	return f.Backend.Database && (f.Backend.Auth || f.HasDatabaseQueue())
}

func (f Features) HasBootstrap() bool {
	return f.Backend.Auth || f.HasQueue() || f.Backend.Scheduler
}

func (f Features) MatchesEmbeddedBunLock() bool {
	return f.Frontend.TanStack.Query &&
		f.Frontend.TanStack.Devtools &&
		!f.Frontend.TanStack.Form &&
		!f.Frontend.TanStack.Table &&
		!f.Frontend.TanStack.Store &&
		f.Frontend.Tailwind &&
		f.Frontend.Shadcn &&
		f.Frontend.Biome &&
		f.Frontend.Vitest &&
		f.Frontend.Playwright
}

// Resolve validates the feature selection and automatically enables required
// dependencies, returning human-readable notes for anything added automatically.
func (f Features) Resolve() (Features, []string, error) {
	resolved := f

	driver, err := ParseQueueDriver(string(resolved.Backend.Queue))
	if err != nil {
		return Features{}, nil, err
	}

	resolved.Backend.Queue = driver

	var notes []string

	if resolved.Backend.Auth {
		var added []string

		if !resolved.Backend.Database {
			resolved.Backend.Database = true
			added = append(added, "backend:database")
		}

		if !resolved.Backend.Mail {
			resolved.Backend.Mail = true
			added = append(added, "backend:mail")
		}

		if !resolved.Frontend.TanStack.Query {
			resolved.Frontend.TanStack.Query = true
			added = append(added, "tanstack:query")
		}

		if !resolved.Frontend.Tailwind {
			resolved.Frontend.Tailwind = true
			added = append(added, "frontend:tailwind")
		}

		if !resolved.Frontend.Shadcn {
			resolved.Frontend.Shadcn = true
			added = append(added, "frontend:shadcn")
		}

		if len(added) > 0 {
			notes = append(notes, fmt.Sprintf("auth enabled %s", strings.Join(added, ", ")))
		}
	}

	if resolved.Backend.Scheduler && !resolved.HasQueue() {
		resolved.Backend.Queue = QueueDatabase
		notes = append(notes, "scheduler enabled queue:database")
	}

	if resolved.HasDatabaseQueue() && !resolved.Backend.Database {
		resolved.Backend.Database = true
		notes = append(notes, "queue:database enabled backend:database")
	}

	if resolved.Frontend.Shadcn && !resolved.Frontend.Tailwind {
		resolved.Frontend.Tailwind = true
		notes = append(notes, "shadcn enabled frontend:tailwind")
	}

	return resolved, notes, nil
}

func (f Features) SelectedTanStack() []string {
	var list []string

	if f.Frontend.TanStack.Query {
		list = append(list, "query")
	}

	if f.Frontend.TanStack.Devtools {
		list = append(list, "devtools")
	}

	if f.Frontend.TanStack.Form {
		list = append(list, "form")
	}

	if f.Frontend.TanStack.Table {
		list = append(list, "table")
	}

	if f.Frontend.TanStack.Store {
		list = append(list, "store")
	}

	return list
}

func (f Features) SelectedFrontend() []string {
	var list []string

	if f.Frontend.Tailwind {
		list = append(list, "tailwind")
	}

	if f.Frontend.Shadcn {
		list = append(list, "shadcn")
	}

	if f.Frontend.Biome {
		list = append(list, "biome")
	}

	if f.Frontend.Vitest {
		list = append(list, "vitest")
	}

	if f.Frontend.Playwright {
		list = append(list, "playwright")
	}

	return list
}

func (f Features) SelectedBackend() []string {
	var list []string

	if f.Backend.Database {
		list = append(list, "database")
	}

	if f.Backend.Auth {
		list = append(list, "auth")
	}

	if f.Backend.Mail {
		list = append(list, "mail")
	}

	if f.HasQueue() {
		list = append(list, "queue:"+string(f.Backend.Queue))
	}

	if f.Backend.Scheduler {
		list = append(list, "scheduler")
	}

	if f.Backend.CI {
		list = append(list, "ci")
	}

	return list
}

func (f Features) SecretKeys() []string {
	var keys []string

	if f.Backend.Database {
		keys = append(keys, "DATABASE_PASSWORD")
	}

	if f.Backend.Auth {
		keys = append(keys, "AUTH_JWT_ACCESS_SECRET", "AUTH_JWT_REFRESH_SECRET")
	}

	return keys
}

func containsAny(value string, prefixes ...string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool {
		return strings.HasPrefix(value, prefix)
	})
}
