package feature_test

import (
	"net/url"
	"testing"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/numeric"

	"app/models"
	"app/tests"
)

// TestCashierManualPaymentStaysDraftUntilPaid is the regression guard: the POS
// "Cetak Struk" route must never complete a sale on its own. The pre-fix route
// wrote a COMPLETED order, cut stock, and flashed a receipt, so every receipt
// appeared before the counter had taken the money.
func TestCashierManualPaymentStaysDraftUntilPaid(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	form := cartForm(product)
	form.Set("payment_method", string(models.PaymentCash))
	client.From("/cashier").Post("/cashier/orders", form).AssertRedirect("/cashier")

	intentID, orderID, intentStatus := latestIntent(t, client, owner.Tenant.ID)
	if intentStatus != string(models.IntentPending) {
		t.Fatalf("intent status after a manual payment = %q, want PENDING", intentStatus)
	}
	if orderID == "" {
		t.Fatal("manual payment did not link a draft order")
	}

	var orderStatus, method string
	if err := db.SelectOneInto(client.Context(), &orderStatus, "select status from orders where id = ?", orderID); err != nil {
		t.Fatalf("read order status: %v", err)
	}
	if orderStatus != string(models.StatusPendingPayment) {
		t.Fatalf("order status after a manual payment = %q, want PENDING_PAYMENT", orderStatus)
	}
	if err := db.SelectOneInto(client.Context(), &method, "select payment_method from orders where id = ?", orderID); err != nil {
		t.Fatalf("read order payment method: %v", err)
	}
	if method != string(models.PaymentCash) {
		t.Fatalf("order payment method = %q, want CASH", method)
	}
	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("500")) {
		t.Fatalf("stock after a manual payment = %s, want 500 (a draft must not cut stock)", stock)
	}

	unpaid := client.From("/cashier").Get("/cashier/payments/qris").AssertOK().JSON[posStatusResponse]().Data
	if unpaid.Receipt != nil {
		t.Fatalf("the POS received a receipt before the payment settled: %+v", unpaid.Receipt)
	}

	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/"+intentID+"/confirm", url.Values{}).
		AssertRedirect("/cashier")

	paid := client.From("/cashier").Get("/cashier/payments/qris").AssertOK().JSON[posStatusResponse]().Data
	if paid.Receipt == nil || paid.Receipt.Order.Status != string(models.StatusCompleted) {
		t.Fatalf("the POS has no completed receipt after the payment settled: %+v", paid.Receipt)
	}
	if len(paid.Receipt.Items) != 1 {
		t.Fatalf("receipt items = %d, want 1", len(paid.Receipt.Items))
	}
	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after settlement = %s, want 400 (exactly one deduction)", stock)
	}
}
