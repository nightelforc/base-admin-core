// Package seed 执行可重复运行的基线数据填充。
//
// 与迁移的分工：
//   - 迁移（pkg/migrate）是一次性的、不可变的结构变更，checksum 固定；
//   - seeder 每次部署都跑，按业务自然键 upsert，让各环境自动对齐。
//
// 每个 seeder 必须幂等：重复执行不产生重复数据，也不覆盖运营已经手工修改过的
// 字段（需要"以代码为准"的内置行才显式更新）。每个 seeder 在独立事务里运行，
// 失败只回滚该 seeder，便于定位与重跑；成功后在同一个事务里写 seed_runs。
package seed

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nightelforc/base-admin-core/backend/internal/repository"
)

// TableName is the bookkeeping table written after every successful seeder.
const TableName = "seed_runs"

// Seeder 是一条数据填充步骤。Name 用于日志与错误定位，必须唯一。
//
// Run 收到的 Base 已经绑定在事务上，直接调用 repository 的方法即可；异常返回
// error 会回滚整个 seeder。
type Seeder struct {
	Name string
	Run  func(ctx context.Context, tx repository.Base) error
}

// All 是按依赖顺序执行的注册表。目前没有需要随代码演进的数据：角色、菜单、
// 授权等 RBAC 内容要等权限模型定稿后再注册，避免把临时结构固化进 seed。
var All = []Seeder{}

// Run 按注册顺序执行 seeders，每个 seeder 一个事务，返回成功的数量。
func Run(ctx context.Context, base repository.Base, seeders []Seeder, log *slog.Logger) (int, error) {
	if log == nil {
		log = slog.Default()
	}
	if len(seeders) == 0 {
		log.Info("no seeders registered; skipping")
		return 0, nil
	}

	if err := validate(seeders); err != nil {
		return 0, err
	}

	applied := 0
	for _, seeder := range seeders {
		started := time.Now()
		var elapsed time.Duration
		if err := base.Transaction(ctx, func(tx repository.Base) error {
			if err := seeder.Run(ctx, tx); err != nil {
				return err
			}
			// 记账与数据在同一个事务：要么都成功，要么都回滚。
			elapsed = time.Since(started)
			return recordRun(ctx, tx, seeder.Name, elapsed)
		}); err != nil {
			return applied, fmt.Errorf("seed %s: %w", seeder.Name, err)
		}
		applied++
		log.Info("seed finished", "seeder", seeder.Name, "duration", elapsed.String())
	}
	return applied, nil
}

// validate 在执行任何 seeder 之前检查注册表，避免跑到一半才发现配置错误。
func validate(seeders []Seeder) error {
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
func recordRun(ctx context.Context, tx repository.Base, name string, elapsed time.Duration) error {
	query := fmt.Sprintf(
		"INSERT INTO %s (name, applied_at, duration_ms) VALUES (?, now(), ?) "+
			"ON CONFLICT (name) DO UPDATE SET applied_at = EXCLUDED.applied_at, duration_ms = EXCLUDED.duration_ms",
		tx.Table(TableName))
	if err := tx.DB(ctx).Exec(query, name, elapsed.Milliseconds()).Error; err != nil {
		return fmt.Errorf("record seed run: %w", err)
	}
	return nil
}
