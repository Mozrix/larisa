package feature_test

import (
	"net/url"
	"testing"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"

	"app/tests"
)

// TestRestockRequestFulfilledByOwner proves the owner marks a cashier restock
// request done, that the call is idempotent, and that stock stays untouched.
func TestRestockRequestFulfilledByOwner(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)
	other := register(t, client, "other@example.com")

	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	client.From("/cashier/warehouse").
		Post("/cashier/restock-requests", url.Values{
			"ingredient_id": {material.String()},
			"requested_qty": {"1000"},
			"urgency":       {"HIGH"},
		}).
		AssertRedirectBackWithoutErrors()

	requestID, err := db.SelectOne[uuid.UUID](client.Context(),
		"select id from restock_requests where tenant_id = ? order by created_at desc limit 1",
		owner.Tenant.ID,
	)
	if err != nil {
		t.Fatalf("failed to read the restock request: %v", err)
	}

	path := "/gudang/restock-requests/" + requestID.String() + "/fulfill"

	// A cashier cannot mark a request done.
	client.From("/gudang").Post(path, url.Values{}).AssertForbidden()

	// Another shop's owner gets a 404 instead of a leak.
	client.ActingAs(&other.User).From("/gudang").Post(path, url.Values{}).AssertNotFound()

	// The tenant's owner marks it done and the stock stays untouched.
	client.ActingAs(&owner.User).From("/gudang").Post(path, url.Values{}).AssertRedirectBackWithoutErrors()
	assertRestockStatus(t, client, requestID, "FULFILLED")
	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("500")) {
		t.Fatalf("expected stock to stay 500 after marking done, got %s", stock)
	}

	// Closing an already closed request is a no-op, not a 500.
	client.ActingAs(&owner.User).From("/gudang").Post(path, url.Values{}).AssertRedirectBackWithoutErrors()
	assertRestockStatus(t, client, requestID, "FULFILLED")
}

func assertRestockStatus(t *testing.T, client *laraveltest.Client, requestID uuid.UUID, want string) {
	t.Helper()

	status, err := db.SelectOne[string](client.Context(),
		"select status from restock_requests where id = ?", requestID,
	)
	if err != nil {
		t.Fatalf("failed to read restock status: %v", err)
	}
	if status != want {
		t.Fatalf("expected restock status %s, got %s", want, status)
	}
}
