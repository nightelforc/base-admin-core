package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/nightelforc/base-admin-core/backend/internal/repository"
)

// RunRecord 是某个 seeder 最近一次成功执行的记录。
type RunRecord struct {
	Name       string    `gorm:"column:name"`
	AppliedAt  time.Time `gorm:"column:applied_at"`
	DurationMS int64     `gorm:"column:duration_ms"`
}

// State 是 seed 记账表的快照。
type State struct {
	Table       string
	TableExists bool
	Runs        []RunRecord
}

// Status 只读地读取 seed 记账表：不建表、不写库，迁移还没跑过时返回
// TableExists=false。
func Status(ctx context.Context, base repository.Base) (State, error) {
	state := State{Table: base.Table(TableName)}

	var registered *string
	if err := base.DB(ctx).Raw("SELECT to_regclass(?)::text", state.Table).Row().Scan(&registered); err != nil {
		return state, fmt.Errorf("check seed table: %w", err)
	}
	if registered == nil {
		return state, nil
	}
	state.TableExists = true

	query := fmt.Sprintf("SELECT name, applied_at, duration_ms FROM %s ORDER BY applied_at, name", state.Table)
	if err := base.DB(ctx).Raw(query).Scan(&state.Runs).Error; err != nil {
		return state, fmt.Errorf("read seed runs: %w", err)
	}
	return state, nil
}
