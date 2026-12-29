package feature_test

import (
	"net/http"
	"net/url"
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

// pendingOrder records a counter draft through the session route, the same way
// the POS page raises one: PENDING_PAYMENT with no stock cut yet.
func pendingOrder(t *testing.T, client *laraveltest.Client, email string, tenantID, product uuid.UUID) uuid.UUID {
	t.Helper()

	client.Post("/login", url.Values{"email": {email}, "password": {"password123"}}).AssertRedirect("/dashboard")

	form := cartForm(product)
	form.Set("payment_method", string(models.PaymentCash))
	client.From("/cashier").Post("/cashier/orders", form).AssertRedirect("/cashier")

	var orderID uuid.UUID
	if err := db.SelectOneInto(client.Context(), &orderID,
		"select id from orders where tenant_id = ? and status = ? order by ordered_at desc limit 1",
		tenantID, models.StatusPendingPayment,
	); err != nil {
		t.Fatalf("read pending order: %v", err)
	}

	return orderID
}

func saleMovementCount(t *testing.T, client *laraveltest.Client, tenantID, orderID uuid.UUID) int {
	t.Helper()

	var count int
	if err := db.SelectOneInto(client.Context(), &count,
		"select count(*) from stock_movements where tenant_id = ? and reference_id = ? and reference_type = ?",
		tenantID, orderID, models.MovementOrderSale,
	); err != nil {
		t.Fatalf("count stock movements: %v", err)
	}

	return count
}

func orderStatusAndPaidAt(t *testing.T, client *laraveltest.Client, orderID uuid.UUID) (string, *time.Time) {
	t.Helper()

	var status string
	if err := db.SelectOneInto(client.Context(), &status, "select status from orders where id = ?", orderID); err != nil {
		t.Fatalf("read order status: %v", err)
	}

	var paidAt *time.Time
	if err := db.SelectOneInto(client.Context(), &paidAt, "select paid_at from orders where id = ?", orderID); err != nil {
		t.Fatalf("read order paid_at: %v", err)
	}

	return status, paidAt
}

// TestSettlePendingOrderMarksPaidCutsStockOnce covers the happy path: the draft
// flips COMPLETED with a UTC paid_at, its ingredient is cut once, one ORDER_SALE
// movement lands in the ledger, and a second settle is refused with 409.
func TestSettlePendingOrderMarksPaidCutsStockOnce(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)

	client.WithToken(owner.Token).
		PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{}).
		AssertOK()

	status, paidAt := orderStatusAndPaidAt(t, client, orderID)
	if status != string(models.StatusCompleted) {
		t.Fatalf("order status after settle = %q, want COMPLETED", status)
	}
	if paidAt == nil {
		t.Fatal("order paid_at after settle is null")
	}
	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after settle = %s, want 400 (one deduction)", stock)
	}
	if moves := saleMovementCount(t, client, owner.Tenant.ID, orderID); moves != 1 {
		t.Fatalf("ORDER_SALE movements after settle = %d, want 1", moves)
	}

	client.WithToken(owner.Token).
		PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{}).
		AssertStatus(http.StatusConflict)

	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after second settle = %s, want 400 (no double cut)", stock)
	}
	if moves := saleMovementCount(t, client, owner.Tenant.ID, orderID); moves != 1 {
		t.Fatalf("ORDER_SALE movements after second settle = %d, want 1", moves)
	}

	client.From("/riwayat").
		Post("/cashier/orders/"+orderID.String()+"/settle", url.Values{}).
		AssertRedirectBackWithErrors("order")
}

// TestSettlePendingOrderParallelDoubleClickSettlesOnce fires two settles at the
// same draft: the guarded update lets exactly one win and the loser answers 409,
// so stock and ledger are touched once.
func TestSettlePendingOrderParallelDoubleClickSettlesOnce(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)

	first := client.NewBrowser().WithToken(owner.Token).WithContext(db.Concurrent)
	second := client.NewBrowser().WithToken(owner.Token).WithContext(db.Concurrent)

	start := make(chan struct{})
	statuses := make(chan int, 2)
	var wg sync.WaitGroup

	for _, c := range []*laraveltest.Client{first, second} {
		wg.Add(1)
		go func(c *laraveltest.Client) {
			defer wg.Done()
			<-start
			res := c.PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{})
			statuses <- res.Status
		}(c)
	}

	close(start)
	wg.Wait()
	close(statuses)

	ok, conflict := 0, 0
	for status := range statuses {
		switch status {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("parallel settle answered %d, want 200 or 409", status)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("parallel settles = %d ok, %d conflict; want 1 and 1", ok, conflict)
	}

	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after parallel settle = %s, want 400", stock)
	}
	if moves := saleMovementCount(t, client, owner.Tenant.ID, orderID); moves != 1 {
		t.Fatalf("ORDER_SALE movements after parallel settle = %d, want 1", moves)
	}
}

// TestSettlePendingOrderRefusesAnotherTenant keeps one shop's draft invisible to
// another: the settle answers 404 and leaves the order untouched.
func TestSettlePendingOrderRefusesAnotherTenant(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)

	other := registerNamed(t, client, "Kopi Lain", "Pemilik Lain", "other@example.com")

	client.WithToken(other.Token).
		PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{}).
		AssertNotFound()

	if status, _ := orderStatusAndPaidAt(t, client, orderID); status != string(models.StatusPendingPayment) {
		t.Fatalf("order status after a foreign settle = %q, want PENDING_PAYMENT", status)
	}
}

// TestSettlePendingOrderRefusesWhenStockIsShort answers 409 and rolls the order
// back to PENDING_PAYMENT when the shelf cannot cover the sale.
func TestSettlePendingOrderRefusesWhenStockIsShort(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 50, 100)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)

	client.WithToken(owner.Token).
		PostJSON("/api/v1/orders/"+orderID.String()+"/settlements", map[string]any{}).
		AssertStatus(http.StatusConflict)

	status, paidAt := orderStatusAndPaidAt(t, client, orderID)
	if status != string(models.StatusPendingPayment) {
		t.Fatalf("order status after a short shelf = %q, want PENDING_PAYMENT", status)
	}
	if paidAt != nil {
		t.Fatalf("order paid_at after a short shelf = %v, want null", paidAt)
	}
	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("50")) {
		t.Fatalf("stock after a refused settle = %s, want 50", stock)
	}
	if moves := saleMovementCount(t, client, owner.Tenant.ID, orderID); moves != 0 {
		t.Fatalf("ORDER_SALE movements after a refused settle = %d, want 0", moves)
	}
}
