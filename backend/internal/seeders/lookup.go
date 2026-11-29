package seeders

import (
	"context"
	"fmt"
	"time"

	"github.com/nightelforc/base-admin-core/backend/pkg/seed"
)

// lookupRow finds a natural-key record including soft-deleted ones. The ADR
// requires that a soft-deleted built-in row is reported instead of silently
// producing a second, live row with the same natural key (§7.4).
type lookupRow struct {
	ID        int64
	DeletedAt *time.Time
	BuiltIn   bool
}

func lookup(ctx context.Context, tx seed.Tx, table, column, value string) (lookupRow, bool, error) {
	var row lookupRow
	result := tx.DB.WithContext(ctx).
		Raw("SELECT id, deleted_at, built_in FROM "+table+" WHERE "+column+" = ? "+
			"ORDER BY (deleted_at IS NULL) DESC, id ASC LIMIT 1", value).
		Scan(&row)
	if result.Error != nil {
		return lookupRow{}, false, fmt.Errorf("lookup %s.%s=%s: %w", table, column, value, result.Error)
	}
	return row, result.RowsAffected > 0, nil
}
