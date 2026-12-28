package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addPasswordResetEventsToSecurityLogs widens the audit trail so a reset
// request and a completed reset are recorded beside the failed sign-ins. Only
// the event names travel into the check; passwords and tokens never do.
func addPasswordResetEventsToSecurityLogs(ctx context.Context) error {
	return schema.Alter(ctx, "security_logs", func(table *schema.Blueprint) {
		table.DropCheck("security_logs_event_type_check")
		table.Check("security_logs_event_type_check",
			"event_type in ('LOGIN_FAILED', 'PIN_LOCKOUT', 'RATE_LIMITED', 'SQLI_SUSPECT', "+
				"'PASSWORD_RESET_REQUESTED', 'PASSWORD_RESET_COMPLETED')")
	})
}
