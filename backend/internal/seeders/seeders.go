// Package seeders 注册本项目需要随代码演进的基线数据。
//
// 执行器在 pkg/seed：每个 seeder 幂等、独立事务、成功后写 seed_runs 记账。
// 这里只回答“数据是什么”，不关心怎么跑。
//
// 目前为空：角色、菜单、授权属于 RBAC 内容，等权限模型定稿后按依赖顺序注册
// （roles → menus → grants），避免把临时结构固化进种子数据。
package seeders

import "github.com/nightelforc/base-admin-core/backend/pkg/seed"

// All 是按依赖顺序执行的注册表，顺序即执行顺序。
var All []seed.Seeder
