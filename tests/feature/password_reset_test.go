package feature_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/mails"
	"app/models"
	"app/tests"
)

const forgotGenericMessage = "Jika email terdaftar, tautan reset sudah kami kirim. Cek inbox atau folder spam, dan pastikan ejaan email sudah benar."

func sha256Hex(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

// adminBrowser signs the seeded super admin in through the web form so the
// console routes are reached with the browser session the console uses.
func adminBrowser(t *testing.T, client *laraveltest.Client) *laraveltest.Client {
	t.Helper()

	admin := client.NewBrowser()
	admin.Post("/login", url.Values{"email": {"admin@example.com"}, "password": {"password123"}}).
		AssertRedirect("/admin/dashboard")

	return admin
}

// requestResetToken submits the public forgot-password form and reads the
// one-time token out of the link in the email the fake recorded.
func requestResetToken(t *testing.T, client *laraveltest.Client, emails *mailtest.Fake, email string) string {
	t.Helper()

	before := len(emails.Sent[mails.ResetPassword]())

	client.Post("/forgot-password", url.Values{"email": {email}}).
		AssertRedirect("/forgot-password").
		AssertFlash("status", forgotGenericMessage)

	sent := emails.Sent[mails.ResetPassword]()
	if len(sent) != before+1 {
		t.Fatalf("expected a reset email to %s, got %d sent", email, len(sent))
	}

	link := sent[len(sent)-1].Mailable.URL
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatalf("parse reset link %q: %v", link, err)
	}
	if parsed.Path != "/reset-password" {
		t.Fatalf("reset link path = %q, want /reset-password", parsed.Path)
	}
	token := parsed.Query().Get("token")
	if token == "" {
		t.Fatalf("reset link has no token: %q", link)
	}

	return token
}

// TestSelfServicePasswordResetRevokesSessionsAndIsAudited walks the whole
// self-service flow: the owner asks for a link, the token lives only as a
// SHA-256 digest, the new bcrypt password sticks, every session is revoked, and
// both halves are audited without the token or password ever reaching
// security_logs.
func TestSelfServicePasswordResetRevokesSessionsAndIsAudited(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	owner := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	second := client.PostJSON("/api/v1/auth/login", map[string]any{
		"email":    "sari@example.com",
		"password": "password123",
	}).AssertOK().JSON[envelope[session]]().Data

	browser := client.NewBrowser()
	browser.Post("/login", url.Values{"email": {"sari@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard")

	guest := client.WithIP("203.0.113.55")
	token := requestResetToken(t, guest, emails, "sari@example.com")

	var storedHash string
	var storedExpires time.Time
	if err := db.SelectOneInto(client.Context(), &storedHash,
		"select token_hash from password_reset_tokens where user_id = ?", owner.User.ID); err != nil {
		t.Fatalf("read stored token hash: %v", err)
	}
	if storedHash != sha256Hex(token) || len(storedHash) != 64 {
		t.Fatalf("expected a 64-char SHA-256 token hash, got %q", storedHash)
	}
	if err := db.SelectOneInto(client.Context(), &storedExpires,
		"select expires_at from password_reset_tokens where user_id = ?", owner.User.ID); err != nil {
		t.Fatalf("read token expiry: %v", err)
	}
	if ttl := time.Until(storedExpires); ttl <= 14*time.Minute || ttl > 31*time.Minute {
		t.Fatalf("expected a 15-30 minute reset TTL, got %v", ttl)
	}

	requested, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and identifier = ? and ip_address = ?",
		models.SecurityPasswordReset, "sari@example.com", "203.0.113.55")
	if err != nil || requested != 1 {
		t.Fatalf("expected one PASSWORD_RESET row from the request IP, got %d (%v)", requested, err)
	}
	mailStatus, err := db.SelectOne[string](client.Context(),
		"select coalesce(detail->>'mail_status', '') from security_logs where event_type = ?",
		models.SecurityPasswordReset)
	if err != nil || mailStatus != "sent" {
		t.Fatalf("expected mail_status sent in the audit detail, got %q (%v)", mailStatus, err)
	}

	client.Get("/reset-password?token="+url.QueryEscape(token)).AssertOK().
		AssertInertia("Auth/ResetPassword").
		AssertProp("valid", true)

	newPassword := "new-password-456"
	client.From("/reset-password?token="+url.QueryEscape(token)).
		Post("/reset-password", url.Values{
			"token":                 {token},
			"password":              {newPassword},
			"password_confirmation": {newPassword},
		}).
		AssertRedirect("/login")

	var passwordHash string
	if err := db.SelectOneInto(client.Context(), &passwordHash,
		"select coalesce(password_hash, '') from users where id = ?", owner.User.ID); err != nil {
		t.Fatalf("read password hash: %v", err)
	}
	if passwordHash == newPassword || !strings.HasPrefix(passwordHash, "$2") || !hash.Check(newPassword, passwordHash) {
		t.Fatalf("expected a bcrypt hash for the new password, got %q", passwordHash)
	}

	used, err := db.SelectOne[bool](client.Context(),
		"select used_at is not null from password_reset_tokens where user_id = ?", owner.User.ID)
	if err != nil || !used {
		t.Fatalf("expected used_at to be stamped, got %v (%v)", used, err)
	}

	active, err := db.SelectOne[int](client.Context(),
		"select count(*) from user_sessions where user_id = ? and revoked_at is null", owner.User.ID)
	if err != nil || active != 0 {
		t.Fatalf("expected every session revoked, got %d live (%v)", active, err)
	}

	browser.Get("/dashboard").AssertRedirect("/login")

	client.WithToken(owner.Token).GetJSON("/api/v1/me").AssertUnauthorized()
	client.WithToken(second.Token).GetJSON("/api/v1/me").AssertUnauthorized()

	client.PostJSON("/api/v1/auth/login", map[string]any{
		"email":    "sari@example.com",
		"password": "password123",
	}).AssertUnprocessable()
	client.PostJSON("/api/v1/auth/login", map[string]any{
		"email":    "sari@example.com",
		"password": newPassword,
	}).AssertOK()

	completed, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and identifier = ?",
		models.SecurityPasswordResetCompleted, "sari@example.com")
	if err != nil || completed != 1 {
		t.Fatalf("expected one PASSWORD_RESET_COMPLETED row, got %d (%v)", completed, err)
	}

	var leaked int
	if err := db.SelectOneInto(client.Context(), &leaked,
		`select count(*) from security_logs
		 where coalesce(detail::text, '') like ? or coalesce(identifier, '') like ? or coalesce(path, '') like ?`,
		"%"+newPassword+"%", "%"+newPassword+"%", "%"+token+"%"); err != nil {
		t.Fatalf("check security logs for leaks: %v", err)
	}
	if leaked != 0 {
		t.Fatalf("expected no password or token in security_logs, found %d rows", leaked)
	}
}

