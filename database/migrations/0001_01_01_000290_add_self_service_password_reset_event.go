package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addSelfServicePasswordResetEvent widens the audit trail so a self-service
// reset request is recorded under PASSWORD_RESET. The legacy
// PASSWORD_RESET_REQUESTED value stays allowed so rows written before the
// admin reset path was removed keep satisfying the check.
func addSelfServicePasswordResetEvent(ctx context.Context) error {
	return schema.Alter(ctx, "security_logs", func(table *schema.Blueprint) {
		table.DropCheck("security_logs_event_type_check")
		table.Check("security_logs_event_type_check",
			"event_type in ('LOGIN_FAILED', 'PIN_LOCKOUT', 'RATE_LIMITED', 'SQLI_SUSPECT', "+
				"'PASSWORD_RESET_REQUESTED', 'PASSWORD_RESET', 'PASSWORD_RESET_COMPLETED')")
	})
}
