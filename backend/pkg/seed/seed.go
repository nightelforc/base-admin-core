// Package seed 执行可重复运行的基线数据填充。
//
// 与迁移的分工：
//   - 迁移（pkg/migrate）是一次性的、不可变的结构变更，checksum 固定；
//   - seeder 每次部署都跑，按业务自然键幂等写入，让各环境自动对齐。
//
// 这个包只管“怎么跑”：注册表与具体数据留在 internal/seeders，表名由调用方注入，
// 因此它不依赖 internal/，可以和 pkg/migrate 一样被别的项目直接复用。
//
// 每个 seeder 在独立事务里运行，失败只回滚该 seeder，便于定位与重跑；成功后
// 在同一个事务里写 seed_runs 记账。
package seed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
)

// TableName 是记账表名，不含表前缀。
const TableName = "seed_runs"

// Options 是执行 seed 所需的依赖。
type Options struct {
	DB *gorm.DB
	// Table 把逻辑表名解析成带前缀的物理表名，通常直接传 repository.Base.Table，
	// 保证 seeder 写出的表名与 model、repository 完全一致。
	Table func(string) string
	Log   *slog.Logger
}

// Tx 是一个 seeder 事务内的句柄。
type Tx struct {
	DB    *gorm.DB
	table func(string) string
}

// Table 返回带前缀的表名。
func (t Tx) Table(name string) string { return t.table(name) }

// Exec 在事务内执行一条 SQL。
func (t Tx) Exec(ctx context.Context, query string, args ...any) error {
	return t.DB.WithContext(ctx).Exec(query, args...).Error
}

// Seeder 是一条数据填充步骤。Name 用于日志、错误定位与记账，必须唯一。
//
// Run 会被执行多次，必须幂等；返回 error 会回滚该 seeder 的全部写入。
type Seeder struct {
	Name string
	Run  func(ctx context.Context, tx Tx) error
}

// Result 是一个 seeder 的执行结果。
type Result struct {
	Name     string
	Duration time.Duration
}

// Run 按给定顺序执行 seeders，每个 seeder 一个事务，返回已经完成的步骤。
// 失败时返回已完成的步骤与错误，便于日志定位。
func Run(ctx context.Context, opts Options, seeders []Seeder) ([]Result, error) {
	if err := Validate(seeders); err != nil {
		return nil, err
	}
	if len(seeders) == 0 {
		return nil, nil
	}
	if opts.DB == nil || opts.Table == nil {
		return nil, errors.New("seed: database is not configured")
	}

	results := make([]Result, 0, len(seeders))
	for _, seeder := range seeders {
		started := time.Now()
		var elapsed time.Duration
		err := opts.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := seeder.Run(ctx, Tx{DB: tx, table: opts.Table}); err != nil {
				return err
			}
			// 记账与数据在同一个事务：要么都成功，要么都回滚。
			elapsed = time.Since(started)
			return recordRun(ctx, tx, opts.Table, seeder.Name, elapsed)
		})
		if err != nil {
			return results, fmt.Errorf("seed %s: %w", seeder.Name, err)
		}
		results = append(results, Result{Name: seeder.Name, Duration: elapsed})
		if opts.Log != nil {
			opts.Log.Info("seed finished", "seeder", seeder.Name, "duration", elapsed.String())
		}
	}
	return results, nil
}

// Validate 在执行任何 seeder 之前检查注册表，避免跑到一半才发现配置错误。
func Validate(seeders []Seeder) error {
	seen := make(map[string]struct{}, len(seeders))
	for i, seeder := range seeders {
		if seeder.Name == "" {
			return fmt.Errorf("seed: seeder #%d has no name", i)
		}
		if _, ok := seen[seeder.Name]; ok {
			return fmt.Errorf("seed: duplicate seeder name %q", seeder.Name)
		}
		seen[seeder.Name] = struct{}{}
		if seeder.Run == nil {
			return fmt.Errorf("seed: %s has no Run function", seeder.Name)
		}
	}
	return nil
}

// recordRun 记录一次成功执行；重复执行覆盖上一次的时间与耗时。
func recordRun(ctx context.Context, tx *gorm.DB, table func(string) string, name string, elapsed time.Duration) error {
	query := fmt.Sprintf(
		"INSERT INTO %s (name, applied_at, duration_ms) VALUES (?, now(), ?) "+
			"ON CONFLICT (name) DO UPDATE SET applied_at = EXCLUDED.applied_at, duration_ms = EXCLUDED.duration_ms",
		table(TableName))
	if err := tx.WithContext(ctx).Exec(query, name, elapsed.Milliseconds()).Error; err != nil {
		return fmt.Errorf("record seed run: %w", err)
	}
	return nil
}
