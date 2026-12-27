package scaffold

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Preset string

const (
	PresetMinimal Preset = "minimal"
	PresetFull    Preset = "full"
)

type FrameworkDriver string

const (
	FrameworkNetHTTP FrameworkDriver = "nethttp"
	FrameworkFiber   FrameworkDriver = "fiber"
	FrameworkGin     FrameworkDriver = "gin"
	FrameworkEcho    FrameworkDriver = "echo"
)

type DatabaseDriver string

const (
	DatabaseMySQL    DatabaseDriver = "mysql"
	DatabasePostgres DatabaseDriver = "postgres"
	DatabaseSQLite   DatabaseDriver = "sqlite"
)

type QueueDriver string

const (
	QueueNone     QueueDriver = "none"
	QueueDatabase QueueDriver = "database"
	QueueRedis    QueueDriver = "redis"
)

type SearchDriver string

const (
	SearchNone          SearchDriver = "none"
	SearchElasticsearch SearchDriver = "elasticsearch"
)

var (
	ValidPresets       = []string{string(PresetMinimal), string(PresetFull)}
	ValidFrameworks    = []string{string(FrameworkNetHTTP), string(FrameworkFiber), string(FrameworkGin), string(FrameworkEcho)}
	ValidDatabases     = []string{string(DatabaseMySQL), string(DatabasePostgres), string(DatabaseSQLite)}
	ValidQueueDrivers  = []string{string(QueueNone), string(QueueDatabase), string(QueueRedis)}
	ValidSearchDrivers = []string{string(SearchNone), string(SearchElasticsearch)}
	ValidTanStackTools = []string{"query", "devtools", "form", "table", "store", "ai", "db"}
	ValidFrontendTools = []string{"tailwind", "shadcn", "biome", "vitest", "playwright"}
	ValidBackendTools  = []string{"auth", "scheduler", "ci"}

	addonIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
)

type TanStackOptions struct {
	Query    bool
	Devtools bool
	Form     bool
	Table    bool
	Store    bool
	AI       bool
	DB       bool
}

type FrontendOptions struct {
	TanStack    TanStackOptions
	Tailwind    bool
	Shadcn      bool
	Biome       bool
	Vitest      bool
	Playwright  bool
	ExtraAddons []string
}

