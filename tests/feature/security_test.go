package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/models"
	"app/tests"
)

// TestLoginRecordsAnActiveSession proves a successful sign-in leaves a row in
// user_sessions that the console lists, and that Force Logout ends it.
func TestLoginRecordsAnActiveSession(t *testing.T) {
	client := tests.New(t)
	owner := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	// The owner's API token is bound to the session recorded at sign-up.
	client.WithToken(owner.Token).GetJSON("/api/v1/me").AssertOK()

	count, err := db.SelectOne[int](client.Context(),
		"select count(*) from user_sessions where user_id = ?", owner.User.ID)
	if err != nil || count != 1 {
		t.Fatalf("expected one session row for the owner, got %d (%v)", count, err)
	}

	admin := createSuperAdmin(t, client)
	adminClient := client.WithToken(admin.Token)
	listed := adminClient.GetJSON("/api/v1/admin/sessions").AssertOK().JSON[envelope[struct {
		Sessions []struct {
			ID     string `json:"id"`
			UserID string `json:"user_id"`
		} `json:"sessions"`
	}]]().Data.Sessions

	var target string
	for _, session := range listed {
		if session.UserID == owner.User.ID.String() {
			target = session.ID
		}
	}
	if target == "" {
		t.Fatal("the owner's session was not listed")
	}

	adminClient.PostJSON(fmt.Sprintf("/api/v1/admin/sessions/%s/revoke", target), map[string]any{}).
		AssertOK()

	// The revoked session's token is refused on its very next request.
	client.WithToken(owner.Token).GetJSON("/api/v1/me").AssertUnauthorized()

	revoked, err := db.SelectOne[bool](client.Context(),
		"select revoked_at is not null from user_sessions where id = ?", target)
	if err != nil || !revoked {
		t.Fatalf("expected revoked_at to be stamped, got %v (%v)", revoked, err)
	}
}

// TestExpiredSessionIsRefused proves a session whose expires_at has passed no
// longer authenticates, even though its token's signature is still valid.
func TestExpiredSessionIsRefused(t *testing.T) {
	client := tests.New(t)
	owner := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	client.WithToken(owner.Token).GetJSON("/api/v1/me").AssertOK()

	if _, err := db.Table("user_sessions").
		WhereEq("user_id", owner.User.ID).
		Update(client.Context(), db.Values{"expires_at": time.Now().UTC().Add(-time.Minute)}); err != nil {
		t.Fatalf("expire session fixture: %v", err)
	}

	client.WithToken(owner.Token).GetJSON("/api/v1/me").AssertUnauthorized()
}

