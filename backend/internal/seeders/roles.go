package seeders

import (
	"context"
	"fmt"

	"github.com/nightelforc/base-admin-core/backend/pkg/seed"
)

// Roles creates the built-in roles. Existing rows only get built_in stamped:
// their name, description and sort stay as the operator left them.
func Roles() seed.Seeder {
	return seed.Seeder{
		Name: "roles",
		Run: func(ctx context.Context, tx seed.Tx) error {
			table := tx.Table("roles")
			for _, role := range baselineRoles {
				row, found, err := lookup(ctx, tx, table, "code", role.Code)
				if err != nil {
					return err
				}
				if !found {
					if err := tx.Exec(ctx,
						"INSERT INTO "+table+" (code, name, description, sort, status, built_in) VALUES (?, ?, ?, ?, 1, true)",
						role.Code, role.Name, role.Description, role.Sort); err != nil {
						return fmt.Errorf("insert role %s: %w", role.Code, err)
					}
					continue
				}
				if row.DeletedAt != nil {
					return fmt.Errorf("角色 %s 已被软删除，请恢复或改名后再执行 seed", role.Code)
				}
				if !row.BuiltIn {
					return fmt.Errorf("角色标识 %s 已被非内置角色占用，请改名后再执行 seed", role.Code)
				}
			}
			return nil
		},
	}
}
