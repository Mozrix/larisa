package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"
	"go.laravel.com/numeric"

	"app/models"
	"app/support/token"
	"app/tests"
)

func TestSuperAdminCanSaveBillingPricesAndMerchantQRIS(t *testing.T) {
	client := tests.New(t)
	mailtest.New(client)
	admin := createSuperAdmin(t, client)
	owner := register(t, client, "owner@example.com")
	const path = "/admin/billing"
	sticker := platformQRIS(t)
	form := url.Values{
		"pro_price": {"45000"}, "premium_price": {"90000"}, "qris_raw_string": {sticker},
	}

	client.NewBrowser().Get(path).AssertRedirect("/login")
	client.ActingAs(&owner.User).Get(path).AssertForbidden()
	client.ActingAs(&owner.User).Put(path, form).AssertForbidden()

	version := client.NewBrowser().WithHeader("X-Inertia", "true").Get("/login").Header.Get("X-Inertia-Version")
	console := client.ActingAs(&admin.User).WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).From(path)
	console.Get(path).AssertOK().AssertInertia("Admin/BillingSettings").
		AssertProp("prices.pro_price", 30000).
		AssertProp("qris", "")
	console.Put(path, url.Values{"pro_price": {"0"}, "premium_price": {"90000"}}).
		AssertRedirectBackWithErrors("pro_price")
	console.Put(path, url.Values{
		"pro_price": {"45000"}, "premium_price": {"90000"}, "qris_raw_string": {"invalid"},
	}).AssertRedirectBackWithErrors("qris_raw_string")
	client.AssertDatabaseHas("billing_settings", db.Values{"id": 1, "pro_price": 30000, "premium_price": 80000})

	console.Put(path, form).AssertRedirect(path).AssertFlash("success", "Pengaturan tagihan disimpan.")
	console.Get(path).AssertOK().AssertInertia("Admin/BillingSettings").
		AssertProp("prices.pro_price", 45000).
		AssertProp("prices.premium_price", 90000).
		AssertProp("merchant", "Larisa Admin").
		AssertProp("qris", sticker)

	hash, err := db.SelectOne[string](client.Context(),
		"select listener_token_hash from tenant_payment_configs where tenant_id is null")
	if err != nil || len(hash) != len(token.Hash("")) {
		t.Fatalf("expected stored listener hash, got length %d (%v)", len(hash), err)
	}
	console.Put(path, url.Values{"pro_price": {"46000"}, "premium_price": {"91000"}}).AssertRedirect(path)
	client.AssertDatabaseHas("tenant_payment_configs", db.Values{"qris_raw_string": sticker, "listener_token_hash": hash})
	replacement := staticQRIS(t)
	console.Put(path, url.Values{
		"pro_price": {"46000"}, "premium_price": {"91000"}, "qris_raw_string": {replacement},
	}).AssertRedirect(path)
	client.AssertDatabaseHas("tenant_payment_configs", db.Values{"qris_raw_string": replacement, "listener_token_hash": hash})

	client.ActingAs(&owner.User).Get("/langganan").AssertOK().AssertInertia("Owner/Langganan").
		AssertProp("prices.pro_price", 46000).
		AssertProp("prices.premium_price", 91000)
}

func TestSubscriptionInvoiceKeepsItsPlanAndPriceAfterAdminChangesPrices(t *testing.T) {
	client := tests.New(t)
	mailtest.New(client)
	admin := createSuperAdmin(t, client)
	proOwner := register(t, client, "pro@example.com")
	premiumOwner := register(t, client, "premium@example.com")
	listener := configureLarisaBilling(t, client)
	const path = "/api/v1/owner/billing/subscribe"
	pro := map[string]any{"plan": "PRO"}
	ownerAPI := client.WithToken(proOwner.Token)
	old := ownerAPI.PostJSON(path, pro).AssertCreated().JSON[envelope[billingResponse]]().Data

	client.ActingAs(&admin.User).Put("/admin/billing", url.Values{
		"pro_price": {"45000"}, "premium_price": {"30000"},
	}).AssertRedirect("/admin/billing")
	existing := ownerAPI.PostJSON(path, pro).AssertCreated().JSON[envelope[billingResponse]]().Data
	if existing.Intent.ID != old.Intent.ID || !existing.Price.Equal(numeric.FromInt(30000)) {
		t.Fatal("the existing Pro invoice should keep its QR and original price")
	}
	premium := client.WithToken(premiumOwner.Token).PostJSON(path, map[string]any{
		"plan": "PREMIUM",
	}).AssertCreated().JSON[envelope[billingResponse]]().Data
	if !premium.Price.Equal(numeric.FromInt(30000)) || !premium.Intent.FinalAmount.Equal(numeric.FromInt(30001)) {
		t.Fatalf("expected the new catalog price and a distinct QR amount, got %s and %s", premium.Price, premium.Intent.FinalAmount)
	}

	phone := client.WithHeader("X-Listener-Token", listener)
	phone.PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "LARISA", "raw_text": "Pembayaran pertama Rp 30.000",
	}).AssertOK().AssertJSONPath("data.matched", true)
	phone.PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "LARISA", "raw_text": "Pembayaran kedua Rp 30.001",
	}).AssertOK().AssertJSONPath("data.matched", true)
	client.AssertDatabaseHas("tenants", db.Values{"id": proOwner.Tenant.ID, "subscription_tier": models.TierPro})
	client.AssertDatabaseHas("tenants", db.Values{"id": premiumOwner.Tenant.ID, "subscription_tier": models.TierPremium})
}
