// Package seeders 注册本项目需要随代码演进的基线数据。
//
// 执行器在 pkg/seed：每个 seeder 幂等、独立事务、成功后写 seed_runs 记账。
// 这里只回答“数据是什么”，不关心怎么跑。
//
// 基线模型见 docs/adr/0001-rbac-permission-model.md：角色、菜单、授权按
// roles → menus → grants 的顺序注册，后者依赖前两者的自然键。
package seeders

import "github.com/nightelforc/base-admin-core/backend/pkg/seed"

// All 是按依赖顺序执行的注册表，顺序即执行顺序。
var All = []seed.Seeder{
	Roles(),
	Menus(),
	Grants(),
}
