package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/models"
	"app/tests"
)

// TestSessionsPersistInTheDatabase covers the sessions table's user_id column.
// The session store writes the signed-in user's ID as text, so the framework's
// default bigint column rejects every session write for a user keyed by UUID.
func TestSessionsPersistInTheDatabase(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"SESSION_DRIVER": "database"}))
	owner := register(t, client, "owner@example.com")

	dataType, err := db.SelectOne[string](client.Context(),
		"select data_type from information_schema.columns where table_name = ? and column_name = ?",
		"sessions", "user_id",
	)
	if err != nil || dataType != "uuid" {
		t.Fatalf("sessions.user_id is %q (%v), want uuid", dataType, err)
	}

	client.Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard").
		AssertAuthenticatedAs(&owner.User)

	client.Get("/dashboard").AssertOK()

	client.AssertDatabaseCount("sessions", 1)
}

// TestAdminLoginLandsOnThePlatformConsole proves a super admin signing in
// through the web form goes straight to the console, not a tenant dashboard.
func TestAdminLoginLandsOnThePlatformConsole(t *testing.T) {
	client := tests.New(t)
	admin := createSuperAdmin(t, client)

	client.Post("/login", url.Values{"email": {"admin@example.com"}, "password": {"password123"}}).
		AssertRedirect("/admin/dashboard").
		AssertAuthenticatedAs(&admin.User)

	client.Get("/admin/dashboard").AssertOK().AssertInertia("Admin/Dashboard")
}

// TestPasswordLoginRejectsCashierOnWebAndSuspendedTenant keeps the web form for
// owners and admins only, and refuses a suspended shop on both login surfaces.
func TestPasswordLoginRejectsCashierAndSuspendedTenant(t *testing.T) {
	client := tests.New(t)
	demoted := registerNamed(t, client, "Kopi Senja", "Kasir Andi", "andi@example.com")
	if _, err := db.Table("users").WhereEq("id", demoted.User.ID).Update(client.Context(), db.Values{
		"role": models.RoleCashier,
	}); err != nil {
		t.Fatalf("set cashier role: %v", err)
	}

	client.From("/login").
		Post("/login", url.Values{"email": {"andi@example.com"}, "password": {"password123"}}).
		AssertRedirectBackWithErrors("email").
		AssertGuest()

	suspended := registerNamed(t, client, "Teh Manis", "Pak Budi", "budi@example.com")
	setTenantState(t, client, suspended.Tenant.ID, db.Values{"is_active": false})

	client.From("/login").
		Post("/login", url.Values{"email": {"budi@example.com"}, "password": {"password123"}}).
		AssertRedirectBackWithErrors("email").
		AssertGuest()
	client.PostJSON("/api/v1/auth/login", map[string]any{
		"email":    "budi@example.com",
		"password": "password123",
	}).AssertForbidden()
}

// TestSuspendedTenantCannotOpenCashierShift closes the terminal PIN path for a
// suspended shop on both the form and the JSON API.
func TestSuspendedTenantCannotOpenCashierShift(t *testing.T) {
	client := tests.New(t)
	owner := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	setTenantState(t, client, owner.Tenant.ID, db.Values{"is_active": false})

	client.From("/pos/terminal").
		Post("/pos/terminal/shift", url.Values{
			"terminal_token": {terminal.TerminalToken},
			"cashier_id":     {cashier.ID.String()},
			"pin":            {"123456"},
		}).
		AssertRedirectBackWithErrors("terminal_token").
		AssertGuest()
	client.PostJSON("/api/v1/auth/cashier-pin", map[string]any{
		"terminal_token": terminal.TerminalToken,
		"cashier_id":     cashier.ID.String(),
		"pin":            "123456",
	}).AssertForbidden()
}

// TestLogoutEndsTheSessionAndRotatesRememberToken walks the browser's sign-out
// path: the guard rotates the stored remember token so remembered cookies die on
// every device, the session loses its user, and the back-office stays closed.
func TestLogoutEndsTheSessionAndRotatesRememberToken(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	client.Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard").
		AssertAuthenticatedAs(&owner.User)

	client.Post("/logout", url.Values{}).
		AssertRedirect("/login").
		AssertGuest()

	client.Get("/dashboard").AssertRedirect("/login")

	token, err := db.SelectOne[string](client.Context(),
		"select coalesce(remember_token, '') from users where id = ?", owner.User.ID)
	if err != nil || token == "" {
		t.Fatalf("expected logout to rotate remember_token, got %q (%v)", token, err)
	}

	client.WithToken(owner.Token).GetJSON("/api/v1/me").
		AssertOK().
		AssertJSONMissingPath("data.user.remember_token")
}
