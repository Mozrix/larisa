package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addPaidAtToOrders records when a pending draft order was actually settled, so
// the counter and the owner can tell a paid sale from one still waiting.
func addPaidAtToOrders(ctx context.Context) error {
	return schema.Alter(ctx, "orders", func(table *schema.Blueprint) {
		table.Timestamp("paid_at").Nullable()
	})
}
