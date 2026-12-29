package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Bounds shared with the validators: orders cap one cart line at 100000
// (handlers/orders/orders.go) and a restock request at 1000000
// (handlers/restockrequests/restockrequests.go). The checks below keep a write
// that skips those validators from parking an absurd quantity in the column.
const (
	maxOrderItemQuantity = 100000
	maxRestockRequestQty = 1000000
)

// Pre-check before Up, run on the target database (both should return 0):
//
//	select count(*) from order_items where quantity <= 0 or quantity > 100000;
//	select count(*) from restock_requests where requested_qty <= 0 or requested_qty > 1000000;
//
// capQuantityChecks adds the upper bound to the existing positivity check on
// order_items.quantity and gives restock_requests.requested_qty the range check
// it never had.
func capQuantityChecks(ctx context.Context) error {
	if err := schema.Alter(ctx, "order_items", func(table *schema.Blueprint) {
		table.DropCheck("order_items_quantity_check")
		table.Check("order_items_quantity_check", "quantity > 0 and quantity <= 100000")
	}); err != nil {
		return err
	}

	return schema.Alter(ctx, "restock_requests", func(table *schema.Blueprint) {
		table.Check("restock_requests_requested_qty_check", "requested_qty > 0 and requested_qty <= 1000000")
	})
}

// uncapQuantityChecks is the manual rollback for capQuantityChecks. Migrations
// here are forward-only, so it is not registered in All; run it by hand only
// after the rows that need the wider range are gone.
func uncapQuantityChecks(ctx context.Context) error {
	if err := schema.Alter(ctx, "order_items", func(table *schema.Blueprint) {
		table.DropCheck("order_items_quantity_check")
		table.Check("order_items_quantity_check", "quantity > 0")
	}); err != nil {
		return err
	}

	return schema.Alter(ctx, "restock_requests", func(table *schema.Blueprint) {
		table.DropCheck("restock_requests_requested_qty_check")
	})
}
