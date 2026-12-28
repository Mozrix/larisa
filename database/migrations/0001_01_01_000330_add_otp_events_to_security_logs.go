package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addOTPEventsToSecurityLogs widens the audit trail so OTP delivery, failed
// guesses, and lockouts are recorded beside the sign-in events. Only the event
// names travel into the check; the code itself never does.
func addOTPEventsToSecurityLogs(ctx context.Context) error {
	return schema.Alter(ctx, "security_logs", func(table *schema.Blueprint) {
		table.DropCheck("security_logs_event_type_check")
		table.Check("security_logs_event_type_check",
			"event_type in ('LOGIN_FAILED', 'PIN_LOCKOUT', 'RATE_LIMITED', 'SQLI_SUSPECT', "+
				"'PASSWORD_RESET_REQUESTED', 'PASSWORD_RESET', 'PASSWORD_RESET_COMPLETED', "+
				"'OTP_SENT', 'OTP_FAILED', 'OTP_LOCKOUT')")
	})
}
