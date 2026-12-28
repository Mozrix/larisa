package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createEmailOTPCodesTable holds the six-digit codes mailed to an account. Only
// the keyed HMAC-SHA256 digest is stored, so a leaked row cannot be turned back
// into a usable code. consumed_at marks single use and resend invalidation;
// locked_until marks a code burned by five wrong guesses.
func createEmailOTPCodesTable(ctx context.Context) error {
	return schema.Create(ctx, "email_otp_codes", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignUUID("user_id").References("users").CascadeOnDelete()
		table.String("purpose").Length(16)
		table.String("code_hash").Length(64)
		table.Integer("attempts").Default(0)
		table.Timestamp("expires_at")
		table.Timestamp("consumed_at").Nullable()
		table.Timestamp("locked_until").Nullable()
		table.Timestamp("created_at").UseCurrent()

		table.Check("email_otp_codes_purpose_check", "purpose in ('REGISTER', 'LOGIN')")
		table.Index("user_id", "purpose", "created_at")
		table.Index("expires_at")
	})
}
