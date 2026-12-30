package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/actions"
	"app/handlers/authn"
	"app/mails"
	"app/models"
	"app/tests"
)

// TestAPISignUpHoldsSessionUntilEmailOTP proves the JSON sign-up cannot skip the
// email gate: it answers 202 without a token, login refuses a token until the
// mailed code is accepted, and only the verified account signs in.
func TestAPISignUpHoldsSessionUntilEmailOTP(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)

	registered := client.PostJSON("/api/v1/auth/register", map[string]any{
		"business_name":         "Kopi Senja",
		"full_name":             "Bu Sari",
		"email":                 "sari@example.com",
		"password":              "password123",
		"password_confirmation": "password123",
	})
	registered.AssertStatus(http.StatusAccepted).AssertJSONMissingPath("data.token")
	if strings.Contains(registered.Body, "token") {
		t.Fatalf("sign-up response carried token material: %s", registered.Body)
	}

	var verifiedAt *time.Time
	if err := db.SelectOneInto(client.Context(), &verifiedAt,
		"select email_verified_at from users where email = ?", "sari@example.com"); err != nil {
		t.Fatalf("read email_verified_at: %v", err)
	}
	if verifiedAt != nil {
		t.Fatalf("expected a fresh API account to stay unverified, got %v", verifiedAt)
	}

	// Signing in while the code is still fresh reuses it and hands out no token.
	client.PostJSON("/api/v1/auth/login", map[string]any{
		"email":    "sari@example.com",
		"password": "password123",
	}).AssertStatus(http.StatusForbidden).AssertJSONMissingPath("data.token")

	sent := emails.Sent[mails.VerifyOTP]()
	if len(sent) != 1 {
		t.Fatalf("expected one OTP email for the fresh account, got %d", len(sent))
	}
	code := sent[0].Mailable.Code

	var userID string
	if err := db.SelectOneInto(client.Context(), &userID,
		"select id from users where email = ?", "sari@example.com"); err != nil {
		t.Fatalf("read user id: %v", err)
	}

	if _, err := actions.ConfirmOTP(client.Context(), parseUUID(t, userID), actions.OTPPurposeRegister, wrongCode(code)); err == nil {
		t.Fatal("expected a wrong code to be rejected")
	}
	accepted, err := actions.ConfirmOTP(client.Context(), parseUUID(t, userID), actions.OTPPurposeRegister, code)
	if err != nil || accepted.EmailVerifiedAt == nil {
		t.Fatalf("expected the mailed code to verify the account, got %v (%v)", accepted.EmailVerifiedAt, err)
	}

	signed := loginAPI(t, client, "sari@example.com")
	client.WithToken(signed.Token).GetJSON("/api/v1/me").AssertOK()

	if _, err := actions.ConfirmOTP(client.Context(), parseUUID(t, userID), actions.OTPPurposeRegister, code); err == nil {
		t.Fatal("expected a spent code to be rejected")
	}
}

// TestAPIRejectsTokenMintedBeforeEmailVerification proves the bearer gate itself
// refuses a token issued for an unverified account, and lets the same token in
// once the address is verified.
func TestAPIRejectsTokenMintedBeforeEmailVerification(t *testing.T) {
	client := tests.New(t)
	createUnverifiedAccount(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	user, err := model.Query[models.User]().WhereEq("email", "sari@example.com").First(client.Context())
	if err != nil {
		t.Fatalf("read unverified user: %v", err)
	}
	tenant, err := model.Find[models.Tenant](client.Context(), user.TenantID)
	if err != nil {
		t.Fatalf("read tenant: %v", err)
	}

	token, err := authn.Issue(client.Context(), &user, &tenant, "")
	if err != nil {
		t.Fatalf("issue unverified token: %v", err)
	}

	client.WithToken(token).GetJSON("/api/v1/me").AssertUnauthorized()

	verifyAddress(t, client, user.ID)
	client.WithToken(token).GetJSON("/api/v1/me").AssertOK()
}

// TestAPILoginRequiresOTPForLoginWhenEnabled keeps the login 2FA gate closed on
// the JSON surface too: a valid password earns a mailed code, never a token.
func TestAPILoginRequiresOTPForLoginWhenEnabled(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"OTP_LOGIN_ENABLED": "true"}))
	emails := mailtest.New(client)
	createVerifiedAccount(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	before := len(emails.Sent[mails.VerifyOTP]())

	client.PostJSON("/api/v1/auth/login", map[string]any{
		"email":    "sari@example.com",
		"password": "password123",
	}).AssertStatus(http.StatusForbidden).AssertJSONMissingPath("data.token")

	if len(emails.Sent[mails.VerifyOTP]()) != before+1 {
		t.Fatal("expected login to mail a fresh OTP code")
	}
}

