package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"github.com/rifkifajarramadhani/tango-stack/internal/scaffold"
)

var ownerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)

type newOptions struct {
	owner         string
	module        string
	directory     string
	preset        string
	framework     string
	database      string
	queue         string
	search         string
	tanstack       []string
	tanstackAddons []string
	frontend       []string
	backend        []string
	noInteraction bool
	skipInstall   bool
	skipGit       bool
}

func newCommand() *cobra.Command {
	var options newOptions

	command := &cobra.Command{
		Use:   "new [name]",
		Short: "Create a project",
		Example: `  tango-stack new
  tango-stack new my-app --owner=acme
  tango-stack new my-app --owner=acme --preset=full --no-interaction
  tango-stack new my-app --owner=acme --framework=gin --database=postgres --queue=redis --search=elasticsearch --backend=auth,scheduler,ci --tanstack=query,form,devtools --frontend=tailwind,biome --no-interaction`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var name string
			if len(args) == 1 {
				name = args[0]
			}

			return runNew(cmd, name, options)
		},
	}

	flags := command.Flags()
	flags.StringVar(&options.owner, "owner", "", "GitHub owner; sets the Go module to github.com/<owner>/<name>/backend")
	flags.StringVar(&options.module, "module", "", "Complete Go module path of the backend")
	flags.StringVarP(&options.directory, "directory", "d", ".", "Parent directory of the project")
	flags.StringVar(&options.preset, "preset", "", "Starting preset: minimal (default) or full")
	flags.StringVar(&options.framework, "framework", "", "Go HTTP framework: nethttp (default), fiber, gin, echo")
	flags.StringVar(&options.database, "database", "", "Database driver: sqlite (minimal default), mysql (full default), postgres")
	flags.StringVar(&options.queue, "queue", "", "Background queue driver: none (minimal default), database (full default), redis")
	flags.StringVar(&options.search, "search", "", "Search adapter: none (default), elasticsearch")
	flags.StringSliceVar(&options.tanstack, "tanstack", nil, "TanStack tools to include: query, devtools, form, table, store, ai, db, all, none")
	flags.StringSliceVar(&options.tanstackAddons, "tanstack-addons", nil, "Additional official @tanstack/cli add-on IDs (e.g. sentry,posthog,paraglide,t3env,storybook,compiler)")
	flags.StringSliceVar(&options.frontend, "frontend", nil, "Frontend tools to include: tailwind, shadcn, biome, vitest, playwright, all, none")
	flags.StringSliceVar(&options.backend, "backend", nil, "Fullstack backend/CI capabilities: auth, scheduler, ci, all, none")
	flags.BoolVar(&options.noInteraction, "no-interaction", false, "Fail instead of asking for missing values and use minimal defaults for unset tools")
	flags.BoolVar(&options.skipInstall, "skip-install", false, "Do not install frontend packages or tidy backend modules")
	flags.BoolVar(&options.skipGit, "skip-git", false, "Do not create a Git repository")
	command.MarkFlagsMutuallyExclusive("owner", "module")

	return command
}

func runNew(cmd *cobra.Command, name string, options newOptions) error {
	if name != "" {
		if err := scaffold.ValidateName(name); err != nil {
			return err
		}
	}

	if !options.noInteraction && stdinIsTerminal() {
		if err := askMissing(cmd, &name, &options); err != nil {
			return err
		}
	}

	if name == "" {
		return errors.New("a project name is required")
	}

	module := options.module
	if module == "" {
		if options.owner == "" {
			return errors.New("a Go module is required; pass --owner or --module")
		}

		if err := validateOwner(options.owner); err != nil {
			return err
		}

		module = "github.com/" + options.owner + "/" + name + "/backend"
	}

	features, notes, err := buildFeatures(cmd, options)
	if err != nil {
		return err
	}

	destination, err := scaffold.GenerateContext(cmd.Context(), scaffold.Options{
		Name:      name,
		Module:    module,
		Directory: options.directory,
		Features:  features,
	})
	if err != nil {
		return err
	}

	out := cmd.OutOrStdout()
	for _, note := range notes {
		report(out, "Note: %s\n", note)
	}

	report(out, "Created %s\n", destination)
	reportSelection(out, features)

	// The project is complete at this point. A failed step is worth a warning,
	// not a failed command.
	for _, step := range setupSteps(options) {
		if err := step.run(cmd.Context(), destination); err != nil {
			report(cmd.ErrOrStderr(), "Skipped: %s: %v\n", step.name, err)
			continue
		}

		report(out, "Done: %s\n", step.name)
	}

	next := "\nNext:\n  cd %s\n  docker compose --profile dev up --build\n\nThen open http://localhost:3000. Development mail arrives in Mailpit at http://localhost:8025. If a port is taken, change it in .env.\n"
	report(out, next, destination)

	return nil
}

