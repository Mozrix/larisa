package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addCurrentStockNonNegativeCheck keeps raw material stock from ever going
// negative at the database level, so no future code path can write a minus
// balance even if an application guard is missed.
func addCurrentStockNonNegativeCheck(ctx context.Context) error {
	return schema.Alter(ctx, "raw_materials", func(table *schema.Blueprint) {
		table.Check("raw_materials_current_stock_check", "current_stock >= 0")
	})
}
