package feature_test

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/actions"
	"app/mails"
	"app/models"
	"app/tests"
)

// registerBrowser submits the public sign-up form and reads the six-digit code
// out of the email the fake recorded.
func registerBrowser(t *testing.T, client *laraveltest.Client, emails *mailtest.Fake, email string) string {
	t.Helper()

	before := len(emails.Sent[mails.VerifyOTP]())
	client.Post("/register", url.Values{
		"business_name":         {"Kopi Senja"},
		"full_name":             {"Bu Sari"},
		"email":                 {email},
		"password":              {"password123"},
		"password_confirmation": {"password123"},
	}).AssertRedirect("/verify-otp")

	sent := emails.Sent[mails.VerifyOTP]()
	if len(sent) != before+1 {
		t.Fatalf("expected an OTP email to %s, got %d sent", email, len(sent))
	}

	return sent[len(sent)-1].Mailable.Code
}

// wrongCode returns a six-digit string that is not the real code.
func wrongCode(code string) string {
	if code == "000000" {
		return "111111"
	}

	return "000000"
}

// TestRegisterHoldsSessionUntilEmailOTP verifies the whole register gate: the
// account starts unverified, only the keyed hash is stored, the dashboard stays
// closed, and the accepted code consumes itself and stamps email_verified_at.
func TestRegisterHoldsSessionUntilEmailOTP(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	code := registerBrowser(t, client, emails, "sari@example.com")
	if len(code) != 6 {
		t.Fatalf("expected a 6-digit code, got %q", code)
	}

	var verifiedAt *time.Time
	if err := db.SelectOneInto(client.Context(), &verifiedAt,
		"select email_verified_at from users where email = ?", "sari@example.com"); err != nil {
		t.Fatalf("read email_verified_at: %v", err)
	}
	if verifiedAt != nil {
		t.Fatalf("expected a fresh account to stay unverified, got %v", verifiedAt)
	}

	var storedHash string
	var storedExpires time.Time
	if err := db.SelectOneInto(client.Context(), &storedHash,
		"select code_hash from email_otp_codes where code_hash = ?", code); err == nil {
		t.Fatalf("expected the plaintext code not to be stored, found row %q", storedHash)
	}
	if err := db.SelectOneInto(client.Context(), &storedHash,
		"select code_hash from email_otp_codes limit 1"); err != nil {
		t.Fatalf("read stored code hash: %v", err)
	}
	if len(storedHash) != 64 || storedHash == code {
		t.Fatalf("expected a 64-char HMAC hash, got %q", storedHash)
	}
	if err := db.SelectOneInto(client.Context(), &storedExpires,
		"select expires_at from email_otp_codes limit 1"); err != nil {
		t.Fatalf("read code expiry: %v", err)
	}
	if ttl := time.Until(storedExpires); ttl <= 4*time.Minute || ttl > 5*time.Minute {
		t.Fatalf("expected a 5 minute OTP TTL, got %v", ttl)
	}

	client.Get("/dashboard").AssertRedirect("/login")
	client.Get("/verify-otp").AssertOK().
		AssertInertia("Auth/VerifyOtp").
		AssertProp("email", "sari@example.com").
		AssertProp("purpose", "REGISTER")

	sent, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and identifier = ?",
		models.SecurityOTPSent, "sari@example.com")
	if err != nil || sent != 1 {
		t.Fatalf("expected one OTP_SENT row, got %d (%v)", sent, err)
	}

	client.From("/verify-otp").
		Post("/verify-otp", url.Values{"code": {wrongCode(code)}}).
		AssertRedirectBackWithErrors("code")

	failed, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and identifier = ?",
		models.SecurityOTPFailed, "sari@example.com")
	if err != nil || failed != 1 {
		t.Fatalf("expected one OTP_FAILED row, got %d (%v)", failed, err)
	}

	client.From("/verify-otp").
		Post("/verify-otp", url.Values{"code": {code}}).
		AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()

	if err := db.SelectOneInto(client.Context(), &verifiedAt,
		"select email_verified_at from users where email = ?", "sari@example.com"); err != nil {
		t.Fatalf("read verified stamp: %v", err)
	}
	if verifiedAt == nil {
		t.Fatal("expected email_verified_at to be stamped")
	}

	consumed, err := db.SelectOne[bool](client.Context(),
		"select consumed_at is not null from email_otp_codes limit 1")
	if err != nil || !consumed {
		t.Fatalf("expected the code to be consumed, got %v (%v)", consumed, err)
	}

	var userID string
	if err := db.SelectOneInto(client.Context(), &userID, "select id from users where email = ?", "sari@example.com"); err != nil {
		t.Fatalf("read user id: %v", err)
	}
	if _, err := actions.ConfirmOTP(client.Context(), parseUUID(t, userID), actions.OTPPurposeRegister, code); err == nil {
		t.Fatal("expected a spent code to be rejected")
	} else {
		var invalid actions.OTPInvalid
		if !errors.As(err, &invalid) {
			t.Fatalf("expected OTPInvalid on reuse, got %v", err)
		}
	}

	var leaked int
	if err := db.SelectOneInto(client.Context(), &leaked,
		`select count(*) from security_logs
		 where coalesce(detail::text, '') like ? or coalesce(identifier, '') like ? or coalesce(path, '') like ?`,
		"%"+code+"%", "%"+code+"%", "%"+code+"%"); err != nil {
		t.Fatalf("check security logs for leaks: %v", err)
	}
	if leaked != 0 {
		t.Fatalf("expected no plaintext code in security_logs, found %d rows", leaked)
	}
}