func buildFeatures(cmd *cobra.Command, options newOptions) (scaffold.Features, []string, error) {
	features, err := scaffold.FeaturesForPreset(options.preset)
	if err != nil {
		return scaffold.Features{}, nil, err
	}

	flags := cmd.Flags()
	if flags.Changed("framework") || options.framework != "" {
		framework, parseErr := scaffold.ParseFramework(options.framework)
		if parseErr != nil {
			return scaffold.Features{}, nil, parseErr
		}

		features.Backend.Framework = framework
	}

	if flags.Changed("database") || options.database != "" {
		database, parseErr := scaffold.ParseDatabase(options.database)
		if parseErr != nil {
			return scaffold.Features{}, nil, parseErr
		}

		features.Backend.Database = database
	}

	if flags.Changed("queue") || options.queue != "" {
		driver, parseErr := scaffold.ParseQueueDriver(options.queue)
		if parseErr != nil {
			return scaffold.Features{}, nil, parseErr
		}

		features.Backend.Queue = driver
	}

	if flags.Changed("search") || options.search != "" {
		search, parseErr := scaffold.ParseSearchDriver(options.search)
		if parseErr != nil {
			return scaffold.Features{}, nil, parseErr
		}

		features.Backend.Search = search
	}

	if flags.Changed("tanstack") || len(options.tanstack) > 0 {
		if err := scaffold.ApplyTanStackTools(&features, options.tanstack); err != nil {
			return scaffold.Features{}, nil, err
		}
	}

	if flags.Changed("tanstack-addons") || len(options.tanstackAddons) > 0 {
		if err := scaffold.ApplyTanStackExtraAddons(&features, options.tanstackAddons); err != nil {
			return scaffold.Features{}, nil, err
		}
	}

	if flags.Changed("frontend") || len(options.frontend) > 0 {
		if err := scaffold.ApplyFrontendTools(&features, options.frontend); err != nil {
			return scaffold.Features{}, nil, err
		}
	}

	if flags.Changed("backend") || len(options.backend) > 0 {
		if err := scaffold.ApplyBackendTools(&features, options.backend); err != nil {
			return scaffold.Features{}, nil, err
		}
	}

	return features.Resolve()
}