// TestForceLogoutEndsTheBrowserSession proves a revoked session also ends the
// cookie-based web session on its next page load.
func TestForceLogoutEndsTheBrowserSession(t *testing.T) {
	client := tests.New(t)
	owner := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	client.Post("/login", url.Values{"email": {"sari@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard")
	client.Get("/dashboard").AssertOK()

	if _, err := db.Table("user_sessions").
		WhereEq("user_id", owner.User.ID).
		Update(client.Context(), db.Values{"revoked_at": time.Now().UTC()}); err != nil {
		t.Fatalf("revoke session fixture: %v", err)
	}

	client.Get("/dashboard").AssertRedirect("/login")
}

// TestAdminSessionsEndpointsAreSuperAdminOnly proves the session and audit
// endpoints refuse every role but the platform console's.
func TestAdminSessionsEndpointsAreSuperAdminOnly(t *testing.T) {
	client := tests.New(t)
	owner := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	client.GetJSON("/api/v1/admin/sessions").AssertUnauthorized()
	client.WithToken(owner.Token).GetJSON("/api/v1/admin/sessions").AssertForbidden()
	client.WithToken(owner.Token).GetJSON("/api/v1/admin/security-logs").AssertForbidden()
	client.WithToken(owner.Token).
		PostJSON("/api/v1/admin/sessions/00000000-0000-0000-0000-000000000000/revoke", map[string]any{}).
		AssertForbidden()
}

// TestFailedLoginIsLoggedInSecurityTrail proves a wrong password writes a
// LOGIN_FAILED row the console can filter by IP and type.
func TestFailedLoginIsLoggedInSecurityTrail(t *testing.T) {
	client := tests.New(t)
	registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	admin := createSuperAdmin(t, client)

	client.WithIP("203.0.113.9").PostJSON("/api/v1/auth/login", map[string]any{
		"email":    "sari@example.com",
		"password": "wrong-password",
	}).AssertUnprocessable()

	logged, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and ip_address = ?",
		models.SecurityLoginFailed, "203.0.113.9")
	if err != nil || logged != 1 {
		t.Fatalf("expected one LOGIN_FAILED row, got %d (%v)", logged, err)
	}

	client.WithToken(admin.Token).
		GetJSON("/api/v1/admin/security-logs?ip=203.0.113.9&type=LOGIN_FAILED").
		AssertOK()
}

// TestPINLockoutIsLoggedInSecurityTrail proves a locked-out terminal PIN is
// recorded as a PIN_LOCKOUT event rather than a plain login failure.
func TestPINLockoutIsLoggedInSecurityTrail(t *testing.T) {
	client := tests.New(t)
	owner := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)

	if _, err := db.Table("users").WhereEq("id", cashier.ID).Update(client.Context(), db.Values{
		"pin_locked_until": time.Now().UTC().Add(time.Minute),
	}); err != nil {
		t.Fatalf("lock cashier pin fixture: %v", err)
	}

	locked := client.WithIP("203.0.113.10").PostJSON("/api/v1/auth/cashier-pin", map[string]any{
		"terminal_token": terminal.TerminalToken,
		"cashier_id":     cashier.ID.String(),
		"pin":            "123456",
	}).AssertStatus(http.StatusTooManyRequests)
	if locked.Header.Get("Retry-After") == "" {
		t.Fatal("expected the PIN lockout to carry Retry-After")
	}

	logged, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and ip_address = ?",
		models.SecurityPINLockout, "203.0.113.10")
	if err != nil || logged != 1 {
		t.Fatalf("expected one PIN_LOCKOUT row, got %d (%v)", logged, err)
	}
}

// TestSQLInjectionProbeIsLoggedWithoutBlocking proves a probe is recorded as
// SQLI_SUSPECT while the request itself still gets its normal answer.
func TestSQLInjectionProbeIsLoggedWithoutBlocking(t *testing.T) {
	client := tests.New(t)
	admin := createSuperAdmin(t, client)

	client.WithIP("203.0.113.11").
		Get("/login?email=admin%27%20OR%20%271%27%3D%271--").
		AssertOK()

	logged, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and ip_address = ?",
		models.SecuritySQLISuspect, "203.0.113.11")
	if err != nil || logged != 1 {
		t.Fatalf("expected one SQLI_SUSPECT row, got %d (%v)", logged, err)
	}

	client.WithToken(admin.Token).
		GetJSON("/api/v1/admin/security-logs?type=SQLI_SUSPECT").
		AssertOK()
}

// TestSecurityLogFloodCapKeepsAPostgresOutageOut proves one source cannot write
// an unbounded number of audit rows: a burst is sampled, not mirrored.
func TestSecurityLogFloodCapKeepsAPostgresOutageOut(t *testing.T) {
	client := tests.New(t)

	// The SQLi tripwire is the cheapest way to fire many events from one IP.
	for range 60 {
		client.WithIP("203.0.113.12").Get("/login?q=%27%20OR%201%3D1--").AssertOK()
	}

	logged, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where ip_address = ?", "203.0.113.12")
	if err != nil {
		t.Fatalf("count security logs: %v", err)
	}
	if logged == 0 {
		t.Fatal("expected the first probe to be recorded")
	}
	if logged > 30 {
		t.Fatalf("expected the flood cap to hold at 30 rows, got %d", logged)
	}
}

