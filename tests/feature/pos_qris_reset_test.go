package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"

	"app/models"
	"app/tests"
)

// TestCashierQRISSecondOrderAfterPaidStartsFreshCharge is the POS transition
// guard: once the first sale is PAID and its receipt closed, the counter must
// start a brand-new draft order and charge on the next "Bayar QRIS" click, and
// the loader must never hand the paid charge back as an active payment.
func TestCashierQRISSecondOrderAfterPaidStartsFreshCharge(t *testing.T) {
	client := tests.New(t).WithoutRedirects()
	ownerToken, listener, product := cashierOnShift(t, client)

	tenantID := client.WithToken(ownerToken).Get("/api/v1/settings").
		AssertOK().JSON[models.Tenant]().ID

	opened := client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/qris", cartForm(product))
	if status := opened.Status; status != http.StatusFound && status != http.StatusSeeOther {
		t.Fatalf("opening the first charge status = %d, want a 302/303 redirect", status)
	}

	intent1, order1, _ := latestIntent(t, client, tenantID)

	var final1 numeric.Decimal
	if err := db.SelectOneInto(client.Context(), &final1,
		"select final_amount from payment_intents where id = ?", intent1,
	); err != nil {
		t.Fatalf("read first final amount: %v", err)
	}

	client.WithHeader("X-Listener-Token", listener).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp " + groupThousands(final1.String()),
	}).AssertOK()

	var intent1Status, order1Status string
	if err := db.SelectOneInto(client.Context(), &intent1Status,
		"select status from payment_intents where id = ?", intent1,
	); err != nil {
		t.Fatalf("read first intent status: %v", err)
	}
	if intent1Status != string(models.IntentPaid) {
		t.Fatalf("first intent status = %q, want PAID", intent1Status)
	}
	if err := db.SelectOneInto(client.Context(), &order1Status,
		"select status from orders where id = ?", order1,
	); err != nil {
		t.Fatalf("read first order status: %v", err)
	}
	if order1Status != string(models.StatusCompleted) {
		t.Fatalf("first order status = %q, want COMPLETED", order1Status)
	}

	// A reload after the sale settled must not offer the paid charge as the
	// active payment again: only a live PENDING charge belongs there. The
	// receipt is a one-time flash on the first read, never a persistent prop.
	version := client.WithHeader("X-Inertia", "true").Get("/login").Header.Get("X-Inertia-Version")
	reloadedPage := client.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get("/cashier").
		AssertOK()
	reloaded := reloadedPage.Prop[posPagePayment]("payment")
	if reloaded.Intent != nil {
		t.Fatalf("POS page sent the settled charge as active payment: %+v", reloaded.Intent)
	}
	if reloaded.Receipt != nil {
		t.Fatalf("POS page sent the settled receipt as a persistent prop: %+v", reloaded.Receipt)
	}
	reloadedPage.AssertFlash("receipt.order.id", order1)

	// The next "Bayar QRIS" click posts a fresh cart and must produce a second
	// draft order and charge, not a replay of the paid one.
	second := client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/qris", cartForm(product))
	if status := second.Status; status != http.StatusFound && status != http.StatusSeeOther {
		t.Fatalf("opening the second charge status = %d, want a 302/303 redirect", status)
	}
	if strings.HasPrefix(second.Body, `{"status"`) {
		t.Fatalf("opening the second charge answered raw JSON: %s", second.Body)
	}

	intent2, order2, intent2Status := latestIntent(t, client, tenantID)
	if intent2 == intent1 {
		t.Fatal("the second charge reused the paid intent instead of opening a new one")
	}
	if order2 == order1 {
		t.Fatal("the second charge reused the settled order instead of opening a new draft")
	}
	if intent2Status != string(models.IntentPending) {
		t.Fatalf("second intent status = %q, want PENDING", intent2Status)
	}

	var dynamic2 string
	if err := db.SelectOneInto(client.Context(), &dynamic2,
		"select coalesce(dynamic_qris_string, '') from payment_intents where id = ?", intent2,
	); err != nil {
		t.Fatalf("read second dynamic QRIS: %v", err)
	}
	if dynamic2 == "" {
		t.Fatal("the second charge reached the POS without a dynamic QRIS payload")
	}

	// The refreshed POS page now carries the new pending charge.
	next := client.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get("/cashier").
		AssertOK().
		Prop[posPagePayment]("payment")
	if next.Intent == nil || next.Intent.ID != intent2 || next.Intent.Status != string(models.IntentPending) {
		t.Fatalf("POS page payment intent = %+v, want the new pending charge %s", next.Intent, intent2)
	}
}

// TestCashierReceiptIsOneTimeOnThePOSPage keeps the receipt popup tied to the
// sale that just settled: the POS page hands it over once in the flash, never
// as a persistent prop, so leaving for another screen and coming back (or a
// reload) cannot reopen it. A later sale still gets its own receipt.
func TestCashierReceiptIsOneTimeOnThePOSPage(t *testing.T) {
	client := tests.New(t)
	ownerToken, _, product := cashierOnShift(t, client)

	tenantID := client.WithToken(ownerToken).Get("/api/v1/settings").
		AssertOK().JSON[models.Tenant]().ID

	openQRISCharge(t, client, product)
	intentID, orderID, _ := latestIntent(t, client, tenantID)

	// Read the asset version before the sale settles so the page read below is
	// the first one to see the receipt.
	version := client.WithHeader("X-Inertia", "true").Get("/cashier").Header.Get("X-Inertia-Version")

	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/"+intentID+"/confirm", url.Values{}).
		AssertRedirect("/cashier")

	first := client.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get("/cashier").
		AssertOK()
	payment := first.Prop[posPagePayment]("payment")
	if payment.Intent != nil {
		t.Fatalf("POS page sent the settled charge as active payment: %+v", payment.Intent)
	}
	if payment.Receipt != nil {
		t.Fatalf("POS page sent the settled receipt as a persistent prop: %+v", payment.Receipt)
	}
	first.AssertFlash("receipt.order.id", orderID)

	// Leaving for another cashier screen and returning must not hand the same
	// receipt over again.
	client.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get("/cashier/warehouse").
		AssertOK()

	back := client.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get("/cashier").
		AssertOK()
	back.AssertFlashMissing("receipt")
	if got := back.Prop[posPagePayment]("payment"); got.Receipt != nil || got.Intent != nil {
		t.Fatalf("returning to the POS re-offered the old sale: %+v", got)
	}

	// A new sale settles into a fresh receipt, so the one-time guard is per
	// order instead of silencing every later receipt.
	openQRISCharge(t, client, product)
	secondIntent, secondOrder, _ := latestIntent(t, client, tenantID)

	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/"+secondIntent+"/confirm", url.Values{}).
		AssertRedirect("/cashier")

	next := client.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get("/cashier").
		AssertOK()
	next.AssertFlash("receipt.order.id", secondOrder)
}

