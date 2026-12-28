package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addPINFailedEventToSecurityLogs widens the audit trail so a rejected terminal
// PIN is recorded apart from a failed password sign-in. Only the event name
// travels into the check; the six-digit PIN never does.
func addPINFailedEventToSecurityLogs(ctx context.Context) error {
	return schema.Alter(ctx, "security_logs", func(table *schema.Blueprint) {
		table.DropCheck("security_logs_event_type_check")
		table.Check("security_logs_event_type_check",
			"event_type in ('LOGIN_FAILED', 'PIN_FAILED', 'PIN_LOCKOUT', 'RATE_LIMITED', 'SQLI_SUSPECT', "+
				"'PASSWORD_RESET_REQUESTED', 'PASSWORD_RESET', 'PASSWORD_RESET_COMPLETED', "+
				"'OTP_SENT', 'OTP_FAILED', 'OTP_LOCKOUT')")
	})
}
