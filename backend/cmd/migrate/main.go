// Command migrate 执行 SQL 迁移、数据填充并创建首个管理员，供集群 Job 在
// 服务启动前调用，也可以在本地直接用 go run 运行。
//
// 子命令：
//
//	migrate            应用 schema → 运行 seeder → 引导首个管理员（Job 默认）
//	migrate schema     只应用 schema
//	migrate seed       只运行 seeder
//	migrate status     只读比对本地迁移与数据库，不建表、不写库
//	migrate check      部署前自检：未对齐则退出 1（只读，与 pkg/migrate.Check 同一逻辑）
//	migrate reset      删除本前缀的全部表，用于本地重建（必须带 --yes）
//
// --dry-run 打印将要发生的事，不写数据库。应用进程（cmd/server）不执行迁移或
// bootstrap：DDL 与引导数据只在 Job 中运行，因此运行期的连接池不会被迁移占用，
// 也不会出现多副本并发迁移。服务本身不做启动自检，发布顺序由流水线保证。
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/nightelforc/base-admin-core/backend/database"
	"github.com/nightelforc/base-admin-core/backend/internal/bootstrap"
	"github.com/nightelforc/base-admin-core/backend/internal/config"
	"github.com/nightelforc/base-admin-core/backend/internal/repository"
	"github.com/nightelforc/base-admin-core/backend/internal/seeders"
	"github.com/nightelforc/base-admin-core/backend/pkg/logger"
	"github.com/nightelforc/base-admin-core/backend/pkg/migrate"
	"github.com/nightelforc/base-admin-core/backend/pkg/password"
	"github.com/nightelforc/base-admin-core/backend/pkg/postgres"
	"github.com/nightelforc/base-admin-core/backend/pkg/seed"
)

const usage = `usage: migrate [status|check|schema|seed|reset] [flags]

Commands:
  (none)   apply schema, run seeders, then bootstrap the first admin
  schema   apply schema migrations only
  seed     run registered seeders only
  status   print applied/pending/modified files without writing
  check    verify the schema is up to date; exits 1 if it is not
  reset    drop every table with the configured prefix (requires --yes)

Flags:
  --dry-run              print what would happen without writing
  --yes                  confirm the destructive reset command
  --lock-timeout         max wait for a table lock (default 3s; 0 uses the
                         default, a negative value disables the limit)
  --statement-timeout    max duration of one migration statement (default 5m;
                         0 uses the default, a negative value disables it)
  --lock-wait            max wait for the migration advisory lock (default 30s;
                         0 uses the default, a negative value tries once)`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

type command struct {
	name             string
	dryRun           bool
	yes              bool
	lockTimeout      time.Duration
	statementTimeout time.Duration
	lockWait         time.Duration
}

func parseArgs(args []string) (command, error) {
	cmd := command{name: "all"}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd.name = args[0]
		args = args[1:]
	}

	flags := flag.NewFlagSet("migrate", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&cmd.dryRun, "dry-run", false, "print what would happen without writing")
	flags.BoolVar(&cmd.yes, "yes", false, "confirm the destructive reset command")
	flags.DurationVar(&cmd.lockTimeout, "lock-timeout", 0, "max wait for a table lock")
	flags.DurationVar(&cmd.statementTimeout, "statement-timeout", 0, "max duration of one statement")
	flags.DurationVar(&cmd.lockWait, "lock-wait", 0, "max wait for the migration advisory lock")

	if err := flags.Parse(args); err != nil {
		return cmd, fmt.Errorf("%v\n\n%s", err, usage)
	}
	if flags.NArg() > 0 {
		return cmd, fmt.Errorf("unexpected argument %q\n\n%s", flags.Arg(0), usage)
	}

	switch cmd.name {
	case "all", "status", "check", "schema", "seed", "reset":
	default:
		return cmd, fmt.Errorf("unknown command %q\n\n%s", cmd.name, usage)
	}
	return cmd, nil
}

