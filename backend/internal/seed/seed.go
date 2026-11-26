// Package seed 执行可重复运行的基线数据填充。
//
// 与迁移的分工：
//   - 迁移（pkg/migrate）是一次性的、不可变的结构变更，checksum 固定；
//   - seeder 每次部署都跑，按业务自然键 upsert，让各环境自动对齐。
//
// 每个 seeder 必须幂等：重复执行不产生重复数据，也不覆盖运营已经手工修改过的
// 字段（需要"以代码为准"的内置行才显式更新）。每个 seeder 在独立事务里运行，
// 失败只回滚该 seeder，便于定位与重跑。
package seed

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/nightelforc/base-admin-core/backend/internal/repository"
)

// Seeder 是一条数据填充步骤。Name 用于日志与错误定位，必须唯一。
//
// Run 收到的 Base 已经绑定在事务上，直接调用 repository 的方法即可；异常返回
// error 会回滚整个 seeder。
type Seeder struct {
	Name string
	Run  func(ctx context.Context, tx repository.Base) error
}

// All 是按顺序执行的注册表。
//
// 目前为空：角色、菜单、权限的种子要等 RBAC 模型定稿后再加（Stage 3）。默认
// 的 migrate 流程仍然会调用 Run，空表时只记一行日志。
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

	seen := make(map[string]struct{}, len(seeders))
	applied := 0
	for _, seeder := range seeders {
		if seeder.Name == "" {
			return applied, fmt.Errorf("seed: seeder #%d has no name", applied)
		}
		if _, ok := seen[seeder.Name]; ok {
			return applied, fmt.Errorf("seed: duplicate seeder name %q", seeder.Name)
		}
		seen[seeder.Name] = struct{}{}
		if seeder.Run == nil {
			return applied, fmt.Errorf("seed: %s has no Run function", seeder.Name)
		}

		started := time.Now()
		if err := base.Transaction(ctx, func(tx repository.Base) error {
			return seeder.Run(ctx, tx)
		}); err != nil {
			return applied, fmt.Errorf("seed %s: %w", seeder.Name, err)
		}
		applied++
		log.Info("seed applied", "seeder", seeder.Name, "duration", time.Since(started).String())
	}
	return applied, nil
}
