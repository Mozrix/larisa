package feature_test

import (
	"net/http"
	"sync"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"

	"app/models"
	"app/tests"
)

// intentForOrder reads the counter charge linked to a draft order.
func intentForOrder(t *testing.T, client *laraveltest.Client, tenantID, orderID uuid.UUID) (uuid.UUID, string, numeric.Decimal) {
	t.Helper()

	var id uuid.UUID
	var status string
	var finalAmount numeric.Decimal
	if err := db.SelectOneInto(client.Context(), &id,
		"select id from payment_intents where tenant_id = ? and order_id = ? and type = 'POS'",
		tenantID, orderID,
	); err != nil {
		t.Fatalf("read intent id for draft: %v", err)
	}
	if err := db.SelectOneInto(client.Context(), &status,
		"select status from payment_intents where id = ?", id); err != nil {
		t.Fatalf("read intent status: %v", err)
	}
	if err := db.SelectOneInto(client.Context(), &finalAmount,
		"select final_amount from payment_intents where id = ?", id); err != nil {
		t.Fatalf("read intent amount: %v", err)
	}

	return id, status, finalAmount
}

// TestSettleRacesWebhookOnce fires the counter settle and the listener's payment
// notification at the same draft: the charge leaves PENDING once, so the order
// completes with one stock cut and the notification row survives either way.
func TestSettleRacesWebhookOnce(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	listener := configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)
	intentID, _, finalAmount := intentForOrder(t, client, owner.Tenant.ID, orderID)

	till := client.NewBrowser().WithToken(owner.Token).WithContext(db.Concurrent)
	phone := client.NewBrowser().WithHeader("X-Listener-Token", listener).WithContext(db.Concurrent)

	start := make(chan struct{})
	settled := make(chan int, 1)
	notified := make(chan int, 1)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		settled <- till.PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{}).Status
	}()
	go func() {
		defer wg.Done()
		<-start
		notified <- phone.PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
			"source_app": "DANA",
			"raw_text":   "Pembayaran masuk Rp " + groupThousands(finalAmount.String()),
		}).Status
	}()
	close(start)
	wg.Wait()

	if status := <-notified; status != http.StatusOK {
		t.Fatalf("racing webhook answered %d, want 200", status)
	}
	if status := <-settled; status != http.StatusOK && status != http.StatusConflict {
		t.Fatalf("racing settle answered %d, want 200 or 409", status)
	}

	var intentStatus string
	if err := db.SelectOneInto(client.Context(), &intentStatus,
		"select status from payment_intents where id = ?", intentID); err != nil {
		t.Fatalf("read raced intent status: %v", err)
	}
	if intentStatus != string(models.IntentPaid) {
		t.Fatalf("intent status after race = %q, want PAID", intentStatus)
	}
	if orderStatus, _ := orderStatusAndPaidAt(t, client, orderID); orderStatus != string(models.StatusCompleted) {
		t.Fatalf("order status after race = %q, want COMPLETED", orderStatus)
	}
	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after race = %s, want 400 (one deduction)", stock)
	}
	if moves := saleMovementCount(t, client, owner.Tenant.ID, orderID); moves != 1 {
		t.Fatalf("ORDER_SALE movements after race = %d, want 1", moves)
	}
	noted, err := db.SelectOne[int](client.Context(),
		"select count(*) from payment_notifications where tenant_id = ?", owner.Tenant.ID)
	if err != nil || noted != 1 {
		t.Fatalf("expected the racing notification to be kept, got %d (%v)", noted, err)
	}
}

