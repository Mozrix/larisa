package migrations

import (
	"context"

	"go.laravel.com/db"
)

func reserveActiveSubscriptionAmounts(ctx context.Context) error {
	// Legacy invoices all used code zero and may share their plan's price.
	_, err := db.Exec(ctx, `create unique index payment_intents_subscription_active_amount_unique
on payment_intents (final_amount)
where type = 'SUBSCRIPTION' and status = 'PENDING' and unique_code > 0`)

	return err
}
