package feature_test

import (
	"fmt"
	"testing"
	"uuid"

	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"

	"app/tests"
)

// cashierPOS opens a full terminal shift and returns the cashier's bearer token,
// so the tests below run as the lowest-privilege role the API accepts.
func cashierPOS(t *testing.T, client *laraveltest.Client, ownerToken, pin string) string {
	t.Helper()

	cashier := createCashier(t, client, ownerToken, "Kasir Andi", "K01", pin)
	terminal := rotateTerminalToken(t, client, ownerToken)

	return signInCashier(t, client, terminal.TerminalToken, cashier.ID, pin)
}

// TestCashierCannotInflatePromoSubsidy proves a cashier's checkout ignores the
// promo subsidy it sends: the order records zero subsidy, so the counter cannot
// shrink the shop's takings.
func TestCashierCannotInflatePromoSubsidy(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	matcha := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{matcha}, 5000, 100)

	cashierToken := cashierPOS(t, client, owner.Token, "123456")

	client.WithToken(cashierToken).PostJSON("/api/v1/orders", map[string]any{
		"channel":            "TAKEAWAY",
		"service_identifier": "A-12",
		"promo_subsidy":      "999999",
		"items":              []any{map[string]any{"product_id": matcha.String(), "quantity": 2}},
	}).AssertCreated().
		AssertJSONPath("order.promo_subsidy", "0.00")

	report := client.WithToken(owner.Token).GetJSON("/api/v1/reports/finance").
		AssertOK().JSON[financeResponse]()

	gross, _ := dailyTotals(t, report)
	if !gross.Equal(numeric.MustParse("30000")) {
		t.Fatalf("expected gross 30000, got %s", gross)
	}
}

// TestCashierCannotSetExternalOrderId proves the counter can't claim an online
// order id: the checkout drops the field, so no external id is recorded.
func TestCashierCannotSetExternalOrderId(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	matcha := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{matcha}, 5000, 100)

	cashierToken := cashierPOS(t, client, owner.Token, "123456")

	client.WithToken(cashierToken).PostJSON("/api/v1/orders", map[string]any{
		"channel":            "GOFOOD",
		"service_identifier": "A-12",
		"external_order_id":  "GF-TAKEN-OVER",
		"items":              []any{map[string]any{"product_id": matcha.String(), "quantity": 1}},
	}).AssertCreated().
		AssertJSONPath("order.external_order_id", nil)
}

// TestCashierGetsNoCostFields proves the cashier's read views drop the owner's
// margin: no HPP on products, no commission, subsidy, or payout on orders.
func TestCashierGetsNoCostFields(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	matcha := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{matcha}, 5000, 100)

	cashierToken := cashierPOS(t, client, owner.Token, "123456")

	orderID := client.WithToken(cashierToken).PostJSON("/api/v1/orders", map[string]any{
		"channel":            "TAKEAWAY",
		"service_identifier": "A-12",
		"items":              []any{map[string]any{"product_id": matcha.String(), "quantity": 1}},
	}).AssertCreated().JSON[orderResponse]().Order.ID

	client.WithToken(cashierToken).GetJSON("/api/v1/products").
		AssertOK().
		AssertJSONPath("0.name", "Matcha").
		AssertJSONMissingPath("0.hpp_amount")

	client.WithToken(cashierToken).GetJSON(fmt.Sprintf("/api/v1/products/%s", matcha)).
		AssertOK().
		AssertJSONMissingPath("product.hpp_amount")

	client.WithToken(cashierToken).GetJSON("/api/v1/orders").
		AssertOK().
		AssertJSONMissingPath("0.platform_commission").
		AssertJSONMissingPath("0.promo_subsidy").
		AssertJSONMissingPath("0.net_payout").
		AssertJSONMissingPath("0.tax_amount")

	client.WithToken(cashierToken).GetJSON(fmt.Sprintf("/api/v1/orders/%s", orderID)).
		AssertOK().
		AssertJSONMissingPath("order.platform_commission").
		AssertJSONMissingPath("order.promo_subsidy").
		AssertJSONMissingPath("order.net_payout").
		AssertJSONMissingPath("order.tax_amount")
}

// TestCashierMeHidesTaxAndCommissionConfig proves /me trims the tenant for a
// cashier: the identity and plan state stay, the tax and commission knobs go.
func TestCashierMeHidesTaxAndCommissionConfig(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	cashierToken := cashierPOS(t, client, owner.Token, "123456")

	client.WithToken(cashierToken).GetJSON("/api/v1/me").
		AssertOK().
		AssertJSONPath("data.tenant.business_name", "Kopi Senja").
		AssertJSONMissingPath("data.tenant.pb1_tax_pct").
		AssertJSONMissingPath("data.tenant.pph_final_pct").
		AssertJSONMissingPath("data.tenant.gofood_commission_pct")

	// The owner still reads the full tenant, tax and commission included.
	client.WithToken(owner.Token).GetJSON("/api/v1/me").
		AssertOK().
		AssertJSONPath("data.tenant.pb1_tax_pct", "0.00")
}

// TestCashierIsForbiddenFromBackOffice proves the role gate refuses a cashier's
// JSON request with a 403, so a back-office route never leaks data to the
// counter role.
func TestCashierIsForbiddenFromBackOffice(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	cashierToken := cashierPOS(t, client, owner.Token, "123456")

	for _, path := range []string{"/api/v1/raw-materials", "/api/v1/reports/finance"} {
		client.WithToken(cashierToken).GetJSON(path).AssertForbidden()
	}
}
