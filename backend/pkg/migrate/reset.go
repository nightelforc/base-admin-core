package migrate

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ErrResetWithoutPrefix 表示没有配置表前缀。Reset 只删本前缀的表，前缀为空时
// 会覆盖整个 schema，因此直接拒绝。
var ErrResetWithoutPrefix = errors.New("migrate: refusing to reset without a table prefix")

// Reset 删除当前 schema 下所有以 opts.Prefix 开头的表（含记账表），用于本地
// 重建或一次性清库。它只负责删除，不重新迁移：调用方通常在之后立即执行 Run。
//
// dryRun 为 true 时只返回将被删除的表名，不写库。
func Reset(ctx context.Context, opts Options, dryRun bool) ([]string, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	if opts.Prefix == "" {
		return nil, ErrResetWithoutPrefix
	}
	log := opts.log()

	conn, err := connect(ctx, opts.DSN)
	if err != nil {
		return nil, err
	}
	defer closeConn(conn)

	// 与 Run 抢同一把锁：reset 执行期间不能有另一个 Job 正在应用迁移。
	table := accountingTable(opts.Prefix)
	if err := acquireLock(ctx, conn, table, opts.lockWait(), log); err != nil {
		return nil, err
	}
	defer releaseLock(conn, table)

	tables, err := prefixedTables(ctx, conn, opts.Prefix)
	if err != nil {
		return nil, err
	}
	if dryRun || len(tables) == 0 {
		return tables, nil
	}

	if _, err := conn.Exec(ctx, dropTablesStatement(tables)); err != nil {
		return nil, fmt.Errorf("migrate: drop tables: %w", err)
	}
	log.Info("tables dropped", "count", len(tables), "prefix", opts.Prefix)
	return tables, nil
}

// prefixedTables 列出当前 schema 下以 prefix 开头的基表。
func prefixedTables(ctx context.Context, conn *pgx.Conn, prefix string) ([]string, error) {
	rows, err := conn.Query(ctx, `
SELECT tablename
FROM pg_catalog.pg_tables
WHERE schemaname = current_schema() AND starts_with(tablename, $1)
ORDER BY tablename`, prefix)
	if err != nil {
		return nil, fmt.Errorf("migrate: list prefixed tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("migrate: scan table name: %w", err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migrate: iterate table names: %w", err)
	}
	return tables, nil
}

// dropTablesStatement 用一条 DROP TABLE 删除全部表；CASCADE 顺带清理外键依赖，
// 否则被引用的表会因依赖顺序失败。
func dropTablesStatement(tables []string) string {
	quoted := make([]string, len(tables))
	for i, table := range tables {
		quoted[i] = quoteIdentifier(table)
	}
	return "DROP TABLE IF EXISTS " + strings.Join(quoted, ", ") + " CASCADE"
}