type BackendOptions struct {
	Framework FrameworkDriver
	Database  DatabaseDriver
	Queue     QueueDriver
	Search    SearchDriver
	Auth      bool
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
			Framework: FrameworkNetHTTP,
			Database:  DatabaseSQLite,
			Queue:     QueueNone,
			Search:    SearchNone,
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
			Framework: FrameworkNetHTTP,
			Database:  DatabaseMySQL,
			Queue:     QueueDatabase,
			Search:    SearchNone,
			Auth:      true,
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

func ParseFramework(value string) (FrameworkDriver, error) {
	driver := FrameworkDriver(strings.ToLower(strings.TrimSpace(value)))
	if driver == "" {
		return FrameworkNetHTTP, nil
	}

	switch driver {
	case FrameworkNetHTTP, FrameworkFiber, FrameworkGin, FrameworkEcho:
		return driver, nil
	default:
		return "", fmt.Errorf("unknown framework %q (valid: %s)", value, strings.Join(ValidFrameworks, ", "))
	}
}

func ParseDatabase(value string) (DatabaseDriver, error) {
	driver := DatabaseDriver(strings.ToLower(strings.TrimSpace(value)))
	if driver == "" {
		return DatabaseSQLite, nil
	}

	switch driver {
	case DatabaseMySQL, DatabasePostgres, DatabaseSQLite:
		return driver, nil
	default:
		return "", fmt.Errorf("unknown database %q (valid: %s)", value, strings.Join(ValidDatabases, ", "))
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

func ParseSearchDriver(value string) (SearchDriver, error) {
	driver := SearchDriver(strings.ToLower(strings.TrimSpace(value)))
	if driver == "" {
		return SearchNone, nil
	}

	switch driver {
	case SearchNone, SearchElasticsearch:
		return driver, nil
	default:
		return "", fmt.Errorf("unknown search driver %q (valid: %s)", value, strings.Join(ValidSearchDrivers, ", "))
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
			f.Frontend.TanStack = TanStackOptions{
				Query: true, Devtools: true, Form: true, Table: true, Store: true, AI: true, DB: true,
			}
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
		case "ai":
			f.Frontend.TanStack.AI = true
		case "db":
			f.Frontend.TanStack.DB = true
		default:
			return fmt.Errorf("unknown TanStack tool %q (valid: %s, all, none)", raw, strings.Join(ValidTanStackTools, ", "))
		}
	}

	return nil
}

func ApplyTanStackExtraAddons(f *Features, values []string) error {
	f.Frontend.ExtraAddons = nil

	for _, raw := range values {
		item := strings.TrimSpace(raw)
		if item == "" || strings.EqualFold(item, "none") {
			continue
		}

		if !addonIDPattern.MatchString(item) {
			return fmt.Errorf("invalid @tanstack/cli add-on id %q", raw)
		}

		if !slices.Contains(f.Frontend.ExtraAddons, item) {
			f.Frontend.ExtraAddons = append(f.Frontend.ExtraAddons, item)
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
	f.Backend.Auth = false
	f.Backend.Scheduler = false
	f.Backend.CI = false

	for _, raw := range values {
		item := strings.ToLower(strings.TrimSpace(raw))
		switch item {
		case "", "none":
			continue
		case "all":
			f.Backend.Auth = true
			f.Backend.Scheduler = true
			f.Backend.CI = true
		case "auth":
			f.Backend.Auth = true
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

func (f Features) HasMySQL() bool {
	return f.Backend.Database == DatabaseMySQL
}

func (f Features) HasPostgres() bool {
	return f.Backend.Database == DatabasePostgres
}

func (f Features) HasSQLite() bool {
	return f.Backend.Database == DatabaseSQLite
}

func (f Features) HasExternalDB() bool {
	return f.HasMySQL() || f.HasPostgres()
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

func (f Features) HasElasticsearch() bool {
	return f.Backend.Search == SearchElasticsearch
}

func (f Features) BackendRouterPath() string {
	if f.Backend.Framework == FrameworkFiber {
		return "backend/internal/adapter/http/router/router.go"
	}

	return "backend/internal/adapter/httpapi/api.go"
}

// TanStackCLIAddons returns the deduplicated list of official @tanstack/cli
// add-on IDs implied by the selected features.
func (f Features) TanStackCLIAddons() []string {
	var addons []string

	appendUnique := func(id string) {
		if !slices.Contains(addons, id) {
			addons = append(addons, id)
		}
	}

	if f.Frontend.TanStack.Query {
		appendUnique("tanstack-query")
	}

	if f.Frontend.TanStack.Form {
		appendUnique("form")
	}

	if f.Frontend.TanStack.Table {
		appendUnique("table")
	}

	if f.Frontend.TanStack.Store {
		appendUnique("store")
	}

	if f.Frontend.TanStack.AI {
		appendUnique("ai")
	}

	if f.Frontend.TanStack.DB {
		appendUnique("db")
	}

	if f.Frontend.Shadcn {
		appendUnique("shadcn")
	}

	for _, id := range f.Frontend.ExtraAddons {
		appendUnique(id)
	}

	return addons
}

// UseBlankTanStack reports whether @tanstack/cli should scaffold its minimal
// --blank Start template (no Tailwind, devtools, or add-ons).
func (f Features) UseBlankTanStack() bool {
	return !f.Frontend.Tailwind &&
		!f.Frontend.TanStack.Devtools &&
		!f.Frontend.Biome &&
		len(f.TanStackCLIAddons()) == 0
}

// Resolve validates the feature selection and automatically enables required
// dependencies, returning human-readable notes for anything added automatically.
func (f Features) Resolve() (Features, []string, error) {
	resolved := f

	framework, err := ParseFramework(string(resolved.Backend.Framework))
	if err != nil {
		return Features{}, nil, err
	}

	resolved.Backend.Framework = framework

	database, err := ParseDatabase(string(resolved.Backend.Database))
	if err != nil {
		return Features{}, nil, err
	}

	resolved.Backend.Database = database

	queueDriver, err := ParseQueueDriver(string(resolved.Backend.Queue))
	if err != nil {
		return Features{}, nil, err
	}

	resolved.Backend.Queue = queueDriver

	searchDriver, err := ParseSearchDriver(string(resolved.Backend.Search))
	if err != nil {
		return Features{}, nil, err
	}

	resolved.Backend.Search = searchDriver

	if len(resolved.Frontend.ExtraAddons) > 0 {
		if err := ApplyTanStackExtraAddons(&resolved, resolved.Frontend.ExtraAddons); err != nil {
			return Features{}, nil, err
		}
	}

	var notes []string

	if resolved.Backend.Auth {
		var added []string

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

	if f.Frontend.TanStack.AI {
		list = append(list, "ai")
	}

	if f.Frontend.TanStack.DB {
		list = append(list, "db")
	}

	for _, id := range f.Frontend.ExtraAddons {
		list = append(list, "addon:"+id)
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
	list := []string{
		"framework:" + string(f.Backend.Framework),
		"database:" + string(f.Backend.Database),
	}

	if f.Backend.Auth {
		list = append(list, "auth-ui")
	}

	if f.HasQueue() {
		list = append(list, "queue:"+string(f.Backend.Queue))
	}

	if f.HasElasticsearch() {
		list = append(list, "search:"+string(f.Backend.Search))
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
	keys := []string{"AUTH_JWT_ACCESS_SECRET", "AUTH_JWT_REFRESH_SECRET"}

	if f.HasExternalDB() {
		keys = append([]string{"DATABASE_PASSWORD"}, keys...)
	}

	return keys
}
