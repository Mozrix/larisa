package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// dropRequestedByFromPasswordResetTokens removes the admin stamp: a reset link
// is now requested by the owner themself through the public forgot-password
// form, so there is no super admin to record.
func dropRequestedByFromPasswordResetTokens(ctx context.Context) error {
	return schema.Alter(ctx, "password_reset_tokens", func(table *schema.Blueprint) {
		table.DropColumn("requested_by")
	})
}
