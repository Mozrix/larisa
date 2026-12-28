package models

import (
	"time"

	"uuid"
)

type SecurityEventType string

const (
	SecurityLoginFailed SecurityEventType = "LOGIN_FAILED"
	SecurityPINFailed   SecurityEventType = "PIN_FAILED"
	SecurityPINLockout  SecurityEventType = "PIN_LOCKOUT"
	SecurityRateLimited SecurityEventType = "RATE_LIMITED"
	SecuritySQLISuspect SecurityEventType = "SQLI_SUSPECT"
	// SecurityPasswordReset and SecurityPasswordResetCompleted are the two halves
	// of a self-service password reset. Detail carries a non-sensitive mail
	// status and the user and shop ids only; the token and the new password
	// never reach the trail.
	SecurityPasswordReset          SecurityEventType = "PASSWORD_RESET"
	SecurityPasswordResetCompleted SecurityEventType = "PASSWORD_RESET_COMPLETED"
	// SecurityOTPSent, SecurityOTPFailed, and SecurityOTPLockout cover the email
	// OTP challenge. Detail carries only ids, purpose, and delivery status; the
	// six-digit code never reaches the trail.
	SecurityOTPSent    SecurityEventType = "OTP_SENT"
	SecurityOTPFailed  SecurityEventType = "OTP_FAILED"
	SecurityOTPLockout SecurityEventType = "OTP_LOCKOUT"
)

// SecurityLog is one security-relevant event for the admin audit screen.
type SecurityLog struct {
	ID         uuid.UUID         `json:"id"`
	EventType  SecurityEventType `json:"event_type"`
	IPAddress  *string           `json:"ip_address"`
	Identifier *string           `json:"identifier"`
	Path       *string           `json:"path"`
	UserAgent  *string           `json:"user_agent"`
	Detail     *string           `json:"detail"`
	CreatedAt  time.Time         `json:"created_at" db:",default"`
}

func (SecurityLog) TableName() string {
	return "security_logs"
}
