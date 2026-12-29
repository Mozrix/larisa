package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"

	"app/actions"
	"app/models"
	"app/tests"
)

// seedIntent writes a charge straight into the database, so a test can set up
// the amounts already spoken for without going through the allocator.
func seedIntent(t *testing.T, client *laraveltest.Client, tenantID uuid.UUID, base, code int, status models.PaymentIntentStatus, expiresAt time.Time) {
	t.Helper()

	_, err := db.Exec(client.Context(), `insert into payment_intents
(id, tenant_id, type, base_amount, unique_code, final_amount, status, expires_at, created_at)
values (?, ?, 'POS', ?, ?, ?, ?, ?, ?)`,
		uuid.New(), tenantID, base, code, base+code, status, expiresAt, time.Now(),
	)
	if err != nil {
		t.Fatalf("seed intent: %v", err)
	}
}

// latestIntentAmounts reads the unique code and final amount of the newest POS
// charge the shop opened.
func latestIntentAmounts(t *testing.T, client *laraveltest.Client, tenantID uuid.UUID) (int, numeric.Decimal) {
	t.Helper()

	var code int
	if err := db.SelectOneInto(client.Context(), &code,
		"select unique_code from payment_intents where tenant_id = ? and type = 'POS' order by created_at desc, unique_code asc limit 1",
		tenantID,
	); err != nil {
		t.Fatalf("read unique code: %v", err)
	}

	var final numeric.Decimal
	if err := db.SelectOneInto(client.Context(), &final,
		"select final_amount from payment_intents where tenant_id = ? and type = 'POS' order by created_at desc, unique_code asc limit 1",
		tenantID,
	); err != nil {
		t.Fatalf("read final amount: %v", err)
	}

	return code, final
}

// tillWithMatcha registers a shop with a QRIS sticker, one product, and a
// cashier signed in at the counter, returning the owner token, tenant, and product.
func tillWithMatcha(t *testing.T, client *laraveltest.Client, price int) (string, uuid.UUID, uuid.UUID) {
	t.Helper()

	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", price, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	return owner.Token, owner.Tenant.ID, product
}

// TestCashierQRISUniqueCodeStartsAtZero proves the first charge of the day pays
// the plain price: no marker is added when nothing else is open.
func TestCashierQRISUniqueCodeStartsAtZero(t *testing.T) {
	client := tests.New(t)
	_, tenantID, product := tillWithMatcha(t, client, 15000)

	openQRISCharge(t, client, product)

	code, final := latestIntentAmounts(t, client, tenantID)
	if code != 0 {
		t.Fatalf("first charge unique code = %d, want 0", code)
	}
	if !final.Equal(numeric.MustParse("15000")) {
		t.Fatalf("first charge final amount = %s, want the plain 15000", final)
	}
}

// TestCashierQRISUniqueCodeSkipsATakenAmount proves the allocator matches on the
// final amount, not the base: a charge of 24950+50 blocks 25000+0, so the next
// 25000 charge carries +1.
func TestCashierQRISUniqueCodeSkipsATakenAmount(t *testing.T) {
	client := tests.New(t)
	_, tenantID, second := tillWithMatcha(t, client, 25000)

	// A charge whose base plus code lands exactly on 25000.
	seedIntent(t, client, tenantID, 24950, 50, models.IntentPending, time.Now().Add(time.Hour))

	openQRISCharge(t, client, second)

	code, final := latestIntentAmounts(t, client, tenantID)
	if code != 1 {
		t.Fatalf("charge over a taken 25000 unique code = %d, want 1", code)
	}
	if !final.Equal(numeric.MustParse("25001")) {
		t.Fatalf("charge final amount = %s, want 25001", final)
	}
}

// TestCashierQRISUniqueCodeOverflowsTheCheapBand proves the allocator prefers
// 0..100 and only reaches into 101..999 once that band is full.
func TestCashierQRISUniqueCodeOverflowsTheCheapBand(t *testing.T) {
	client := tests.New(t)
	_, tenantID, product := tillWithMatcha(t, client, 15000)

	for code := 0; code <= 100; code++ {
		seedIntent(t, client, tenantID, 15000, code, models.IntentPending, time.Now().Add(time.Hour))
	}

	openQRISCharge(t, client, product)

	code, _ := latestIntentAmounts(t, client, tenantID)
	if code != 101 {
		t.Fatalf("charge over a full 0..100 band = %d, want 101", code)
	}
}

