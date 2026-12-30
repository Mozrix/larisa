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

func TestCashierCashPaymentCompletesSaleAndFlashesReceiptOnce(t *testing.T) {
	client := tests.New(t)
	owner, product := cashierOnShiftWithoutQRISConfig(t, client)
	const path = "/cashier/orders/cash"
	form := cartForm(product)
	form.Set("payment_method", string(models.PaymentCash))

	client.NewBrowser().Post(path, form).AssertRedirect("/login")
	inertia := client.WithHeader("X-Inertia", "true")
	version := inertia.Get("/cashier").Header.Get("X-Inertia-Version")
	cashier := inertia.WithHeader("X-Inertia-Version", version).From("/cashier")

	form.Set("items[0][quantity]", "6")
	cashier.Post(path, form).AssertRedirectBackWithErrors("items").AssertFlashMissing("cash_receipt")
	client.AssertDatabaseCount("orders", 0)
	client.AssertDatabaseHas("raw_materials", db.Values{"tenant_id": owner.Tenant.ID, "current_stock": 500})

	form.Set("items[0][quantity]", "1")
	cashier.Post(path, form).AssertRedirect("/cashier").
		AssertFlash("cash_receipt.order.status", string(models.StatusCompleted)).
		AssertFlash("cash_receipt.order.payment_method", string(models.PaymentCash)).
		AssertFlash("cash_receipt.items.0.quantity", 1)

	client.AssertDatabaseCount("orders", 1)
	client.AssertDatabaseCount("payment_intents", 0)
	client.AssertDatabaseHas("raw_materials", db.Values{"tenant_id": owner.Tenant.ID, "current_stock": 400})
	cashier.Get("/cashier").AssertOK().AssertFlashMissing("cash_receipt")
}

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
