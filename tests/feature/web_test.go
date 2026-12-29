package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"app/tests"
)

// openCashierShift starts a cashier's shift on a terminal the way the browser
// does, so the session belongs to the cashier for the rest of the test.
func openCashierShift(t *testing.T, client *laraveltest.Client, terminal, cashierID, pin string) {
	t.Helper()

	client.Post("/pos/terminal/shift", url.Values{
		"terminal_token": {terminal},
		"cashier_id":     {cashierID},
		"pin":            {pin},
	}).AssertRedirect("/cashier")
}

// TestWebPagesRequireASession keeps the back-office behind the session guard.
func TestWebPagesRequireASession(t *testing.T) {
	client := tests.New(t)

	client.Get("/produk").AssertRedirect("/login")
	client.Get("/cashier").AssertRedirect("/login")
	client.Post("/produk", url.Values{"name": {"Kopi"}}).AssertRedirect("/login")
}

// TestOwnerSignsInWithSessionAndReachesBackOffice walks the browser's login path
// and reads a page prop the session handler resolved.
func TestOwnerSignsInWithSessionAndReachesBackOffice(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	client.Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard").
		AssertAuthenticatedAs(&owner.User)

	client.Get("/produk").
		AssertOK().
		AssertInertia("Owner/Produk").
		AssertProp("auth.plan.manage_products", true)
}

// TestOwnerResetsCashierPINFromTheCashiersPage sends the owner's reset through
// the Inertia form the way the browser does and expects the flash, not a JSON
// 403 body.
func TestOwnerResetsCashierPINFromTheCashiersPage(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")

	client.Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard")

	client.From("/kasir").
		Put("/kasir/"+cashier.ID.String(), url.Values{"pin": {"654321"}}).
		AssertRedirectBack()

	client.Post("/pos/terminal/shift", url.Values{
		"terminal_token": {rotateTerminalToken(t, client, owner.Token).TerminalToken},
		"cashier_id":     {cashier.ID.String()},
		"pin":            {"654321"},
	}).AssertRedirect("/cashier")
}

// TestCashierLockScreenRejectsAnyOtherPIN keeps a locked terminal from opening
// on six arbitrary digits: only the cashier's own PIN unlocks it.
func TestCashierLockScreenRejectsAnyOtherPIN(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)

	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	client.Get("/cashier/lock").AssertOK().AssertInertia("Cashier/Lock")

	for _, pin := range []string{"000000", "111111", "123457"} {
		client.From("/cashier/lock").
			Post("/cashier/unlock", url.Values{"pin": {pin}}).
			AssertRedirectBackWithErrors("pin")
	}

	client.Get("/cashier").AssertRedirect("/cashier/lock")

	client.Post("/cashier/unlock", url.Values{"pin": {"123456"}}).AssertRedirect("/cashier")
	client.Get("/cashier").AssertOK().AssertInertia("Cashier/Pos")
}

// TestCashierLockScreenCountsFailuresTowardTheLockout keeps a locked screen from
// being a free guess: repeated wrong PINs lock the cashier the same way the
// terminal sign-in does.
func TestCashierLockScreenCountsFailuresTowardTheLockout(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)

	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	for attempt := 0; attempt < 4; attempt++ {
		client.From("/cashier/lock").
			Post("/cashier/unlock", url.Values{"pin": {"999999"}}).
			AssertRedirectBackWithErrors("pin")
	}

	// The fifth miss trips the lockout, which answers with the same 429 the
	// terminal sign-in returns.
	locked := client.From("/cashier/lock").Post("/cashier/unlock", url.Values{"pin": {"999999"}})
	if locked.Status != http.StatusTooManyRequests {
		t.Fatalf("fifth wrong unlock = %d, want 429", locked.Status)
	}

	client.WithToken(owner.Token).GetJSON("/api/v1/cashiers").
		AssertOK().
		AssertJSONPath("data.cashiers.0.pin_status", "LOCKED")
}

// TestLockedShiftSendsCashierScreensBackToThePinScreen keeps a locked terminal
// from being skipped by typing the POS URL.
func TestLockedShiftSendsCashierScreensBackToThePinScreen(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)

	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	client.Get("/cashier/lock").AssertOK().AssertInertia("Cashier/Lock")

	for _, path := range []string{"/cashier", "/cashier/warehouse", "/cashier/transactions"} {
		client.Get(path).AssertRedirect("/cashier/lock")
	}

	client.Post("/cashier/unlock", url.Values{"pin": {"123456"}}).AssertRedirect("/cashier")
	client.Get("/cashier").AssertOK().AssertInertia("Cashier/Pos")
}

