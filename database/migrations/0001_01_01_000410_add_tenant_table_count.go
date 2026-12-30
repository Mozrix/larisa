package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addTenantTableCount(ctx context.Context) error {
	return schema.Alter(ctx, "tenants", func(table *schema.Blueprint) {
		table.Integer("table_count").Default(10)
		table.Check("tenants_table_count_check", "table_count between 1 and 999")
	})
}
