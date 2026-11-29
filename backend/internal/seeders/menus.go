package seeders

import (
	"context"
	"fmt"

	"github.com/nightelforc/base-admin-core/backend/pkg/seed"
)

// Menus creates the built-in navigation and permission nodes. On existing
// built-in rows only the structural fields are corrected; title, icon and the
// display flags stay as the operator left them (§7.4 of the ADR).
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
			return nil
		},
	}
}
