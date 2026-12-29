package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"

	"app/models"
	"app/tests"
)

// TestWrongPINIsLoggedAsPINFailed proves a wrong terminal PIN is recorded as
// PIN_FAILED with the cashier id, apart from a failed password sign-in.
func TestWrongPINIsLoggedAsPINFailed(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)

	client.WithIP("203.0.113.60").PostJSON("/api/v1/auth/cashier-pin", map[string]any{
		"terminal_token": terminal.TerminalToken,
		"cashier_id":     cashier.ID.String(),
		"pin":            "000000",
	}).AssertUnauthorized()

	logged, err := db.SelectOne[int](client.Context(),
		"select count(*) from security_logs where event_type = ? and identifier = ? and ip_address = ?",
		models.SecurityPINFailed, cashier.ID.String(), "203.0.113.60")
	if err != nil || logged != 1 {
		t.Fatalf("expected one PIN_FAILED row with the cashier id, got %d (%v)", logged, err)
	}
}

// TestSecurityHeadersAreSet proves the global middleware pins scripts to
// same-origin and sets the referrer policy on every page.
func TestSecurityHeadersAreSet(t *testing.T) {
	client := tests.New(t)

	client.Get("/login").AssertOK().
		AssertHeaderContains("Content-Security-Policy", "script-src 'self'").
		AssertHeader("Referrer-Policy", "strict-origin-when-cross-origin")
}

// TestProductImageURLSchemeIsRejected keeps a script or SVG payload out of the
// product image column while accepting an http(s) URL.
func TestProductImageURLSchemeIsRejected(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	client.WithToken(owner.Token).PostJSON("/api/v1/products", map[string]any{
		"name":          "Jahat",
		"image_url":     "javascript:alert(1)",
		"selling_price": 10000,
		"hpp_amount":    5000,
	}).AssertStatus(http.StatusUnprocessableEntity)

	client.WithToken(owner.Token).PostJSON("/api/v1/products", map[string]any{
		"name":          "Svg",
		"image_url":     "data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=",
		"selling_price": 10000,
		"hpp_amount":    5000,
	}).AssertStatus(http.StatusUnprocessableEntity)

	client.WithToken(owner.Token).PostJSON("/api/v1/products", map[string]any{
		"name":          "Sah",
		"image_url":     "https://cdn.example.com/kopi.png",
		"selling_price": 10000,
		"hpp_amount":    5000,
	}).AssertCreated()
}

// TestOversizedNumbersAreRejected proves numeric input is bounded before the
// database, and a restock that would overflow numeric(12,2) answers 422.
func TestOversizedNumbersAreRejected(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	client.WithToken(owner.Token).PostJSON("/api/v1/products", map[string]any{
		"name":          "Mahal",
		"selling_price": 99999999999,
		"hpp_amount":    5000,
	}).AssertStatus(http.StatusUnprocessableEntity)

	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	client.WithToken(owner.Token).PostJSON("/api/v1/orders", map[string]any{
		"channel":            "TAKEAWAY",
		"service_identifier": "A-1",
		"items":              []any{map[string]any{"product_id": product.String(), "quantity": 100001}},
	}).AssertStatus(http.StatusUnprocessableEntity)

	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 9999999999, 10)
	overflow := client.WithToken(owner.Token).PostJSON("/api/v1/raw-materials/"+material.String()+"/restocks", map[string]any{
		"quantity": 5000,
	}).AssertStatus(http.StatusUnprocessableEntity)
	if strings.Contains(overflow.Body, "SQLSTATE") || strings.Contains(overflow.Body, "22003") {
		t.Fatalf("overflow response leaked database detail: %s", overflow.Body)
	}
}

// TestRawMaterialStockCannotGoNegativeInDatabase proves the check constraint
// holds even for a write that bypasses the application guards.
func TestRawMaterialStockCannotGoNegativeInDatabase(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	if _, err := db.Exec(client.Context(),
		"update raw_materials set current_stock = -1 where id = ?", material); err == nil {
		t.Fatal("expected the database to reject a negative current_stock")
	}
}

// TestMaterialFilterTreatsWildcardsLiterally keeps a % or _ in the search box
// from acting as a pattern wildcard.
func TestMaterialFilterTreatsWildcardsLiterally(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	rows := client.WithToken(owner.Token).GetJSON("/api/v1/raw-materials?q=%25%25%25").
		AssertOK().JSON[[]materialResponse]()
	if len(rows) != 0 {
		t.Fatalf("expected literal percent to match nothing, got %d rows", len(rows))
	}

	client.WithToken(owner.Token).GetJSON("/api/v1/raw-materials?q=" + strings.Repeat("a", 200)).
		AssertOK()
}

// TestCrossTenantProductAnswers422 proves an order line naming another shop's
// product answers 422 instead of a 500 with an internal message.
func TestCrossTenantProductAnswers422(t *testing.T) {
	client := tests.New(t)
	alpha := register(t, client, "alpha@example.com")
	product := createProduct(t, client, alpha.Token, "Matcha", 15000, 5000)
	beta := registerNamed(t, client, "Kopi Lain", "Pemilik Lain", "beta@example.com")

	client.WithToken(beta.Token).PostJSON("/api/v1/orders", map[string]any{
		"channel":            "TAKEAWAY",
		"service_identifier": "B-1",
		"items":              []any{map[string]any{"product_id": product.String(), "quantity": 1}},
	}).AssertStatus(http.StatusUnprocessableEntity)
}