// TestCashierQRISUniqueCodeKeepsAnExpiredAmountInCooldown proves an expired
// charge's amount stays blocked during the cooldown window, so a transfer that
// left the buyer's wallet late cannot match a newer charge that reused it.
func TestCashierQRISUniqueCodeKeepsAnExpiredAmountInCooldown(t *testing.T) {
	client := tests.New(t)
	_, tenantID, product := tillWithMatcha(t, client, 15000)

	seedIntent(t, client, tenantID, 15000, 0, models.IntentExpired, time.Now().Add(-5*time.Minute))

	openQRISCharge(t, client, product)

	code, final := latestIntentAmounts(t, client, tenantID)
	if code != 1 {
		t.Fatalf("charge over an expired slot in cooldown = %d, want 1", code)
	}
	if !final.Equal(numeric.MustParse("15001")) {
		t.Fatalf("charge final amount = %s, want 15001", final)
	}
}

// TestCashierQRISUniqueCodeReusesAnExpiredSlotAfterCooldown proves an expired
// charge releases its slot once the cooldown has passed, so the next charge
// loops back to the lowest code.
func TestCashierQRISUniqueCodeReusesAnExpiredSlotAfterCooldown(t *testing.T) {
	client := tests.New(t)
	_, tenantID, product := tillWithMatcha(t, client, 15000)

	seedIntent(t, client, tenantID, 15000, 0, models.IntentExpired,
		time.Now().Add(-actions.ExpiredCodeCooldown-time.Minute))

	openQRISCharge(t, client, product)

	code, final := latestIntentAmounts(t, client, tenantID)
	if code != 0 {
		t.Fatalf("charge over an expired slot past cooldown = %d, want 0", code)
	}
	if !final.Equal(numeric.MustParse("15000")) {
		t.Fatalf("charge final amount = %s, want 15000", final)
	}
}

// TestCashierQRISUniqueCodeLoopsBackAfterPaid proves paid charges release their
// slots: two paid 40000 charges no longer block 0, so the third 40000 charge
// pays the plain price.
func TestCashierQRISUniqueCodeLoopsBackAfterPaid(t *testing.T) {
	client := tests.New(t)
	_, tenantID, product := tillWithMatcha(t, client, 40000)

	seedIntent(t, client, tenantID, 40000, 0, models.IntentPending, time.Now().Add(time.Hour))
	seedIntent(t, client, tenantID, 40000, 1, models.IntentPending, time.Now().Add(time.Hour))
	if _, err := db.Exec(client.Context(),
		"update payment_intents set status = ?, paid_at = ? where tenant_id = ? and type = 'POS'",
		models.IntentPaid, time.Now(), tenantID,
	); err != nil {
		t.Fatalf("settle seeded intents: %v", err)
	}

	openQRISCharge(t, client, product)

	code, final := latestIntentAmounts(t, client, tenantID)
	if code != 0 {
		t.Fatalf("charge after two paid charges unique code = %d, want 0", code)
	}
	if !final.Equal(numeric.MustParse("40000")) {
		t.Fatalf("charge after two paid charges final amount = %s, want 40000", final)
	}
}

// TestCashierQRISNoUniqueCodeWhenAutoVerifyOff proves a shop without auto-verify
// pays the exact total, so no marker is ever added even when the plain amount is
// still inside an expired charge's cooldown window. A second cashier opening the
// same nominal while the first manual charge is still PENDING gets a clear 409
// in Indonesian, never the raw unique-violation fault.
func TestCashierQRISNoUniqueCodeWhenAutoVerifyOff(t *testing.T) {
	client := tests.New(t).WithoutRedirects()
	ownerToken, tenantID, product := tillWithMatcha(t, client, 15000)

	client.WithToken(ownerToken).PutJSON("/api/v1/owner/payment-config/qris", map[string]any{
		"is_auto_verify_enabled": false,
	}).AssertOK()

	seedIntent(t, client, tenantID, 15000, 0, models.IntentExpired, time.Now().Add(-time.Minute))

	openQRISCharge(t, client, product)

	code, final := latestIntentAmounts(t, client, tenantID)
	if code != 0 {
		t.Fatalf("unique code with auto-verify off = %d, want 0", code)
	}
	if !final.Equal(numeric.MustParse("15000")) {
		t.Fatalf("final amount with auto-verify off = %s, want the plain 15000", final)
	}

	// The first manual charge is still PENDING, so the same nominal is taken:
	// the counter gets the plain message back on the cart, not a raw fault.
	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/qris", cartForm(product)).
		AssertRedirectBackWithErrors("items")

	// The API surface answers the same clash with 409 and the same message,
	// never the database fault.
	conflict := client.WithToken(ownerToken).PostJSON("/api/v1/pos/payments/qris", map[string]any{
		"amount": 15000,
	})
	if conflict.Status != http.StatusConflict {
		t.Fatalf("manual API charge over a taken nominal status = %d, want 409", conflict.Status)
	}
	for _, leak := range []string{"payment_intents_active_amount_unique", "duplicate key", "SQLSTATE"} {
		if strings.Contains(conflict.Body, leak) {
			t.Fatalf("conflict leaked the database fault %q: %s", leak, conflict.Body)
		}
	}
	if !strings.Contains(conflict.Body, actions.ErrAmountInUse.Error()) {
		t.Fatalf("conflict body = %s, want %q", conflict.Body, actions.ErrAmountInUse.Error())
	}

	var pending int
	if err := db.SelectOneInto(client.Context(), &pending,
		"select count(*) from payment_intents where tenant_id = ? and type = 'POS' and status = ?",
		tenantID, models.IntentPending,
	); err != nil {
		t.Fatalf("count pending charges: %v", err)
	}
	if pending != 1 {
		t.Fatalf("pending charges after the refused twin = %d, want 1", pending)
	}
}