// TestRiwayatRefusesVoidingAPaidOrder keeps a settled sale immutable: the
// history page must reject the cancel cleanly and leave the order, the paid
// charge, and the deducted stock untouched.
func TestRiwayatRefusesVoidingAPaidOrder(t *testing.T) {
	client := tests.New(t)
	ownerToken, _, product := cashierOnShift(t, client)

	tenantID := client.WithToken(ownerToken).Get("/api/v1/settings").
		AssertOK().JSON[models.Tenant]().ID

	openQRISCharge(t, client, product)
	intentID, orderID, _ := latestIntent(t, client, tenantID)

	client.From("/cashier").
		Post("/cashier/payments/"+intentID+"/confirm", url.Values{}).
		AssertRedirect("/cashier")

	stockBefore := tenantStock(t, client, tenantID)

	owner := client.NewBrowser()
	owner.From("/login").
		Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard")

	owner.WithHeader("X-Inertia", "true").
		From("/riwayat").
		Post("/riwayat/"+orderID+"/void", url.Values{}).
		AssertRedirectBackWithErrors("order")

	var orderStatus, intentStatus string
	if err := db.SelectOneInto(client.Context(), &orderStatus,
		"select status from orders where id = ?", orderID,
	); err != nil {
		t.Fatalf("read order status: %v", err)
	}
	if orderStatus != string(models.StatusCompleted) {
		t.Fatalf("paid order status after a refused void = %q, want COMPLETED", orderStatus)
	}
	if err := db.SelectOneInto(client.Context(), &intentStatus,
		"select status from payment_intents where id = ?", intentID,
	); err != nil {
		t.Fatalf("read intent status: %v", err)
	}
	if intentStatus != string(models.IntentPaid) {
		t.Fatalf("paid intent status after a refused void = %q, want PAID", intentStatus)
	}
	if stockAfter := tenantStock(t, client, tenantID); stockAfter != stockBefore {
		t.Fatalf("stock after a refused void = %.2f, want unchanged %.2f", stockAfter, stockBefore)
	}
}

// TestRiwayatVoidsAPendingDraftAndHoldsItsSlotInCooldown lets the history page
// cancel an unpaid draft: the order is cancelled, its charge is retired, and the
// unique code slot stays warm for the cooldown window.
func TestRiwayatVoidsAPendingDraftAndHoldsItsSlotInCooldown(t *testing.T) {
	client := tests.New(t)
	ownerToken, _, product := cashierOnShift(t, client)

	tenantID := client.WithToken(ownerToken).Get("/api/v1/settings").
		AssertOK().JSON[models.Tenant]().ID

	openQRISCharge(t, client, product)
	intentID, orderID, _ := latestIntent(t, client, tenantID)

	owner := client.NewBrowser()
	owner.From("/login").
		Post("/login", url.Values{"email": {"owner@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard")

	owner.WithHeader("X-Inertia", "true").
		From("/riwayat").
		Post("/riwayat/"+orderID+"/void", url.Values{}).
		AssertRedirectBack()

	var orderStatus, intentStatus string
	if err := db.SelectOneInto(client.Context(), &orderStatus,
		"select status from orders where id = ?", orderID,
	); err != nil {
		t.Fatalf("read draft order status: %v", err)
	}
	if orderStatus != string(models.StatusCancelled) {
		t.Fatalf("draft order status after void = %q, want CANCELLED", orderStatus)
	}
	if err := db.SelectOneInto(client.Context(), &intentStatus,
		"select status from payment_intents where id = ?", intentID,
	); err != nil {
		t.Fatalf("read draft intent status: %v", err)
	}
	if intentStatus != string(models.IntentExpired) {
		t.Fatalf("draft intent status after void = %q, want EXPIRED", intentStatus)
	}

	openQRISCharge(t, client, product)
	code, final := latestIntentAmounts(t, client, tenantID)
	if code != 1 {
		t.Fatalf("next charge unique code after a cancelled draft = %d, want 1 (slot in cooldown)", code)
	}
	if !final.Equal(numeric.MustParse("15001")) {
		t.Fatalf("next charge final amount = %s, want 15001", final)
	}
}

// tenantStock sums the shop's raw material stock so a refused void can prove it
// touched nothing.
func tenantStock(t *testing.T, client *laraveltest.Client, tenantID uuid.UUID) float64 {
	t.Helper()

	var stock float64
	if err := db.SelectOneInto(client.Context(), &stock,
		"select coalesce(sum(current_stock), 0)::float8 from raw_materials where tenant_id = ?",
		tenantID,
	); err != nil {
		t.Fatalf("read tenant stock: %v", err)
	}

	return stock
}