// TestExpiredOTPIsRejected proves a code past its five-minute TTL no longer
// verifies the account.
func TestExpiredOTPIsRejected(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	code := registerBrowser(t, client, emails, "sari@example.com")
	client.Travel(6 * time.Minute)

	client.From("/verify-otp").
		Post("/verify-otp", url.Values{"code": {code}}).
		AssertRedirectBackWithErrors("code")

	var verifiedAt *time.Time
	if err := db.SelectOneInto(client.Context(), &verifiedAt,
		"select email_verified_at from users where email = ?", "sari@example.com"); err != nil {
		t.Fatalf("read email_verified_at: %v", err)
	}
	if verifiedAt != nil {
		t.Fatalf("expected an expired code not to verify the account, got %v", verifiedAt)
	}
}

// TestOTPLockoutBurnsCodeAfterFiveWrongGuesses proves the fifth wrong guess
// answers 429 with Retry-After, burns the code, and leaves an OTP_LOCKOUT row.
func TestOTPLockoutBurnsCodeAfterFiveWrongGuesses(t *testing.T) {
	client := tests.New(t).WithIP("203.0.113.31")
	emails := mailtest.New(client)

	code := registerBrowser(t, client, emails, "sari@example.com")
	bad := wrongCode(code)

	for attempt := 1; attempt <= 4; attempt++ {
		client.From("/verify-otp").
			Post("/verify-otp", url.Values{"code": {bad}}).
			AssertRedirectBackWithErrors("code")
	}

	locked := client.From("/verify-otp").Post("/verify-otp", url.Values{"code": {bad}})
	if locked.Status != http.StatusTooManyRequests {
		t.Fatalf("expected the 5th wrong guess to be 429, got %d", locked.Status)
	}
	retryAfter, err := strconv.Atoi(locked.Header.Get("Retry-After"))
	if err != nil || retryAfter < 1 || retryAfter > 60 {
		t.Fatalf("expected Retry-After between 1 and 60, got %q (%v)", locked.Header.Get("Retry-After"), err)
	}

	logged, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and identifier = ?",
		models.SecurityOTPLockout, "sari@example.com")
	if err != nil || logged != 1 {
		t.Fatalf("expected one OTP_LOCKOUT row, got %d (%v)", logged, err)
	}

	burned, err := db.SelectOne[bool](client.Context(),
		"select consumed_at is not null and locked_until is not null from email_otp_codes limit 1")
	if err != nil || !burned {
		t.Fatalf("expected the code to be burned with a lockout stamp, got %v (%v)", burned, err)
	}

	client.From("/verify-otp").
		Post("/verify-otp", url.Values{"code": {code}}).
		AssertRedirectBackWithErrors("code")
}

