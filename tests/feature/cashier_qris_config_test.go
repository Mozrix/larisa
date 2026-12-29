package feature_test

import (
	"net/http"
	"testing"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/models"
	"app/tests"
)

// cashierOnShiftWithoutQRISConfig opens a till for a shop that never saved a
// QRIS sticker, so the POS has to fall back to cash only.
func cashierOnShiftWithoutQRISConfig(t *testing.T, client *laraveltest.Client) (session, uuid.UUID) {
	t.Helper()

	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	return owner, product
}

// TestCashierQRISConfigPageFlagsUnconfiguredShop is the POS guard: a shop with
// no tenant_payment_configs row gets qris_configured false and the page still
// renders instead of failing.
func TestCashierQRISConfigPageFlagsUnconfiguredShop(t *testing.T) {
	client := tests.New(t)
	cashierOnShiftWithoutQRISConfig(t, client)

	client.Get("/cashier").
		AssertOK().
		AssertInertia("Cashier/Pos").
		AssertProp("qris_configured", false)
}

// TestCashierQRISConfigOrderRefusedBeforeOrderIsWritten keeps a QRIS counter
// order on an unconfigured shop a validation error: the old path wrote the
// draft order and then failed the charge with a 500.
func TestCashierQRISConfigOrderRefusedBeforeOrderIsWritten(t *testing.T) {
	client := tests.New(t).WithoutRedirects()
	_, product := cashierOnShiftWithoutQRISConfig(t, client)

	form := cartForm(product)
	form.Set("payment_method", string(models.PaymentQRIS))

	// The POS posts through Inertia's ajax client, which sends both headers, so
	// a field error comes back as 422 rather than a plain server error.
	client.WithHeader("X-Inertia", "true").
		WithHeader("X-Requested-With", "XMLHttpRequest").
		From("/cashier").
		Post("/cashier/orders", form).
		AssertStatus(http.StatusUnprocessableEntity)

	client.AssertDatabaseCount("orders", 0)
	client.AssertDatabaseCount("payment_intents", 0)
}

// TestCashierQRISConfigCashOrderStillWorks proves "Cetak Struk" needs no QRIS
// sticker: the draft order and its charge are written all the same.
func TestCashierQRISConfigCashOrderStillWorks(t *testing.T) {
	client := tests.New(t)
	_, product := cashierOnShiftWithoutQRISConfig(t, client)

	form := cartForm(product)
	form.Set("payment_method", string(models.PaymentCash))

	client.From("/cashier").Post("/cashier/orders", form).AssertRedirect("/cashier")

	client.AssertDatabaseCount("orders", 1)
	client.AssertDatabaseCount("payment_intents", 1)

	var method string
	if err := db.SelectOneInto(client.Context(), &method, "select payment_method from orders"); err != nil {
		t.Fatalf("read order payment method: %v", err)
	}
	if method != string(models.PaymentCash) {
		t.Fatalf("order payment method = %q, want CASH", method)
	}
}