func run(args []string) error {
	cmd, err := parseArgs(args)
	if err != nil {
		return err
	}

	_ = godotenv.Load(".env", "backend/.env")

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	log, err := logger.New(logger.Options{
		Level:     cfg.Log.Level,
		Format:    cfg.Log.Format,
		AddSource: cfg.Log.AddSource,
	})
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}

	// Job 被取消时尽快退出；迁移连接断开后 advisory lock 会随之释放。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	opts := migrate.Options{
		FS:               database.FS,
		DSN:              cfg.Database.MigrateDSN(),
		Prefix:           cfg.Database.TablePrefix,
		Log:              log,
		LockTimeout:      cmd.lockTimeout,
		StatementTimeout: cmd.statementTimeout,
		LockWait:         cmd.lockWait,
	}

	// 引导数据与 seeder 用同一个短连接池：Job 只开 2 条连接，跑完即退。
	openDB := func() (repository.Base, func(), error) {
		dbOpts := cfg.Database.Options()
		// Job 内不只跑 DDL，也跑数据填充：沿用迁移连接串（无 statement_timeout，
		// 会话标签带 -migrate），避免大表回填被应用查询的 5s 上限截断。
		dbOpts.DSN = cfg.Database.MigrateDSN()
		dbOpts.MaxOpenConns = 2
		dbOpts.MaxIdleConns = 1
		dbOpts.Logger = log

		db, err := postgres.Open(ctx, dbOpts)
		if err != nil {
			return repository.Base{}, nil, fmt.Errorf("connect postgres: %w", err)
		}
		closeDB := func() {
			if closeErr := postgres.Close(db); closeErr != nil {
				log.Error("close postgres", "error", closeErr)
			}
		}
		return repository.NewBase(db), closeDB, nil
	}

	switch cmd.name {
	case "status":
		if err := printStatus(ctx, opts); err != nil {
			return err
		}
		base, closeDB, err := openDB()
		if err != nil {
			return err
		}
		defer closeDB()
		return printSeedStatus(ctx, base)

	case "check":
		// 与流水线把关共用 pkg/migrate.Check：这里只是把它暴露成命令，
		// 供 Job 的 initContainer 或发布流水线在起服务前先探一次。
		if err := migrate.Check(ctx, opts); err != nil {
			return err
		}
		fmt.Println("schema is up to date")
		return nil

	case "reset":
		// 破坏性操作必须显式确认；--dry-run 只列清单，不需要 --yes。
		if !cmd.dryRun && !cmd.yes {
			return fmt.Errorf("refusing to drop tables without --yes; preview with `migrate reset --dry-run`")
		}
		tables, err := migrate.Reset(ctx, opts, cmd.dryRun)
		if err != nil {
			return err
		}
		verb := "dropped"
		if cmd.dryRun {
			verb = "would drop"
		}
		fmt.Printf("%s %d table(s) with prefix %q\n", verb, len(tables), opts.Prefix)
		for _, table := range tables {
			fmt.Printf("  - %s\n", table)
		}
		return nil

	case "schema":
		return runSchema(ctx, opts, cmd.dryRun, log)

	case "seed":
		if cmd.dryRun {
			printSeeders()
			return nil
		}
		if len(seeders.All) == 0 {
			log.Info("no seeders registered; skipping")
			return nil
		}
		base, closeDB, err := openDB()
		if err != nil {
			return err
		}
		defer closeDB()
		if err := runSeeders(ctx, base, log); err != nil {
			return err
		}
		log.Info("migrate seed finished", "table_prefix", cfg.Database.TablePrefix)
		return nil

	default:
		if cmd.dryRun {
			if err := printStatus(ctx, opts); err != nil {
				return err
			}
			base, closeDB, err := openDB()
			if err != nil {
				return err
			}
			defer closeDB()
			if err := printSeedStatus(ctx, base); err != nil {
				return err
			}
			fmt.Println("bootstrap: skipped (dry run)")
			return nil
		}
		if err := runSchema(ctx, opts, false, log); err != nil {
			return err
		}
		base, closeDB, err := openDB()
		if err != nil {
			return err
		}
		defer closeDB()
		if err := runSeeders(ctx, base, log); err != nil {
			return err
		}
		if err := runBootstrap(ctx, base, cfg, log); err != nil {
			return err
		}
		log.Info("migrate job finished", "table_prefix", cfg.Database.TablePrefix)
		return nil
	}
}

