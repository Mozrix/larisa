package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTakeawayQueues(ctx context.Context) error {
	return schema.Create(ctx, "takeaway_queues", func(table *schema.Blueprint) {
		table.ForeignUUID("tenant_id").References("tenants").CascadeOnDelete()
		table.Date("queue_date")
		table.BigInteger("last_number")
		table.Primary("tenant_id", "queue_date")
	})
}
