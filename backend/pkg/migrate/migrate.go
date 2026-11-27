// Package migrate 按顺序恰好应用一次内嵌的 SQL 迁移。
//
// 设计说明：
//   - SQL 文件是唯一事实来源（不用 AutoMigrate），因此物理 schema 可评审，
//     且在各环境中保持一致。
//   - 每个文件都以 {{prefix}} 为模板；执行器替换配置的 DB_TABLE_PREFIX，
//     使多套部署可以共用同一个 PostgreSQL schema。
//   - 每个文件在一个事务内执行，并以 SHA-256 校验和记录。已应用文件的校验和
//     发生变化是硬错误：绝不修改已应用的迁移，应新增一条。
//   - 以迁移表为键的 PostgreSQL 咨询锁防止两个副本在启动时并发迁移；等锁有
//     预算，不会把 Job 无限期挂住。
//   - 每个迁移会话设置 lock_timeout 与 statement_timeout：被占用的表在几秒内
//     报错后交给 Job 重试，而不是一直等到进程被杀。
//   - 以 `-- migrate:no-transaction` 开头的文件不包事务，只允许单条幂等语句
//     （如 CREATE INDEX CONCURRENTLY）。文件内永远不写 BEGIN/COMMIT。
//   - 文件名遵循 NNNN_snake_case.sql：四位编号严格递增，编码固定 UTF-8 + LF，
//     否则 checksum 会因平台而异。
package migrate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// PrefixPlaceholder 是由配置的表前缀替换的占位记号。
const PrefixPlaceholder = "{{prefix}}"

// NoTransactionDirective 放在文件开头的行注释里，声明该迁移不包事务。
const NoTransactionDirective = "-- migrate:no-transaction"

// 默认超时。0 值在 Options 中表示“使用默认值”，负值表示“不设上限”。
const (
	// DefaultLockTimeout 是单条语句等表锁的上限。3s 足够让正常 DDL 拿到锁，
	// 又能让被长事务占用的表快速失败，交给 Job 的 backoff 重试。
	DefaultLockTimeout = 3 * time.Second
	// DefaultStatementTimeout 是单条迁移语句的执行上限。大表回填通常远小于 5m；
	// 真正需要更久的迁移应在文件里分段，而不是关掉超时。
	DefaultStatementTimeout = 5 * time.Minute
	// DefaultLockWait 是等 advisory lock 的总预算。拿不到说明另一个副本正在迁移。
	DefaultLockWait = 30 * time.Second

	lockRetryInterval = time.Second
	connectTimeout    = 30 * time.Second
)