func TestProductionSuperAdminRequiresOTPOnWebAndAPI(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"APP_ENV": "production", "APP_URL": "http://example.com", "OTP_LOGIN_ENABLED": "false",
	}))
	emails := mailtest.New(client)
	const email = "admin@larisa-otp-fixture.com"
	adminID := createUnverifiedAccount(t, client, "Platform Larisa", "Super Admin", email)
	verifyAddress(t, client, adminID)
	if _, err := db.Table("users").WhereEq("id", adminID).Update(client.Context(), db.Values{
		"role": models.RoleSuperAdmin,
	}); err != nil {
		t.Fatal(err)
	}
	before := len(emails.Sent[mails.VerifyOTP]())

	client.PostJSON("/api/v1/auth/login", map[string]any{
		"email": email, "password": "password123",
	}).AssertForbidden().AssertJSONMissingPath("data.token")
	client.Post("/login", url.Values{"email": {email}, "password": {"password123"}}).
		AssertRedirect("/verify-otp")
	client.Get("/admin/dashboard").AssertRedirect("/login")

	sent := emails.Sent[mails.VerifyOTP]()
	if len(sent) != before+1 {
		t.Fatalf("expected one sign-in code, got %d", len(sent)-before)
	}
	client.Post("/verify-otp", url.Values{"code": {sent[before].Mailable.Code}}).
		AssertRedirect("/admin/dashboard")
	client.Get("/admin/dashboard").AssertOK()
}

func TestCrossSiteLogoutLeavesBrowserSessionActive(t *testing.T) {
	client := tests.New(t)
	mailtest.New(client)
	const email = "owner@example.com"
	createVerifiedAccount(t, client, "Kopi Senja", "Bu Sari", email)
	client.Post("/login", url.Values{"email": {email}, "password": {"password123"}}).
		AssertRedirect("/dashboard")

	client.WithHeader("Sec-Fetch-Site", "cross-site").Post("/logout", url.Values{}).
		AssertForbidden().AssertHeader("X-CSRF-Error", "token-mismatch")
	client.Get("/dashboard").AssertOK()

	client.Post("/logout", url.Values{})
	client.Get("/dashboard").AssertRedirect("/login")
}

// TestAPILogoutRevokesTheSessionToken proves a signed-out token is refused on
// its next request while another device's session keeps working.
func TestAPILogoutRevokesTheSessionToken(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	second := loginAPI(t, client, "owner@example.com")

	client.WithToken(owner.Token).GetJSON("/api/v1/me").AssertOK()
	client.WithToken(owner.Token).PostJSON("/api/v1/auth/logout", map[string]any{}).AssertNoContent()

	client.WithToken(owner.Token).GetJSON("/api/v1/me").AssertUnauthorized()
	client.WithToken(second.Token).GetJSON("/api/v1/me").AssertOK()

	revoked, err := db.SelectOne[int](client.Context(),
		"select count(*) from user_sessions where user_id = ? and revoked_at is not null", owner.User.ID)
	if err != nil || revoked != 1 {
		t.Fatalf("expected exactly one revoked session row, got %d (%v)", revoked, err)
	}

	client.WithToken(second.Token).PostJSON("/api/v1/auth/logout", map[string]any{}).AssertNoContent()
	client.WithToken(second.Token).GetJSON("/api/v1/me").AssertUnauthorized()
}

// TestBrowserLogoutRevokesTheRecordedSession proves a browser sign-out retires
// the session row the console lists and keeps it alive, without touching the
// owner's separate API session.
func TestBrowserLogoutRevokesTheRecordedSession(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	client.Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()

	client.Post("/logout", url.Values{}).AssertRedirect("/login")

	active, err := db.SelectOne[int](client.Context(),
		"select count(*) from user_sessions where user_id = ? and revoked_at is null", owner.User.ID)
	if err != nil || active != 1 {
		t.Fatalf("expected only the API session row alive after browser logout, got %d (%v)", active, err)
	}

	client.Get("/dashboard").AssertRedirect("/login")
	client.WithToken(owner.Token).GetJSON("/api/v1/me").AssertOK()
}