// TestCashierQRISCancelKeepsExpiresAtAndHoldsTheSlot proves cancelling a charge
// retires it without backdating expires_at, so the audit trail stays honest and
// the amount stays warm for the cooldown window.
func TestCashierQRISCancelKeepsExpiresAtAndHoldsTheSlot(t *testing.T) {
	client := tests.New(t)
	_, tenantID, product := tillWithMatcha(t, client, 15000)

	openQRISCharge(t, client, product)
	intentID, _, _ := latestIntent(t, client, tenantID)

	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/"+intentID+"/cancel", url.Values{}).
		AssertRedirect("/cashier")

	assertRetiredWithoutBackdate(t, client, intentID)

	openQRISCharge(t, client, product)
	code, _ := latestIntentAmounts(t, client, tenantID)
	if code != 1 {
		t.Fatalf("charge over a cancelled slot in cooldown = %d, want 1", code)
	}
}

// TestVoidKeepsExpiresAtAndHoldsTheSlot proves voiding a draft retires its charge
// without backdating expires_at, and the amount stays in cooldown afterwards.
func TestVoidKeepsExpiresAtAndHoldsTheSlot(t *testing.T) {
	client := tests.New(t)
	_, tenantID, product := tillWithMatcha(t, client, 15000)

	openQRISCharge(t, client, product)
	intentID, orderID, _ := latestIntent(t, client, tenantID)

	if _, err := actions.Void(client.Context(), tenantID, uuid.MustParse(orderID)); err != nil {
		t.Fatalf("Void() error = %v", err)
	}

	assertRetiredWithoutBackdate(t, client, intentID)

	openQRISCharge(t, client, product)
	code, _ := latestIntentAmounts(t, client, tenantID)
	if code != 1 {
		t.Fatalf("charge over a voided slot in cooldown = %d, want 1", code)
	}
}

// assertRetiredWithoutBackdate checks a cancelled or voided charge is EXPIRED
// and still carries an expiry no earlier than its creation.
func assertRetiredWithoutBackdate(t *testing.T, client *laraveltest.Client, intentID string) {
	t.Helper()

	var status string
	var backdated bool
	if err := db.SelectOneInto(client.Context(), &status,
		"select status from payment_intents where id = ?", intentID,
	); err != nil {
		t.Fatalf("read intent status: %v", err)
	}
	if status != string(models.IntentExpired) {
		t.Fatalf("retired intent status = %q, want EXPIRED", status)
	}
	if err := db.SelectOneInto(client.Context(), &backdated,
		"select expires_at < created_at from payment_intents where id = ?", intentID,
	); err != nil {
		t.Fatalf("read intent backdate flag: %v", err)
	}
	if backdated {
		t.Fatal("retired charge backdated expires_at before created_at")
	}
}