var (
	// prefixPattern 约束标识符插值：前缀会原样进入 DDL，因此除小写标识符外一律拒绝。
	prefixPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$|^$`)

	// migrationNamePattern 固定文件名形态，使编号顺序与文件顺序一致。
	migrationNamePattern = regexp.MustCompile(`^([0-9]{4})_[a-z0-9]+(?:_[a-z0-9]+)*\.sql$`)

	utf8BOM = []byte{0xEF, 0xBB, 0xBF}
)

// 迁移过程中可被调用方判别的错误类别。
var (
	// ErrLockUnavailable 表示 DDL 需要等待的表锁被别的会话占用（SQLSTATE 55P03），
	// 通常重试即可，不需要改代码。
	ErrLockUnavailable = errors.New("database object is locked by another session")
	// ErrStatementTimeout 表示语句超过 statement_timeout（SQLSTATE 57014）。
	ErrStatementTimeout = errors.New("migration statement exceeded statement_timeout")
)

// File 是一条准备应用的迁移。
type File struct {
	Name     string
	SQL      string
	Checksum string
}

// Options 描述一次迁移运行。
type Options struct {
	// FS 持有 .sql 迁移文件；由调用方嵌入。
	FS fs.FS
	// DSN 是 PostgreSQL 连接串。
	DSN string
	// Prefix 替换 {{prefix}}，并用于命名记账表。
	Prefix string
	// Log 接收进度与失败记录；为 nil 时回落到 slog.Default。
	Log *slog.Logger

	// LockTimeout 限制单条语句等表锁的时长；0 表示 DefaultLockTimeout，负值表示不设限。
	LockTimeout time.Duration
	// StatementTimeout 限制单条迁移语句的执行时长；0 表示 DefaultStatementTimeout，
	// 负值表示不设限。
	StatementTimeout time.Duration
	// LockWait 是等 advisory lock 的预算；0 表示 DefaultLockWait，负值表示只尝试一次。
	LockWait time.Duration
}

// Run 应用全部待执行迁移，并返回执行了多少条。
func Run(ctx context.Context, opts Options) (int, error) {
	if err := opts.validate(); err != nil {
		return 0, err
	}
	log := opts.log()

	files, err := Load(opts.FS, opts.Prefix)
	if err != nil {
		return 0, err
	}

	conn, err := connect(ctx, opts.DSN)
	if err != nil {
		return 0, err
	}
	defer closeConn(conn)

	table := accountingTable(opts.Prefix)

	if err := applySessionTimeouts(ctx, conn, opts); err != nil {
		return 0, err
	}
	if err := acquireLock(ctx, conn, table, opts.lockWait(), log); err != nil {
		return 0, err
	}
	defer releaseLock(conn, table)

	if err := ensureMigrationsTable(ctx, conn, table); err != nil {
		return 0, err
	}

	rows, err := loadAppliedDetails(ctx, conn, table)
	if err != nil {
		return 0, err
	}
	applied := make(map[string]string, len(rows))
	for _, row := range rows {
		applied[row.Name] = row.Checksum
	}

	// 先整体校验，再开始应用：如果被改坏的是“排在待应用文件之后”的那条，
	// 边循环边检查会让前面的 pending 已经提交、库前进了一半。这里失败则一条
	// 都不执行。
	for _, file := range files {
		if checksum, ok := applied[file.Name]; ok && checksum != file.Checksum {
			return 0, fmt.Errorf(
				"migrate: %s was modified after being applied (recorded %s, current %s); add a new migration instead",
				file.Name, short(checksum), short(file.Checksum))
		}
	}

	pending := 0
	for _, file := range files {
		if _, ok := applied[file.Name]; ok {
			continue
		}

		started := time.Now()
		if err := applyFile(ctx, conn, table, file); err != nil {
			return pending, err
		}
		pending++
		log.Info("migration applied", "file", file.Name, "duration", time.Since(started).String())
	}

	if pending == 0 {
		log.Info("database schema is up to date")
	}
	return pending, nil
}

// Load 读取、排序、校验并渲染每一条内嵌迁移。
func Load(fsys fs.FS, prefix string) ([]File, error) {
	if fsys == nil {
		return nil, fmt.Errorf("migrate: no migration filesystem provided")
	}
	if !prefixPattern.MatchString(prefix) {
		return nil, fmt.Errorf("migrate: invalid table prefix %q", prefix)
	}

	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("migrate: list migrations: %w", err)
	}

	// 大小写不敏感地收集 .sql：像 0001_INIT.SQL 这种文件也必须报错，而不是被
	// fs.Glob("*.sql") 静默忽略。
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(entry.Name()), ".sql") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	files := make([]File, 0, len(names))
	previous := -1
	for _, name := range names {
		match := migrationNamePattern.FindStringSubmatch(name)
		if match == nil {
			return nil, fmt.Errorf("migrate: %s does not follow the NNNN_snake_case.sql naming convention", name)
		}
		number, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, fmt.Errorf("migrate: %s has an invalid sequence number: %w", name, err)
		}
		if number == previous {
			return nil, fmt.Errorf("migrate: %s reuses migration number %04d", name, number)
		}
		previous = number

		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("migrate: read %s: %w", name, err)
		}
		if bytes.HasPrefix(raw, utf8BOM) {
			return nil, fmt.Errorf("migrate: %s starts with a UTF-8 BOM; save it as plain UTF-8", name)
		}
		if bytes.Contains(raw, []byte("\r\n")) {
			return nil, fmt.Errorf("migrate: %s uses CRLF line endings; LF is required so checksums match on every platform", name)
		}
		if len(bytes.TrimSpace(raw)) == 0 {
			return nil, fmt.Errorf("migrate: %s is empty", name)
		}
		if len(splitStatements(string(raw))) == 0 {
			return nil, fmt.Errorf("migrate: %s contains no SQL statement", name)
		}

		sum := sha256.Sum256(raw)
		file := File{
			Name:     name,
			SQL:      Render(string(raw), prefix),
			Checksum: hex.EncodeToString(sum[:]),
		}
		// 在 Load 阶段就拒绝非法的 no-transaction 文件，status/dry-run 也能提前
		// 暴露它，而不是等 Job 应用到一半。
		if err := validateNoTransaction(file); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

// Render 替换表前缀占位符。
func Render(script, prefix string) string {
	return strings.ReplaceAll(script, PrefixPlaceholder, prefix)
}

// validate 检查执行迁移所需的最小前提。
func (o Options) validate() error {
	if o.FS == nil {
		return fmt.Errorf("migrate: no migration filesystem provided")
	}
	if !prefixPattern.MatchString(o.Prefix) {
		return fmt.Errorf("migrate: invalid table prefix %q", o.Prefix)
	}
	return nil
}

func (o Options) log() *slog.Logger {
	if o.Log != nil {
		return o.Log
	}
	return slog.Default()
}

func (o Options) lockTimeout() time.Duration {
	if o.LockTimeout == 0 {
		return DefaultLockTimeout
	}
	return o.LockTimeout
}

func (o Options) statementTimeout() time.Duration {
	if o.StatementTimeout == 0 {
		return DefaultStatementTimeout
	}
	return o.StatementTimeout
}

func (o Options) lockWait() time.Duration {
	if o.LockWait == 0 {
		return DefaultLockWait
	}
	return o.LockWait
}

// validateNoTransaction 保证声明了 no-transaction 的文件确实只有一条语句：
// 没有事务包裹时，多条语句失败会留下部分状态。
func validateNoTransaction(file File) error {
	if !noTransaction(file.SQL) {
		return nil
	}
	if got := len(splitStatements(file.SQL)); got != 1 {
		return fmt.Errorf(
			"migrate: %s sets %q but contains %d statements; a non-transactional migration must be a single idempotent statement",
			file.Name, NoTransactionDirective, got)
	}
	return nil
}

func connect(ctx context.Context, dsn string) (*pgx.Conn, error) {
	connConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("migrate: parse database dsn: %w", err)
	}
	// 简单协议允许把整个迁移文件（多条语句）作为事务内的一次 Exec 发送。
	connConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()

	conn, err := pgx.ConnectConfig(connectCtx, connConfig)
	if err != nil {
		return nil, fmt.Errorf("migrate: connect: %w", err)
	}
	return conn, nil
}

func closeConn(conn *pgx.Conn) {
	closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = conn.Close(closeCtx)
}

func accountingTable(prefix string) string {
	return prefix + "schema_migrations"
}

// applySessionTimeouts 在会话级设置超时：事务内的 SET LOCAL 只能覆盖当前事务，
// 而 no-transaction 文件与建表语句也在会话里执行，所以一次设好更不容易漏。
func applySessionTimeouts(ctx context.Context, conn *pgx.Conn, opts Options) error {
	if d := opts.lockTimeout(); d > 0 {
		if _, err := conn.Exec(ctx, "SELECT set_config('lock_timeout', $1, false)", millis(d)); err != nil {
			return fmt.Errorf("migrate: set lock_timeout: %w", err)
		}
	}
	if d := opts.statementTimeout(); d > 0 {
		if _, err := conn.Exec(ctx, "SELECT set_config('statement_timeout', $1, false)", millis(d)); err != nil {
			return fmt.Errorf("migrate: set statement_timeout: %w", err)
		}
	}
	return nil
}

// acquireLock 用 try-lock 轮询，避免 pg_advisory_lock 在另一个副本卡住时无限等待。
func acquireLock(ctx context.Context, conn *pgx.Conn, table string, wait time.Duration, log *slog.Logger) error {
	started := time.Now()
	warned := false
	for {
		var acquired bool
		if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1, 0))", table).Scan(&acquired); err != nil {
			return fmt.Errorf("migrate: acquire advisory lock: %w", err)
		}
		if acquired {
			return nil
		}
		if wait <= 0 || time.Since(started) >= wait {
			if wait <= 0 {
				return fmt.Errorf("migrate: another migration is running: advisory lock on %q is held", table)
			}
			return fmt.Errorf("migrate: another migration is running: advisory lock on %q was not acquired within %s", table, wait)
		}
		if !warned {
			log.Info("waiting for the migration lock", "lock", table, "wait", wait.String())
			warned = true
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(lockRetryInterval):
		}
	}
}

func releaseLock(conn *pgx.Conn, table string) {
	unlockCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = conn.Exec(unlockCtx, "SELECT pg_advisory_unlock(hashtextextended($1, 0))", table)
}

func ensureMigrationsTable(ctx context.Context, conn *pgx.Conn, table string) error {
	stmt := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
		filename    text        PRIMARY KEY,
		checksum    text        NOT NULL,
		applied_at  timestamptz NOT NULL DEFAULT now(),
		duration_ms bigint      NOT NULL DEFAULT 0
	)`, quoteIdentifier(table))
	if _, err := conn.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("migrate: create migrations table: %w", translateError(err))
	}
	return nil
}

