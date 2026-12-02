package seeders

import (
	"context"
	"fmt"

	"github.com/nightelforc/base-admin-core/backend/pkg/seed"
)

// Menus 创建内置导航与权限节点。对已存在的内置行只纠正结构字段；
// title、icon 和展示开关保持运营改过的值（ADR §7.4）。
func Menus() seed.Seeder {
	return seed.Seeder{
		Name: "menus",
		Run: func(ctx context.Context, tx seed.Tx) error {
			table := tx.Table("menus")
			ids := make(map[string]int64, len(baselineMenus))
			for _, menu := range baselineMenus {
				parentID := int64(0)
				if menu.Parent != "" {
					id, ok := ids[menu.Parent]
					if !ok {
						return fmt.Errorf("菜单 %s 的上级 %s 不在基线数据里或排在其后", menu.Name, menu.Parent)
					}
					parentID = id
				}

				row, found, err := lookup(ctx, tx, table, "name", menu.Name)
				if err != nil {
					return err
				}
				if !found {
					var id int64
					if err := tx.DB.WithContext(ctx).Raw(
						"INSERT INTO "+table+" (parent_id, type, name, title, path, component, redirect, icon, link, permission, sort, visible, keep_alive, affix_tab, status, built_in) "+
							"VALUES (?, ?, ?, ?, ?, ?, '', ?, '', ?, ?, true, false, ?, 1, true) RETURNING id",
						parentID, menu.Type, menu.Name, menu.Title, menu.Path, menu.Component,
						menu.Icon, menu.Permission, menu.Sort, menu.AffixTab,
					).Row().Scan(&id); err != nil {
						return fmt.Errorf("insert menu %s: %w", menu.Name, err)
					}
					ids[menu.Name] = id
					continue
				}
				if row.DeletedAt != nil {
					return fmt.Errorf("菜单 %s 已被软删除，请恢复或改名后再执行 seed", menu.Name)
				}
				if !row.BuiltIn {
					return fmt.Errorf("菜单标识 %s 已被非内置菜单占用，请改名后再执行 seed", menu.Name)
				}
				if err := tx.Exec(ctx,
					"UPDATE "+table+" SET parent_id = ?, type = ?, path = ?, component = ?, redirect = '', link = '', permission = ?, updated_at = now() WHERE id = ?",
					parentID, menu.Type, menu.Path, menu.Component, menu.Permission, row.ID); err != nil {
					return fmt.Errorf("update menu %s: %w", menu.Name, err)
				}
				ids[menu.Name] = row.ID
			}

			// 下线已从基线移除的内置菜单。软删后其权限码与路由都不再参与查询；
			// role_menus 里的授权行按 ADR §5 保留，恢复菜单即恢复授权。
			for _, name := range retiredMenuNames {
				if err := tx.Exec(ctx,
					"UPDATE "+table+" SET deleted_at = now(), updated_at = now() WHERE name = ? AND built_in = true AND deleted_at IS NULL",
					name); err != nil {
					return fmt.Errorf("retire menu %s: %w", name, err)
				}
			}
			return nil
		},
	}
}