// printStatus 把只读比对结果打印到 stdout；它不经过 slog，方便人工直接读。
func printStatus(ctx context.Context, opts migrate.Options) error {
	state, err := migrate.Status(ctx, opts)
	if err != nil {
		return err
	}

	fmt.Printf("table:    %s\n", state.Table)
	if state.TableExists {
		fmt.Println("exists:   true")
	} else {
		fmt.Println("exists:   false (created by the first run)")
	}
	fmt.Printf("applied:  %d\n", len(state.Applied))
	if len(state.Applied) > 0 {
		latest := state.Applied[len(state.Applied)-1]
		fmt.Printf("latest:   %s (%s)\n", latest.Name, latest.AppliedAt.Format(time.RFC3339))
	}
	fmt.Printf("pending:  %d\n", len(state.Pending))
	for _, name := range state.Pending {
		fmt.Printf("  + %s\n", name)
	}
	if len(state.Modified) > 0 {
		fmt.Printf("modified: %d\n", len(state.Modified))
		for _, row := range state.Modified {
			fmt.Printf("  ! %s (recorded %s, current %s)\n", row.Name, shorten(row.Recorded), shorten(row.Current))
		}
	}
	if len(state.Missing) > 0 {
		fmt.Printf("missing:  %d (applied but not present locally)\n", len(state.Missing))
		for _, name := range state.Missing {
			fmt.Printf("  ? %s\n", name)
		}
	}

	switch {
	case state.UpToDate():
		fmt.Println("schema is up to date")
	case state.NeedsAttention():
		fmt.Println("schema needs attention: add a new migration instead of editing an applied one")
	default:
		fmt.Println("schema has pending migrations")
	}
	return nil
}

// printSeedStatus 展示种子记账：已跑过哪些、还剩哪些未跑、哪些已从代码移除。
func printSeedStatus(ctx context.Context, base repository.Base) error {
	state, err := seed.Status(ctx, seed.Options{DB: base.DB(ctx), Table: base.Table})
	if err != nil {
		return fmt.Errorf("seed status: %w", err)
	}
	if !state.TableExists {
		fmt.Printf("seed:     table %s not created yet\n", state.Table)
		return nil
	}

	ran := make(map[string]seed.RunRecord, len(state.Runs))
	for _, run := range state.Runs {
		ran[run.Name] = run
	}

	fmt.Printf("seed:     %s, %d run(s)\n", state.Table, len(state.Runs))
	for _, run := range state.Runs {
		fmt.Printf("  ok %-8s %s (%dms)\n", run.Name, run.AppliedAt.Format(time.RFC3339), run.DurationMS)
	}
	for _, seeder := range seeders.All {
		if _, ok := ran[seeder.Name]; ok {
			delete(ran, seeder.Name)
			continue
		}
		fmt.Printf("  .. %-8s pending\n", seeder.Name)
	}

	stale := make([]string, 0, len(ran))
	for name := range ran {
		stale = append(stale, name)
	}
	sort.Strings(stale)
	for _, name := range stale {
		fmt.Printf("  ?  %-8s stale (no longer registered)\n", name)
	}
	return nil
}

func runSchema(ctx context.Context, opts migrate.Options, dryRun bool, log *slog.Logger) error {
	if dryRun {
		state, err := migrate.Status(ctx, opts)
		if err != nil {
			return err
		}
		if state.NeedsAttention() {
			return fmt.Errorf("schema needs attention (%s); run `migrate status`", state.Summary())
		}
		fmt.Printf("would apply %d migration(s)\n", len(state.Pending))
		for _, name := range state.Pending {
			fmt.Printf("  + %s\n", name)
		}
		return nil
	}

	applied, err := migrate.Run(ctx, opts)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	log.Info("schema up to date", "applied", applied, "table_prefix", opts.Prefix)
	return nil
}

func runSeeders(ctx context.Context, base repository.Base, log *slog.Logger) error {
	if len(seeders.All) == 0 {
		log.Info("no seeders registered; skipping")
		return nil
	}
	results, err := seed.Run(ctx, seed.Options{DB: base.DB(ctx), Table: base.Table, Log: log}, seeders.All)
	if err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	log.Info("seeders applied", "count", len(results))
	return nil
}

func printSeeders() {
	if len(seeders.All) == 0 {
		fmt.Println("seed:     none registered")
		return
	}
	fmt.Printf("seed:     %d seeder(s)\n", len(seeders.All))
	for _, seeder := range seeders.All {
		fmt.Printf("  ~ %s\n", seeder.Name)
	}
}

func runBootstrap(ctx context.Context, base repository.Base, cfg *config.Config, log *slog.Logger) error {
	hasher := password.NewHasher(password.Options{
		Cost:      cfg.Security.BcryptCost,
		MinLength: cfg.Security.PasswordMinLength,
	})
	if err := bootstrap.Run(ctx, bootstrap.Deps{
		Users:  repository.NewUserRepository(base),
		Roles:  repository.NewRoleRepository(base),
		Hasher: hasher,
		Config: cfg.Bootstrap,
		Log:    log,
	}); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	return nil
}

func shorten(checksum string) string {
	if len(checksum) <= 12 {
		return checksum
	}
	return checksum[:12]
}