// TestRateLimitedClientIsLoggedInSecurityTrail proves the 11th sign-in in a
// minute writes a RATE_LIMITED row, so a brute-force run reads in the console.
func TestRateLimitedClientIsLoggedInSecurityTrail(t *testing.T) {
	client := tests.New(t)
	registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	for range 11 {
		client.WithIP("203.0.113.13").PostJSON("/api/v1/auth/login", map[string]any{
			"email":    "sari@example.com",
			"password": "wrong-password",
		})
	}

	logged, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and ip_address = ?",
		models.SecurityRateLimited, "203.0.113.13")
	if err != nil || logged == 0 {
		t.Fatalf("expected a RATE_LIMITED row, got %d (%v)", logged, err)
	}
}

// TestSecurityLogsAggregatesFailuresPerIP proves the audit endpoint reports the
// sources that failed more than once in the last hour, newest worst first.
func TestSecurityLogsAggregatesFailuresPerIP(t *testing.T) {
	client := tests.New(t)
	registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	admin := createSuperAdmin(t, client)

	for range 3 {
		client.WithIP("203.0.113.14").PostJSON("/api/v1/auth/login", map[string]any{
			"email":    "sari@example.com",
			"password": "wrong-password",
		}).AssertUnprocessable()
	}

	page := client.WithToken(admin.Token).
		GetJSON("/api/v1/admin/security-logs").AssertOK().
		JSON[envelope[struct {
		Suspicious []struct {
			IPAddress string `json:"ip_address"`
			Failures  int    `json:"failures"`
		} `json:"suspicious"`
	}]]().Data

	var failures int
	for _, source := range page.Suspicious {
		if source.IPAddress == "203.0.113.14" {
			failures = source.Failures
		}
	}
	if failures != 3 {
		t.Fatalf("expected 3 failures for 203.0.113.14, got %d", failures)
	}
}

// TestSecurityLogRecordsTheClientBehindATrustedProxy proves the audit trail
// names the visitor once the reverse proxy in front of the app is trusted,
// instead of the gateway every request seems to come from.
func TestSecurityLogRecordsTheClientBehindATrustedProxy(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"TRUSTED_PROXIES": "192.0.2.1/32",
	}))
	registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	client.WithIP("192.0.2.1").
		WithHeader("X-Forwarded-For", "8.8.8.8, 203.0.113.50, 192.0.2.1").
		PostJSON("/api/v1/auth/login", map[string]any{
			"email":    "sari@example.com",
			"password": "wrong-password",
		}).AssertUnprocessable()

	logged, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and ip_address = ?",
		models.SecurityLoginFailed, "203.0.113.50")
	if err != nil || logged != 1 {
		t.Fatalf("expected the visitor's LOGIN_FAILED row, got %d (%v)", logged, err)
	}
}

// TestSecurityLogIgnoresAForwardedHeaderFromAnUntrustedPeer proves a client
// cannot choose the IP it is logged under by sending X-Forwarded-For itself.
func TestSecurityLogIgnoresAForwardedHeaderFromAnUntrustedPeer(t *testing.T) {
	client := tests.New(t)
	registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")

	client.WithIP("192.0.2.1").
		WithHeader("X-Forwarded-For", "203.0.113.99").
		PostJSON("/api/v1/auth/login", map[string]any{
			"email":    "sari@example.com",
			"password": "wrong-password",
		}).AssertUnprocessable()

	spoofed, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where ip_address = ?", "203.0.113.99")
	if err != nil || spoofed != 0 {
		t.Fatalf("expected no row for the spoofed IP, got %d (%v)", spoofed, err)
	}

	logged, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and ip_address = ?",
		models.SecurityLoginFailed, "192.0.2.1")
	if err != nil || logged != 1 {
		t.Fatalf("expected one LOGIN_FAILED row for the peer, got %d (%v)", logged, err)
	}
}