// TestOrderlessAPIChargesKeepEachOther proves two order-less API charges never
// retire or expire each other: each caller keeps a payable QR on its own amount.
func TestOrderlessAPIChargesKeepEachOther(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)

	first := client.WithToken(owner.Token).PostJSON("/api/v1/pos/payments/qris", map[string]any{
		"amount": 25000,
	}).AssertCreated().JSON[envelope[intentResponse]]().Data.Intent
	second := client.WithToken(owner.Token).PostJSON("/api/v1/pos/payments/qris", map[string]any{
		"amount": 25000,
	}).AssertCreated().JSON[envelope[intentResponse]]().Data.Intent

	if second.FinalAmount.Equal(first.FinalAmount) {
		t.Fatalf("parallel order-less charges share final amount %s", first.FinalAmount)
	}

	var pending int
	if err := db.SelectOneInto(client.Context(), &pending,
		"select count(*) from payment_intents where tenant_id = ? and type = 'POS' and status = ? and order_id is null",
		owner.Tenant.ID, models.IntentPending,
	); err != nil {
		t.Fatalf("count pending order-less charges: %v", err)
	}
	if pending != 2 {
		t.Fatalf("pending order-less charges = %d, want 2", pending)
	}

	client.WithToken(owner.Token).PostJSON("/api/v1/pos/payments/"+first.ID+"/confirm", map[string]any{}).
		AssertOK()

	var secondStatus string
	if err := db.SelectOneInto(client.Context(), &secondStatus,
		"select status from payment_intents where id = ?", second.ID,
	); err != nil {
		t.Fatalf("read second intent status: %v", err)
	}
	if secondStatus != string(models.IntentPending) {
		t.Fatalf("second order-less charge status after settling the first = %q, want PENDING", secondStatus)
	}
}

// TestCashierQRISParallelChargesGetDistinctAmounts proves two cashiers charging
// the same amount never share a final amount and never retire each other's
// pending QR: every till keeps its own draft order and its own live charge.
func TestCashierQRISParallelChargesGetDistinctAmounts(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)

	// Each till rides its own browser and its own database context, the way a
	// second terminal on the counter would. Shifts open one after another (the
	// PIN lockout counts failures per cashier), then the charges fire together.
	browsers := make([]*laraveltest.Client, 4)
	for i := range browsers {
		browsers[i] = client.NewBrowser().WithoutRedirects()
		openCashierShift(t, browsers[i], terminal.TerminalToken, cashier.ID.String(), "123456")
	}
	var wg sync.WaitGroup
	statuses := make([]int, 0, len(browsers))
	bodies := make([]string, 0, len(browsers))
	var mu sync.Mutex

	for _, till := range browsers {
		wg.Add(1)
		go func() {
			defer wg.Done()

			till = till.WithContext(db.Concurrent)
			resp := till.From("/cashier").Post("/cashier/payments/qris", cartForm(product))

			mu.Lock()
			statuses = append(statuses, resp.Status)
			bodies = append(bodies, resp.Body)
			mu.Unlock()
		}()
	}
	wg.Wait()

	for i, status := range statuses {
		if status != http.StatusFound {
			client.AssertNothingReported()
			t.Fatalf("parallel charge %d status = %d, want 302 (a redirect back to the POS)", i, status)
		}
	}
	for i, body := range bodies {
		if strings.Contains(body, "\"errors\":{\"") {
			t.Fatalf("parallel charge %d answered validation errors: %s", i, body)
		}
	}

	var pending int
	if err := db.SelectOneInto(client.Context(), &pending,
		"select count(*) from payment_intents where tenant_id = ? and type = 'POS' and status = ?",
		owner.Tenant.ID, models.IntentPending,
	); err != nil {
		t.Fatalf("count pending charges: %v", err)
	}
	if pending != len(statuses) {
		t.Fatalf("pending charges = %d, want %d (one live QR per till)", pending, len(statuses))
	}

	var orders int
	if err := db.SelectOneInto(client.Context(), &orders,
		"select count(distinct order_id) from payment_intents where tenant_id = ? and type = 'POS' and status = ?",
		owner.Tenant.ID, models.IntentPending,
	); err != nil {
		t.Fatalf("count pending orders: %v", err)
	}
	if orders != pending {
		t.Fatalf("pending charges span %d orders, want %d (one per draft)", orders, pending)
	}

	// No amount may be spoken for twice while both charges are live; the other
	// tills' pending rows were never retired, so the partial unique index holds
	// across all of them.
	var shared []float64
	if err := db.SelectInto(client.Context(), &shared,
		`select final_amount::float8 from payment_intents
		where tenant_id = ? and type = 'POS' and status = 'PENDING'
		group by final_amount having count(*) > 1`,
		owner.Tenant.ID,
	); err != nil {
		t.Fatalf("read shared active amounts: %v", err)
	}
	if len(shared) > 0 {
		t.Fatalf("two active charges share the final amount %v", shared)
	}
}
