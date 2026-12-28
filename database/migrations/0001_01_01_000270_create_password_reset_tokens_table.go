package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createPasswordResetTokensTable holds one-time tenant password reset links. Only
// the SHA-256 of a token is stored, so a leaked table row cannot be turned back
// into a working link.
func createPasswordResetTokensTable(ctx context.Context) error {
	return schema.Create(ctx, "password_reset_tokens", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("user_id").References("users").CascadeOnDelete()
		table.String("tenant_id").Length(36).Nullable()
		table.String("token_hash").Length(64).Unique()
		table.String("requested_by").Length(36)
		table.Timestamp("expires_at")
		table.Timestamp("used_at").Nullable()
		table.Timestamp("created_at").UseCurrent()

		table.Index("user_id", "created_at")
		table.Index("expires_at")
	})
}

// expirePasswordResetTokens makes a live link die the moment a newer one is
// issued: a reset link a super admin cannot see must not stay valid behind the
// replacement.
func expirePasswordResetTokens(ctx context.Context) error {
	return schema.Alter(ctx, "password_reset_tokens", func(table *schema.Blueprint) {
		table.Timestamp("expired_at").Nullable()
	})
}