// TestOwnerPromoSubsidyIsCapped proves an owner's subsidy cannot exceed half the
// gross, so the recorded payout can never be zeroed out.
func TestOwnerPromoSubsidyIsCapped(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 10000, 5000)

	client.WithToken(owner.Token).PostJSON("/api/v1/orders", map[string]any{
		"channel":            "TAKEAWAY",
		"service_identifier": "A-1",
		"promo_subsidy":      "10000",
		"items":              []any{map[string]any{"product_id": product.String(), "quantity": 1}},
	}).AssertCreated().AssertJSONPath("order.promo_subsidy", "5000.00")
}

// TestPlatformBillingListenerCannotMatchShopIntent proves a billing listener
// notification never settles another shop's POS charge of the same amount.
func TestPlatformBillingListenerCannotMatchShopIntent(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)
	listener := configureLarisaBilling(t, client)

	orderID := pendingOrder(t, client, "owner@example.com", owner.Tenant.ID, product)
	intentID, _, finalAmount := intentForOrder(t, client, owner.Tenant.ID, orderID)

	client.WithHeader("X-Listener-Token", listener).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "LARISA",
		"raw_text":   "Pembayaran masuk Rp " + groupThousands(finalAmount.String()),
	}).AssertOK()

	var intentStatus, orderStatus string
	if err := db.SelectOneInto(client.Context(), &intentStatus,
		"select status from payment_intents where id = ?", intentID); err != nil {
		t.Fatalf("read intent status: %v", err)
	}
	if err := db.SelectOneInto(client.Context(), &orderStatus,
		"select status from orders where id = ?", orderID); err != nil {
		t.Fatalf("read order status: %v", err)
	}
	if intentStatus != string(models.IntentPending) || orderStatus != string(models.StatusPendingPayment) {
		t.Fatalf("billing listener touched a shop charge: intent=%s order=%s", intentStatus, orderStatus)
	}
}

// TestWebhookListenerIsRateLimited proves a flood of listener posts is capped
// per client instead of hammering the database without bound.
func TestWebhookListenerIsRateLimited(t *testing.T) {
	client := tests.New(t)
	guest := client.WithIP("203.0.113.200")

	last := 0
	for range 61 {
		last = guest.WithHeader("X-Listener-Token", "not-a-real-token").
			PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
				"source_app": "DANA",
				"raw_text":   "Pembayaran masuk Rp 15.000",
			}).Status
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("61st listener post answered %d, want 429", last)
	}
}

// TestExhaustedChargeCancelsOrphanDraft proves a draft whose QRIS charge cannot
// be opened is cancelled instead of lingering without an intent.
func TestExhaustedChargeCancelsOrphanDraft(t *testing.T) {
	client := tests.New(t)
	_, tenantID, product := tillWithMatcha(t, client, 15000)

	for code := 0; code <= 999; code++ {
		seedIntent(t, client, tenantID, 15000, code, models.IntentPending, time.Now().Add(time.Hour))
	}

	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/qris", cartForm(product)).
		AssertStatus(http.StatusConflict)

	var pending, cancelled int
	if err := db.SelectOneInto(client.Context(), &pending,
		"select count(*) from orders where tenant_id = ? and status = ?",
		tenantID, models.StatusPendingPayment); err != nil {
		t.Fatalf("count pending drafts: %v", err)
	}
	if err := db.SelectOneInto(client.Context(), &cancelled,
		"select count(*) from orders where tenant_id = ? and status = ?",
		tenantID, models.StatusCancelled); err != nil {
		t.Fatalf("count cancelled drafts: %v", err)
	}
	if pending != 0 || cancelled != 1 {
		t.Fatalf("orphan draft after failed charge: pending=%d cancelled=%d, want 0 and 1", pending, cancelled)
	}
}

// TestRegisterPasswordOver72BytesRejected keeps the register form aligned with
// the reset form's bcrypt byte cap.
func TestRegisterPasswordOver72BytesRejected(t *testing.T) {
	client := tests.New(t)
	long := strings.Repeat("a", 73)

	client.PostJSON("/api/v1/auth/register", map[string]any{
		"business_name":         "Kopi Senja",
		"full_name":             "Bu Sari",
		"email":                 "sari@example.com",
		"password":              long,
		"password_confirmation": long,
	}).AssertStatus(http.StatusUnprocessableEntity)
}

// TestResetTokenIsNotReturnedInProps proves the reset link parks its token in
// the session and redirects to the clean URL instead of echoing it to the page.
func TestResetTokenIsNotReturnedInProps(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	createVerifiedAccount(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	token := requestResetToken(t, client, emails, "sari@example.com")

	guest := client.NewBrowser()
	page := guest.Get("/reset-password?token="+url.QueryEscape(token)).
		AssertOK().
		AssertInertia("Auth/ResetPassword").
		AssertProp("valid", true).
		AssertPropMissing("token")
	if strings.Contains(page.Body, token) {
		t.Fatal("reset page carried the reset token in its props")
	}
}