func askMissing(cmd *cobra.Command, name *string, options *newOptions) error {
	flags := cmd.Flags()
	var groups []*huh.Group

	var projectFields []huh.Field
	if *name == "" {
		projectFields = append(projectFields, huh.NewInput().
			Title("Project name").
			Placeholder("my-app").
			Value(name).
			Validate(scaffold.ValidateName))
	}

	if options.owner == "" && options.module == "" {
		projectFields = append(projectFields, huh.NewInput().
			Title("GitHub owner").
			Description("Used in the Go module path. Nothing is pushed.").
			Value(&options.owner).
			Validate(validateOwner))
	}

	if len(projectFields) > 0 {
		groups = append(groups, huh.NewGroup(projectFields...))
	}

	if !flags.Changed("preset") {
		if !flags.Changed("framework") {
			options.framework = string(scaffold.FrameworkNetHTTP)
			groups = append(groups, huh.NewGroup(
				huh.NewSelect[string]().
					Title("Go HTTP framework (go-craft)").
					Options(
						huh.NewOption("Pure Go (net/http)", string(scaffold.FrameworkNetHTTP)),
						huh.NewOption("Fiber", string(scaffold.FrameworkFiber)),
						huh.NewOption("Gin", string(scaffold.FrameworkGin)),
						huh.NewOption("Echo", string(scaffold.FrameworkEcho)),
					).
					Value(&options.framework),
			))
		}

		if !flags.Changed("database") {
			options.database = string(scaffold.DatabaseMySQL)
			groups = append(groups, huh.NewGroup(
				huh.NewSelect[string]().
					Title("Database (go-craft)").
					Options(
						huh.NewOption("MySQL 9.7", string(scaffold.DatabaseMySQL)),
						huh.NewOption("PostgreSQL 18", string(scaffold.DatabasePostgres)),
						huh.NewOption("SQLite (embedded)", string(scaffold.DatabaseSQLite)),
					).
					Value(&options.database),
			))
		}

		if !flags.Changed("queue") {
			options.queue = string(scaffold.QueueNone)
			groups = append(groups, huh.NewGroup(
				huh.NewSelect[string]().
					Title("Background queue & worker").
					Description("Choose a queue backend for async jobs.").
					Options(
						huh.NewOption("None (synchronous mail)", string(scaffold.QueueNone)),
						huh.NewOption("Database — SQL-backed queue", string(scaffold.QueueDatabase)),
						huh.NewOption("Redis — Asynq + Redis container", string(scaffold.QueueRedis)),
					).
					Value(&options.queue),
			))
		}

		if !flags.Changed("search") {
			options.search = string(scaffold.SearchNone)
			groups = append(groups, huh.NewGroup(
				huh.NewSelect[string]().
					Title("Search adapter").
					Options(
						huh.NewOption("None", string(scaffold.SearchNone)),
						huh.NewOption("Elasticsearch 9", string(scaffold.SearchElasticsearch)),
					).
					Value(&options.search),
			))
		}

		if !flags.Changed("backend") {
			groups = append(groups, huh.NewGroup(
				huh.NewMultiSelect[string]().
					Title("Fullstack capabilities").
					Description("go-craft Clean Architecture API with cookie sessions & Mailpit is always included.").
					Options(
						huh.NewOption("Auth UI — login, register, verification, dashboard (enables Query, Tailwind, shadcn/ui)", "auth"),
						huh.NewOption("Scheduler — cron jobs (enables Queue if none selected)", "scheduler"),
						huh.NewOption("GitHub Actions CI — lint, tests, vulnerability checks", "ci"),
					).
					Value(&options.backend),
			))
		}

		if !flags.Changed("tanstack") {
			groups = append(groups, huh.NewGroup(
				huh.NewMultiSelect[string]().
					Title("TanStack tools").
					Description("TanStack Start and Router are always included. Space to toggle, Enter to continue.").
					Options(
						huh.NewOption("TanStack Query — data fetching, caching, SSR integration", "query"),
						huh.NewOption("TanStack Devtools — Router & Query devtools panels", "devtools"),
						huh.NewOption("TanStack Form — type-safe form state & validation", "form"),
						huh.NewOption("TanStack Table — headless table & datagrid primitives", "table"),
						huh.NewOption("TanStack Store — lightweight reactive state", "store"),
						huh.NewOption("TanStack AI — AI SDK integration", "ai"),
						huh.NewOption("TanStack DB — reactive client store & collections", "db"),
					).
					Value(&options.tanstack),
			))
		}

		if !flags.Changed("frontend") {
			groups = append(groups, huh.NewGroup(
				huh.NewMultiSelect[string]().
					Title("Frontend tools").
					Description("Optional styling, UI components, linting, and testing.").
					Options(
						huh.NewOption("Tailwind CSS v4", "tailwind"),
						huh.NewOption("shadcn/ui (enables Tailwind CSS)", "shadcn"),
						huh.NewOption("Biome — formatter & linter", "biome"),
						huh.NewOption("Vitest & Testing Library — unit tests", "vitest"),
						huh.NewOption("Playwright — browser E2E tests", "playwright"),
					).
					Value(&options.frontend),
			))
		}
	}

	if len(groups) == 0 {
		return nil
	}

	if err := huh.NewForm(groups...).RunWithContext(cmd.Context()); err != nil {
		return fmt.Errorf("ask for project settings: %w", err)
	}

	return nil
}

func reportSelection(out io.Writer, features scaffold.Features) {
	formatList := func(items []string) string {
		if len(items) == 0 {
			return "core only"
		}

		return strings.Join(items, ", ")
	}

	report(out, "Stack:\n  TanStack: %s\n  Frontend: %s\n  Backend:  %s\n",
		formatList(features.SelectedTanStack()),
		formatList(features.SelectedFrontend()),
		formatList(features.SelectedBackend()),
	)
}

func validateOwner(value string) error {
	if !ownerPattern.MatchString(value) {
		return errors.New("a GitHub owner has 1-39 letters, digits, or hyphens and does not start with a hyphen")
	}

	return nil
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func report(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}
