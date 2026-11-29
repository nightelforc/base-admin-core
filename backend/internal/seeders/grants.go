package seeders

import (
	"context"
	"fmt"

	"github.com/nightelforc/base-admin-core/backend/pkg/seed"
)

// Grants adds the missing role→menu rows for the built-in roles. It only
// inserts: revoking a node the operator added is a deliberate act, not
// something a deploy should do silently (ADR §7.4).
func Grants() seed.Seeder {
	return seed.Seeder{
		Name: "grants",
		Run: func(ctx context.Context, tx seed.Tx) error {
			roles, menus, grants := tx.Table("roles"), tx.Table("menus"), tx.Table("role_menus")
			// Iterate baselineRoles, not the map, so failures are deterministic.
			for _, role := range baselineRoles {
				names, ok := baselineGrants[role.Code]
				if !ok {
					continue
				}
				roleRow, found, err := lookup(ctx, tx, roles, "code", role.Code)
				if err != nil {
					return err
				}
				if !found || roleRow.DeletedAt != nil {
					return fmt.Errorf("角色 %s 不存在或已被软删除，种子顺序应为 roles → menus → grants", role.Code)
				}
				for _, name := range names {
					menuRow, found, err := lookup(ctx, tx, menus, "name", name)
					if err != nil {
						return err
					}
					if !found || menuRow.DeletedAt != nil {
						return fmt.Errorf("角色 %s 的基线授权引用了不存在的菜单 %s，种子顺序应为 roles → menus → grants", role.Code, name)
					}
					if err := tx.Exec(ctx,
						"INSERT INTO "+grants+" (role_id, menu_id, created_at) VALUES (?, ?, now()) ON CONFLICT DO NOTHING",
						roleRow.ID, menuRow.ID); err != nil {
						return fmt.Errorf("grant %s -> %s: %w", role.Code, name, err)
					}
				}
			}
			return nil
		},
	}
}
