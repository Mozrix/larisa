package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addEmailVerifiedAtToUsers records when an account proved ownership of its
// email through the OTP challenge. A NULL value keeps the account out of the
// back-office and out of a full session.
func addEmailVerifiedAtToUsers(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.Timestamp("email_verified_at").Nullable()
	})
}