// TestForgotPasswordUnknownEmailAnswersGenerically proves an address without an
// account gets the same redirect, status, and notice as a registered one, with
// no email sent and no reset token stored.
func TestForgotPasswordUnknownEmailAnswersGenerically(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	register(t, client, "sari@example.com")

	unknown := client.WithIP("203.0.113.61").
		Post("/forgot-password", url.Values{"email": {"nobody@example.com"}}).
		AssertRedirect("/forgot-password").
		AssertFlash("status", forgotGenericMessage)

	if sent := len(emails.Sent[mails.ResetPassword]()); sent != 0 {
		t.Fatalf("expected no reset email for an unknown address, got %d", sent)
	}
	assertResetTokenCount(t, client, 0)

	known := client.WithIP("203.0.113.62").
		Post("/forgot-password", url.Values{"email": {"sari@example.com"}}).
		AssertRedirect("/forgot-password").
		AssertFlash("status", forgotGenericMessage)

	if unknown.Status != known.Status {
		t.Fatalf("unknown status %d differs from known status %d", unknown.Status, known.Status)
	}
	if got, want := unknown.Flash[string]("status"), known.Flash[string]("status"); got != want {
		t.Fatalf("unknown flash %q differs from known flash %q", got, want)
	}
	if sent := len(emails.Sent[mails.ResetPassword]()); sent != 1 {
		t.Fatalf("expected one reset email for the registered address, got %d", sent)
	}
	assertResetTokenCount(t, client, 1)
}

// TestReservedDomainNeverReachesMailerWhenMailIsReal covers the guard that is
// active once mail is real (production here): a reserved example domain is
// refused at sign-up and silently skipped on a reset, so nothing is mailed.
func TestReservedDomainNeverReachesMailerWhenMailIsReal(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV": "production",
		// TrustHosts checks the request host against APP_URL outside testing.
		"APP_URL": "http://example.com",
	}))
	emails := mailtest.New(client)

	client.PostJSON("/api/v1/auth/register", map[string]any{
		"business_name":         "Kopi Senja",
		"full_name":             "Bu Sari",
		"email":                 "sari@example.com",
		"password":              "password123",
		"password_confirmation": "password123",
	}).AssertUnprocessable().
		AssertJSONPath("errors.email.0", "Gunakan alamat email aktif, bukan domain contoh atau uji coba.")
	emails.AssertNothingSent()

	register(t, client, "sari@larisa.id")
	if _, err := db.Table("users").WhereEq("email", "sari@larisa.id").
		Update(client.Context(), db.Values{"email": "sari@example.com"}); err != nil {
		t.Fatalf("move fixture owner to a reserved domain: %v", err)
	}

	before := len(emails.Emails())
	client.WithIP("203.0.113.63").
		Post("/forgot-password", url.Values{"email": {"sari@example.com"}}).
		AssertRedirect("/forgot-password").
		AssertFlash("status", forgotGenericMessage)

	if sent := len(emails.Emails()) - before; sent != 0 {
		t.Fatalf("expected no mail for a reserved domain, got %d new", sent)
	}
	assertResetTokenCount(t, client, 0)
}

