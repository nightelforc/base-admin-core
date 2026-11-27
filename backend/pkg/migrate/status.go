package migrate

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Applied 是记账表里的一行。
type Applied struct {
	Name      string
	Checksum  string
	AppliedAt time.Time
	Duration  time.Duration
}

// Modified 是一条本地内容已变、但数据库里已应用过的迁移。
type Modified struct {
	Name     string
	Recorded string
	Current  string
}

// State 是本地迁移文件与数据库记账表的只读对比结果。
//
// Pending、Modified、Missing 三者互不重叠：
//   - Pending：本地有、数据库没有，下次 Run 会执行；
//   - Modified：两边都有但 checksum 不同，Run 会硬失败；
//   - Missing：数据库有、本地没有，说明文件被删了（Run 同样会失败）。
type State struct {
	// Table 是记账表名（含前缀）。
	Table string
	// TableExists 为 false 时说明数据库还没跑过迁移，Applied 为空、Pending 为全部文件。
	TableExists bool
	// Applied 按文件名排序。
	Applied []Applied
	// Pending 按文件名排序。
	Pending []string
	// Modified 按文件名排序。
	Modified []Modified
	// Missing 按文件名排序。
	Missing []string
}

// UpToDate 表示数据库已经应用了全部本地迁移，且没有内容漂移。
func (s State) UpToDate() bool {
	return len(s.Pending) == 0 && len(s.Modified) == 0 && len(s.Missing) == 0
}

// NeedsAttention 表示存在 Run 会拒绝执行的情况（已应用文件被改、文件被删）。
func (s State) NeedsAttention() bool {
	return len(s.Modified) > 0 || len(s.Missing) > 0
}

// Status 只读比对本地迁移与数据库记账表，不建表、不加锁、不写任何数据。
// 它用于 CLI 的 status/dry-run，以及 `migrate check` 的判定基础。
func Status(ctx context.Context, opts Options) (State, error) {
	if err := opts.validate(); err != nil {
		return State{}, err
	}

	files, err := Load(opts.FS, opts.Prefix)
	if err != nil {
		return State{}, err
	}

	conn, err := connect(ctx, opts.DSN)
	if err != nil {
		return State{}, err
	}
	defer closeConn(conn)

	table := accountingTable(opts.Prefix)
	state := State{Table: table}

	if err := conn.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", quoteIdentifier(table)).Scan(&state.TableExists); err != nil {
		return State{}, fmt.Errorf("migrate: look up %s: %w", table, err)
	}
	if !state.TableExists {
		for _, file := range files {
			state.Pending = append(state.Pending, file.Name)
		}
		return state, nil
	}

	rows, err := loadAppliedDetails(ctx, conn, table)
	if err != nil {
		return State{}, err
	}
	state.Applied = rows

	local := make(map[string]struct{}, len(files))
	for _, file := range files {
		local[file.Name] = struct{}{}
	}
	applied := make(map[string]Applied, len(rows))
	for _, row := range rows {
		applied[row.Name] = row
	}

	for _, file := range files {
		row, ok := applied[file.Name]
		if !ok {
			state.Pending = append(state.Pending, file.Name)
			continue
		}
		if row.Checksum != file.Checksum {
			state.Modified = append(state.Modified, Modified{
				Name:     file.Name,
				Recorded: row.Checksum,
				Current:  file.Checksum,
			})
		}
	}
	for _, row := range rows {
		if _, ok := local[row.Name]; !ok {
			state.Missing = append(state.Missing, row.Name)
		}
	}
	return state, nil
}

func loadAppliedDetails(ctx context.Context, conn *pgx.Conn, table string) ([]Applied, error) {
	rows, err := conn.Query(ctx, fmt.Sprintf(
		"SELECT filename, checksum, applied_at, duration_ms FROM %s ORDER BY filename",
		quoteIdentifier(table),
	))
	if err != nil {
		return nil, fmt.Errorf("migrate: read applied migrations: %w", err)
	}
	defer rows.Close()

	var applied []Applied
	for rows.Next() {
		var row Applied
		var durationMS int64
		if err := rows.Scan(&row.Name, &row.Checksum, &row.AppliedAt, &durationMS); err != nil {
			return nil, fmt.Errorf("migrate: scan applied migration: %w", err)
		}
		row.Duration = time.Duration(durationMS) * time.Millisecond
		applied = append(applied, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("migrate: iterate applied migrations: %w", err)
	}
	return applied, nil
}