// execer 同时覆盖 *pgx.Conn 与 pgx.Tx：记账语句在事务内外都要执行。
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func applyFile(ctx context.Context, conn *pgx.Conn, table string, file File) error {
	body := strings.TrimSpace(file.SQL)
	if body == "" {
		return fmt.Errorf("migrate: %s is empty", file.Name)
	}

	if noTransaction(body) {
		started := time.Now()
		if _, err := conn.Exec(ctx, body); err != nil {
			return fmt.Errorf("migrate: apply %s: %w", file.Name, translateError(err))
		}
		return recordApplied(ctx, conn, table, file, time.Since(started))
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("migrate: begin %s: %w", file.Name, err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	started := time.Now()
	if _, err := tx.Exec(ctx, body); err != nil {
		return fmt.Errorf("migrate: apply %s: %w", file.Name, translateError(err))
	}
	if err := recordApplied(ctx, tx, table, file, time.Since(started)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("migrate: commit %s: %w", file.Name, err)
	}
	return nil
}

func recordApplied(ctx context.Context, db execer, table string, file File, elapsed time.Duration) error {
	insert := fmt.Sprintf(
		"INSERT INTO %s (filename, checksum, duration_ms) VALUES ($1, $2, $3)",
		quoteIdentifier(table),
	)
	if _, err := db.Exec(ctx, insert, file.Name, file.Checksum, elapsed.Milliseconds()); err != nil {
		return fmt.Errorf("migrate: record %s: %w", file.Name, err)
	}
	return nil
}

// translateError 把 PostgreSQL 里"重试即可"的两类失败挑出来，让 Job 的
// 退出码与日志能直接说明该怎么处理。
func translateError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "55P03": // lock_not_available：lock_timeout 或 NOWAIT 等锁失败
		return fmt.Errorf("%w: %s; retry later", ErrLockUnavailable, pgErr.Message)
	case "57014": // query_canceled：区分 statement_timeout 与调用方取消
		if strings.Contains(pgErr.Message, "statement timeout") {
			return fmt.Errorf("%w: %s", ErrStatementTimeout, pgErr.Message)
		}
	}
	return err
}

// quoteIdentifier 渲染一个可信（已经校验过）的标识符。
func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func short(checksum string) string {
	if len(checksum) <= 12 {
		return checksum
	}
	return checksum[:12]
}

func millis(d time.Duration) string {
	return strconv.FormatInt(d.Milliseconds(), 10) + "ms"
}