// TestOTPResendCooldownAndInvalidation proves a resend inside 60 seconds answers
// 429 with Retry-After, and a later resend retires the old code.
func TestOTPResendCooldownAndInvalidation(t *testing.T) {
	client := tests.New(t).WithIP("203.0.113.32")
	emails := mailtest.New(client)

	first := registerBrowser(t, client, emails, "sari@example.com")

	cooled := client.Post("/resend-otp", url.Values{})
	if cooled.Status != http.StatusTooManyRequests {
		t.Fatalf("expected the immediate resend to be 429, got %d", cooled.Status)
	}
	retryAfter, err := strconv.Atoi(cooled.Header.Get("Retry-After"))
	if err != nil || retryAfter < 1 || retryAfter > 60 {
		t.Fatalf("expected Retry-After between 1 and 60, got %q (%v)", cooled.Header.Get("Retry-After"), err)
	}

	client.Travel(61 * time.Second)
	client.Post("/resend-otp", url.Values{}).AssertRedirect("/verify-otp")

	sent := emails.Sent[mails.VerifyOTP]()
	if len(sent) != 2 {
		t.Fatalf("expected two OTP emails after resend, got %d", len(sent))
	}
	second := sent[1].Mailable.Code

	retired, err := db.SelectOne[bool](client.Context(),
		"select consumed_at is not null from email_otp_codes order by created_at asc limit 1")
	if err != nil || !retired {
		t.Fatalf("expected the first code to be invalidated, got %v (%v)", retired, err)
	}

	client.From("/verify-otp").
		Post("/verify-otp", url.Values{"code": {first}}).
		AssertRedirectBackWithErrors("code")

	client.From("/verify-otp").
		Post("/verify-otp", url.Values{"code": {second}}).
		AssertRedirect("/dashboard")

	events, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and identifier = ?",
		models.SecurityOTPSent, "sari@example.com")
	if err != nil || events != 2 {
		t.Fatalf("expected two OTP_SENT rows, got %d (%v)", events, err)
	}
}

// TestLoginHoldsSessionForOTPWhenEnabled proves a password sign-in stops at the
// verify page when OTP login is switched on, and only opens the dashboard after
// the mailed code is accepted.
func TestLoginHoldsSessionForOTPWhenEnabled(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"OTP_LOGIN_ENABLED": "true"}))
	emails := mailtest.New(client)
	createVerifiedAccount(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	before := len(emails.Sent[mails.VerifyOTP]())

	client.Post("/login", url.Values{"email": {"sari@example.com"}, "password": {"password123"}}).
		AssertRedirect("/verify-otp")
	client.Get("/dashboard").AssertRedirect("/login")
	client.Get("/verify-otp").AssertOK().
		AssertInertia("Auth/VerifyOtp").
		AssertProp("purpose", "LOGIN")

	sent := emails.Sent[mails.VerifyOTP]()
	if len(sent) != before+1 {
		t.Fatalf("expected one login OTP email, got %d new", len(sent)-before)
	}

	client.From("/verify-otp").
		Post("/verify-otp", url.Values{"code": {sent[before].Mailable.Code}}).
		AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()
}

// TestUnverifiedLoginIsSentToVerify proves a password sign-in for an account
// that never verified its email stops at the verify page instead of opening a
// full session.
func TestUnverifiedLoginIsSentToVerify(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	client.PostJSON("/api/v1/auth/register", map[string]any{
		"business_name":         "Kopi Senja",
		"full_name":             "Bu Sari",
		"email":                 "baru@example.com",
		"password":              "password123",
		"password_confirmation": "password123",
	}).AssertStatus(http.StatusAccepted)

	client.Post("/login", url.Values{"email": {"baru@example.com"}, "password": {"password123"}}).
		AssertRedirect("/verify-otp")
	client.Get("/dashboard").AssertRedirect("/login")

	sent := emails.Sent[mails.VerifyOTP]()
	if len(sent) != 1 {
		t.Fatalf("expected one verification email, got %d", len(sent))
	}

	client.From("/verify-otp").
		Post("/verify-otp", url.Values{"code": {sent[0].Mailable.Code}}).
		AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()
}

func parseUUID(t *testing.T, raw string) uuid.UUID {
	t.Helper()

	id, err := uuid.Parse(raw)
	if err != nil {
		t.Fatalf("parse uuid %q: %v", raw, err)
	}

	return id
}
