package feature_test

import (
	"net/url"
	"testing"
	"uuid"

	"go.laravel.com/numeric"

	"app/tests"
)

// TestCashierWarehouseAdjustRecordsIncomingStock sends an incoming delivery from
// the cashier's warehouse and proves the material's stock moved.
func TestCashierWarehouseAdjustRecordsIncomingStock(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	client.From("/cashier/warehouse").
		Post("/cashier/warehouse/adjust", url.Values{
			"ingredient_id":   {material.String()},
			"adjustment_type": {"IN"},
			"quantity":        {"250"},
			"note":            {"Setoran susu dari supplier"},
		}).
		AssertRedirectBackWithoutErrors()

	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("750")) {
		t.Fatalf("expected 750 ml after the delivery, got %s", stock)
	}
}

// TestCashierRestockRequestReachesTheOwnerWarehouse records a restock request
// from the cashier's warehouse and reads it back on the owner's warehouse page.
func TestCashierRestockRequestReachesTheOwnerWarehouse(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	client.From("/cashier/warehouse").
		Post("/cashier/restock-requests", url.Values{
			"ingredient_id": {material.String()},
			"requested_qty": {"1000"},
			"urgency":       {"HIGH"},
			"note":          {"Susu hampir habis"},
		}).
		AssertRedirectBackWithoutErrors()

	client.ActingAs(&owner.User).Get("/gudang").
		AssertOK().
		AssertInertia("Owner/Gudang").
		AssertProp("restock_requests.0.material_name", "Susu UHT").
		AssertProp("restock_requests.0.requested_by_name", "Kasir Andi").
		AssertProp("restock_requests.0.requested_qty", "1000.00").
		AssertProp("restock_requests.0.urgency", "HIGH").
		AssertProp("restock_requests.0.status", "PENDING")
}