func assertResetTokenCount(t *testing.T, client *laraveltest.Client, want int) {
	t.Helper()

	var rows int
	if err := db.SelectOneInto(client.Context(), &rows, "select count(*) from password_reset_tokens"); err != nil {
		t.Fatalf("count reset tokens: %v", err)
	}
	if rows != want {
		t.Fatalf("expected %d reset tokens, got %d", want, rows)
	}
}

// TestResetTokenExpiryReuseAndSupersedeAreRejected checks the three ways a link
// must die: a newer request expires the old one, past its TTL it is refused, and
// a spent link cannot be replayed.
func TestResetTokenExpiryReuseAndSupersedeAreRejected(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	first := requestResetToken(t, client, emails, "sari@example.com")
	second := requestResetToken(t, client, emails, "sari@example.com")

	superseded, err := db.SelectOne[bool](client.Context(),
		"select expired_at is not null from password_reset_tokens where token_hash = ?", sha256Hex(first))
	if err != nil || !superseded {
		t.Fatalf("expected the first link to be expired, got %v (%v)", superseded, err)
	}

	client.From("/reset-password?token="+url.QueryEscape(first)).
		Post("/reset-password", url.Values{
			"token":                 {first},
			"password":              {"new-password-456"},
			"password_confirmation": {"new-password-456"},
		}).
		AssertRedirectBackWithErrors("token")

	if _, err := db.Table("password_reset_tokens").WhereEq("token_hash", sha256Hex(second)).
		Update(client.Context(), db.Values{"expires_at": time.Now().UTC().Add(-time.Minute)}); err != nil {
		t.Fatalf("expire reset token fixture: %v", err)
	}

	client.From("/reset-password?token="+url.QueryEscape(second)).
		Post("/reset-password", url.Values{
			"token":                 {second},
			"password":              {"new-password-456"},
			"password_confirmation": {"new-password-456"},
		}).
		AssertRedirectBackWithErrors("token")

	third := requestResetToken(t, client, emails, "sari@example.com")
	client.From("/reset-password?token="+url.QueryEscape(third)).
		Post("/reset-password", url.Values{
			"token":                 {third},
			"password":              {"new-password-456"},
			"password_confirmation": {"new-password-456"},
		}).
		AssertRedirect("/login")

	client.From("/reset-password?token="+url.QueryEscape(third)).
		Post("/reset-password", url.Values{
			"token":                 {third},
			"password":              {"another-password-789"},
			"password_confirmation": {"another-password-789"},
		}).
		AssertRedirectBackWithErrors("token")

	client.Get("/reset-password?token="+url.QueryEscape(third)).AssertOK().
		AssertInertia("Auth/ResetPassword").
		AssertProp("valid", false)
	client.Get("/reset-password").AssertOK().
		AssertInertia("Auth/ResetPassword").
		AssertProp("valid", false)
}

// TestResetPathsAreThrottledAndAdminCannotReset proves the admin console has no
// reset path at all and the public forgot-password form is rate limited and
// logged.
func TestResetPathsAreThrottledAndAdminCannotReset(t *testing.T) {
	client := tests.New(t)
	// Fake the mailer so the six reset requests finish inside one throttle
	// window; a real SMTP round trip lets the token bucket refill a slot.
	mailtest.New(client)
	createSuperAdmin(t, client)
	owner := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	adminClient := adminBrowser(t, client)

	res := adminClient.From("/admin/tenants").
		Post(fmt.Sprintf("/admin/tenants/%s/password-reset", owner.Tenant.ID), url.Values{})
	if res.Status != http.StatusNotFound {
		t.Fatalf("expected the admin reset route to be gone, got %d: %s", res.Status, res.Body)
	}

	guest := client.WithIP("203.0.113.77")
	var last int
	for range 6 {
		last = guest.Post("/forgot-password", url.Values{"email": {"sari@example.com"}}).Status
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("expected the 6th forgot-password attempt to be throttled, got %d", last)
	}

	limited, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and ip_address = ?",
		models.SecurityRateLimited, "203.0.113.77")
	if err != nil || limited == 0 {
		t.Fatalf("expected a RATE_LIMITED row, got %d (%v)", limited, err)
	}

	resetGuest := client.WithIP("203.0.113.78")
	var lastReset int
	for range 11 {
		lastReset = resetGuest.From("/reset-password?token=not-a-real-token").
			Post("/reset-password", url.Values{
				"token":                 {"not-a-real-token"},
				"password":              {"new-password-456"},
				"password_confirmation": {"new-password-456"},
			}).Status
	}
	if lastReset != http.StatusTooManyRequests {
		t.Fatalf("expected the 11th reset attempt to be throttled, got %d", lastReset)
	}
}
