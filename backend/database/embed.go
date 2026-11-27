// Package database 内嵌本项目的 SQL 迁移脚本，交给 pkg/migrate 执行。
//
// 这里只放 SQL：执行器在 pkg/migrate，seed 执行器在 pkg/seed、注册表在
// internal/seeders；都不绑定这个目录，换项目时可以整体替换。
package database

import "embed"

// FS 保存全部 .sql 迁移，按文件名字典序应用。
//
//go:embed *.sql
var FS embed.FS