// TestOwnerReachesThePOSWithoutAPIN keeps the lock a cashier-only concern: the
// owner holds no PIN, so the POS stays open for them.
func TestOwnerReachesThePOSWithoutAPIN(t *testing.T) {
	client := tests.New(t)
	register(t, client, "owner@example.com")

	client.Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard")

	client.Get("/cashier").AssertOK().AssertInertia("Cashier/Pos")
	client.Get("/cashier/lock").AssertRedirect("/cashier")
}

// TestForbiddenInertiaRequestAnswersWithAnInertiaPage keeps a gated page from
// answering a browser visit with a JSON body, which Inertia cannot render.
func TestForbiddenInertiaRequestAnswersWithAnInertiaPage(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)

	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	client.Get("/kasir").
		AssertForbidden().
		AssertInertia("Error")
}

// TestLoginRejectsWrongCredentials sends the browser back to the form with the
// error on the email field.
func TestLoginRejectsWrongCredentials(t *testing.T) {
	client := tests.New(t)
	register(t, client, "owner@example.com")

	client.From("/login").
		Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"salah"}}).
		AssertRedirectBackWithErrors("email").
		AssertGuest()
}

// TestWebProductFormCreatesAProduct proves the form posts through the same
// service the API uses, and that the next page already shows the product.
func TestWebProductFormCreatesAProduct(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	signedIn := client.ActingAs(&owner.User)

	signedIn.From("/produk").
		Post("/produk", url.Values{
			"category":      {"Kopi"},
			"name":          {"Kopi Susu Senja"},
			"selling_price": {"18000"},
			"hpp_amount":    {"6000"},
		}).
		AssertRedirectBackWithoutErrors()

	signedIn.Get("/produk").
		AssertOK().
		AssertInertia("Owner/Produk").
		AssertProp("products.0.name", "Kopi Susu Senja").
		AssertProp("products.0.selling_price", "18000.00")
}

// TestWebProductFormRejectsAnEmptyName keeps the API's validation rules in front
// of the form's own submit.
func TestWebProductFormRejectsAnEmptyName(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	client.ActingAs(&owner.User).
		From("/produk").
		Post("/produk", url.Values{"name": {""}, "selling_price": {"1000"}, "hpp_amount": {"500"}}).
		AssertRedirectBackWithErrors("name")
}

// TestWebProductUpdateIsTenantScoped refuses a second tenant's product with a
// 404, so the web surface never leaks another shop's rows.
func TestWebProductUpdateIsTenantScoped(t *testing.T) {
	client := tests.New(t)
	alpha := register(t, client, "alpha@example.com")
	beta := register(t, client, "beta@example.com")
	productID := createProduct(t, client, alpha.Token, "Matcha", 15000, 5000)

	client.ActingAs(&beta.User).
		Put(fmt.Sprintf("/produk/%s", productID), url.Values{"selling_price": {"1"}}).
		AssertNotFound()

	client.WithToken(alpha.Token).GetJSON("/api/v1/products").
		AssertOK().
		AssertJSONPath("0.name", "Matcha").
		AssertJSONPath("0.selling_price", "15000.00")
}

// TestCashierShiftSignsIntoTheCashiersSession opens a shift on a terminal and
// then proves the session is a cashier's: the POS opens, the back-office does
// not.
func TestCashierShiftSignsIntoTheCashiersSession(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)

	client.Post("/pos/terminal/shift", url.Values{
		"terminal_token": {terminal.TerminalToken},
		"cashier_id":     {cashier.ID.String()},
		"pin":            {"123456"},
	}).AssertRedirect("/cashier")

	client.Get("/cashier").
		AssertOK().
		AssertInertia("Cashier/Pos").
		AssertProp("auth.user.role", "CASHIER")

	client.Get("/produk").AssertForbidden()
}

// TestCashierShiftRejectsAWrongPIN answers on the PIN field instead of an error
// page, so the terminal can shake the keypad.
func TestCashierShiftRejectsAWrongPIN(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)

	client.From("/pos/terminal").
		Post("/pos/terminal/shift", url.Values{
			"terminal_token": {terminal.TerminalToken},
			"cashier_id":     {cashier.ID.String()},
			"pin":            {"000000"},
		}).
		AssertRedirectBackWithErrors("pin").
		AssertGuest()
}
