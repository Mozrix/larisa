package feature_test

import (
	"fmt"
	"testing"

	"app/tests"
)

func TestProductListExposesPrices(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	createProduct(t, client, owner.Token, "Matcha", 15000, 5000)

	client.WithToken(owner.Token).GetJSON("/api/v1/products").
		AssertOK().
		AssertJSONPath("0.name", "Matcha").
		AssertJSONPath("0.selling_price", "15000.00").
		AssertJSONPath("0.hpp_amount", "5000.00")
}

func TestOwnerUpdatesProductPrice(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	productID := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)

	client.WithToken(owner.Token).PutJSON(fmt.Sprintf("/api/v1/products/%s", productID), map[string]any{
		"category":      "Non-Kopi",
		"name":          "Matcha Premium",
		"selling_price": 22000,
		"hpp_amount":    8000,
		"is_active":     true,
	}).AssertOK().
		AssertJSONPath("name", "Matcha Premium").
		AssertJSONPath("selling_price", "22000.00")

	client.WithToken(owner.Token).GetJSON("/api/v1/products").
		AssertOK().
		AssertJSONPath("0.name", "Matcha Premium").
		AssertJSONPath("0.selling_price", "22000.00")
}

func TestProductUpdateIsTenantScoped(t *testing.T) {
	client := tests.New(t)
	alpha := register(t, client, "alpha@example.com")
	beta := register(t, client, "beta@example.com")
	productID := createProduct(t, client, alpha.Token, "Matcha", 15000, 5000)

	client.WithToken(beta.Token).PutJSON(fmt.Sprintf("/api/v1/products/%s", productID), map[string]any{
		"name":          "Taken Over",
		"selling_price": 1,
		"hpp_amount":    1,
	}).AssertNotFound()

	client.WithToken(alpha.Token).GetJSON("/api/v1/products").
		AssertOK().
		AssertJSONPath("0.name", "Matcha")
}