// TestSettlePendingOrderSettlesItsCharge proves the manual settle moves the
// linked charge to PAID/MANUAL together with the order, so the old bypass (order
// completed while the QR stayed payable) is closed and nothing settles twice.
func TestSettlePendingOrderSettlesItsCharge(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)
	intentID, _, _ := intentForOrder(t, client, owner.Tenant.ID, orderID)

	client.WithToken(owner.Token).
		PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{}).
		AssertOK()

	var status, verifiedBy string
	if err := db.SelectOneInto(client.Context(), &status,
		"select status from payment_intents where id = ?", intentID); err != nil {
		t.Fatalf("read settled intent status: %v", err)
	}
	if err := db.SelectOneInto(client.Context(), &verifiedBy,
		"select coalesce(verified_by, '') from payment_intents where id = ?", intentID); err != nil {
		t.Fatalf("read settled intent verification: %v", err)
	}
	if status != string(models.IntentPaid) || verifiedBy != string(models.VerifiedManual) {
		t.Fatalf("intent after settle = %s/%s, want PAID/MANUAL", status, verifiedBy)
	}

	// The charge is spent: a second settle and a manual confirm both answer 409.
	client.WithToken(owner.Token).
		PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{}).
		AssertStatus(http.StatusConflict)
	client.WithToken(owner.Token).
		PostJSON("/api/v1/pos/payments/"+intentID.String()+"/confirm", map[string]any{}).
		AssertStatus(http.StatusConflict)

	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after settle + confirm = %s, want 400 (one deduction)", stock)
	}
}

// TestSettlePendingOrderRetiresAnExpiredCharge keeps a cash sale settable after
// its QR charge lapsed: the charge is retired as EXPIRED so a late listener
// cannot pay it, and the draft completes through the direct path.
func TestSettlePendingOrderRetiresAnExpiredCharge(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)
	client.Travel(20 * time.Minute)

	client.WithToken(owner.Token).
		PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{}).
		AssertOK()

	_, status, _ := intentForOrder(t, client, owner.Tenant.ID, orderID)
	if status != string(models.IntentExpired) {
		t.Fatalf("intent status after settling an expired charge = %q, want EXPIRED", status)
	}
	if orderStatus, _ := orderStatusAndPaidAt(t, client, orderID); orderStatus != string(models.StatusCompleted) {
		t.Fatalf("order status = %q, want COMPLETED", orderStatus)
	}
	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after settling an expired charge = %s, want 400", stock)
	}
}

// TestWebhookAfterSettleKeepsTheNotification proves a payment notification that
// arrives after the counter settled the draft is still recorded for
// reconciliation, instead of being rolled back with the whole transaction.
func TestWebhookAfterSettleKeepsTheNotification(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	listener := configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)
	_, _, finalAmount := intentForOrder(t, client, owner.Tenant.ID, orderID)

	client.WithToken(owner.Token).
		PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{}).
		AssertOK()

	client.WithHeader("X-Listener-Token", listener).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp " + groupThousands(finalAmount.String()),
	}).AssertOK()

	noted, err := db.SelectOne[int](client.Context(),
		"select count(*) from payment_notifications where tenant_id = ?", owner.Tenant.ID)
	if err != nil || noted != 1 {
		t.Fatalf("expected the late notification to be kept, got %d (%v)", noted, err)
	}
	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after late webhook = %s, want 400 (no second deduction)", stock)
	}
}

// TestWebhookRecordsPaymentWhenDraftLeftPending covers the legacy row where the
// order was completed outside the charge path: the charge is still marked PAID
// and the notification kept, and the shelf is not cut a second time.
func TestWebhookRecordsPaymentWhenDraftLeftPending(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	listener := configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)
	intentID, _, finalAmount := intentForOrder(t, client, owner.Tenant.ID, orderID)

	if _, err := db.Exec(client.Context(), "update orders set status = ? where id = ?",
		models.StatusCompleted, orderID); err != nil {
		t.Fatalf("complete order fixture: %v", err)
	}

	client.WithHeader("X-Listener-Token", listener).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp " + groupThousands(finalAmount.String()),
	}).AssertOK()

	noted, err := db.SelectOne[int](client.Context(),
		"select count(*) from payment_notifications where tenant_id = ?", owner.Tenant.ID)
	if err != nil || noted != 1 {
		t.Fatalf("expected the notification row to survive, got %d (%v)", noted, err)
	}

	var status string
	if err := db.SelectOneInto(client.Context(), &status,
		"select status from payment_intents where id = ?", intentID); err != nil {
		t.Fatalf("read intent status: %v", err)
	}
	if status != string(models.IntentPaid) {
		t.Fatalf("intent status after the late webhook = %q, want PAID", status)
	}
}
