package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/actions"
	"app/models"
	"app/support/qris"
	"app/support/token"
	"app/tests"
)

type billingResponse struct {
	Intent struct {
		ID          string          `json:"id"`
		UniqueCode  int             `json:"unique_code"`
		FinalAmount numeric.Decimal `json:"final_amount"`
		BaseAmount  numeric.Decimal `json:"base_amount"`
	} `json:"intent"`
	Plan  string          `json:"plan"`
	Price numeric.Decimal `json:"price"`
}

// TestBillingSubscribeActivatesPlanOnMatch proves the owner's subscription is
// paid with the platform's admin QRIS: the invoice asks for the plan price with
// no unique code, and a matching notification extends the plan by a month.
func TestBillingSubscribeActivatesPlanOnMatch(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	listener := configureLarisaBilling(t, client)

	// The trial makes every new shop PREMIUM for 14 days, so the test starts
	// from FREE to prove the matched invoice, not the trial, set the tier.
	if _, err := db.Exec(client.Context(),
		"update tenants set subscription_tier = ?, trial_ends_at = now() - interval '1 day' where id = ?",
		models.TierFree, owner.Tenant.ID,
	); err != nil {
		t.Fatalf("reset tenant to FREE: %v", err)
	}

	invoice := client.WithToken(owner.Token).PostJSON("/api/v1/owner/billing/subscribe", map[string]any{
		"plan": string(models.TierPro),
	}).AssertCreated().JSON[envelope[billingResponse]]().Data

	if invoice.Intent.UniqueCode != 0 {
		t.Fatalf("invoice unique code = %d, want 0", invoice.Intent.UniqueCode)
	}
	if !invoice.Intent.FinalAmount.Equal(invoice.Price) {
		t.Fatalf("final amount %s does not equal price %s", invoice.Intent.FinalAmount, invoice.Price)
	}

	client.WithHeader("X-Listener-Token", listener).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "LARISA",
		"raw_text":   "Pembayaran langganan Rp " + groupThousands(invoice.Intent.FinalAmount.String()),
	}).AssertOK()

	var tier string
	if err := db.SelectOneInto(client.Context(), &tier,
		"select subscription_tier from tenants where id = ?", owner.Tenant.ID,
	); err != nil {
		t.Fatalf("read tenant tier: %v", err)
	}
	if tier != string(models.TierPro) {
		t.Fatalf("tenant tier after matching invoice = %q, want PRO", tier)
	}

	var expiresAt *string
	if err := db.SelectOneInto(client.Context(), &expiresAt,
		"select subscription_expires_at::text from tenants where id = ?", owner.Tenant.ID,
	); err != nil {
		t.Fatalf("read tenant expiry: %v", err)
	}
	if expiresAt == nil {
		t.Fatal("matching a subscription invoice did not set subscription_expires_at")
	}
}

// TestSubscriptionPageUsesAdminQrisWithoutUniqueCode drives the billing screen
// the browser actually uses: the owner opens a plan from the session route, the
// invoice is paid with the platform admin QRIS at exactly the plan price with no
// unique code, the poll route returns it, and a guest or a non-owner is refused.
func TestSubscriptionPageUsesAdminQrisWithoutUniqueCode(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	// The shop's own sticker must never be charged for the subscription.
	configureQRIS(t, client, owner.Token)

	// No admin QRIS yet: the page answers a clear validation error, not a 500.
	client.WithHeader("X-Inertia", "true").
		ActingAs(&owner.User).
		From("/langganan").
		Post("/langganan/qris", url.Values{"plan": {string(models.TierPro)}}).
		AssertRedirectBackWithErrors("plan")

	// A guest is bounced to login and a cashier is refused outright.
	client.NewBrowser().
		Post("/langganan/qris", url.Values{"plan": {string(models.TierPro)}}).
		AssertRedirect("/login")

	cashier := registerNamed(t, client, "Kopi Senja", "Kasir Andi", "andi@example.com")
	if _, err := db.Table("users").WhereEq("id", cashier.User.ID).Update(client.Context(), db.Values{
		"role": models.RoleCashier,
	}); err != nil {
		t.Fatalf("set cashier role: %v", err)
	}
	demoted, err := model.Find[models.User](client.Context(), cashier.User.ID)
	if err != nil {
		t.Fatalf("reload cashier: %v", err)
	}
	client.WithHeader("X-Inertia", "true").
		ActingAs(&demoted).
		From("/langganan").
		Post("/langganan/qris", url.Values{"plan": {string(models.TierPro)}}).
		AssertForbidden()

	// With the admin sticker in place, "Lanjut" opens the invoice and redirects.
	configureLarisaBilling(t, client)

	client.WithHeader("X-Inertia", "true").
		ActingAs(&owner.User).
		From("/langganan").
		Post("/langganan/qris", url.Values{"plan": {string(models.TierPro)}}).
		AssertRedirect("/langganan")

	intent, err := db.SelectOne[models.PaymentIntent](client.Context(),
		"select * from payment_intents where tenant_id = ? and type = ? order by created_at desc limit 1",
		owner.Tenant.ID, models.IntentSubscription,
	)
	if err != nil {
		t.Fatalf("read subscription intent: %v", err)
	}
	if intent.UniqueCode != 0 {
		t.Fatalf("subscription unique code = %d, want 0", intent.UniqueCode)
	}
	if !intent.FinalAmount.Equal(intent.BaseAmount) || !intent.BaseAmount.Equal(numeric.FromInt(30000)) {
		t.Fatalf("base %s final %s, want 30000 for both", intent.BaseAmount, intent.FinalAmount)
	}
	if intent.DynamicQRISString == nil || !strings.Contains(*intent.DynamicQRISString, "Larisa Admin") {
		t.Fatalf("subscription QRIS = %v, want the admin sticker", intent.DynamicQRISString)
	}

	polled := client.ActingAs(&owner.User).Get("/langganan/qris").AssertOK().
		JSON[billingPollResponse]().Data.Intent
	if polled == nil || polled.ID != intent.ID.String() {
		t.Fatalf("polled invoice = %+v, want %s", polled, intent.ID)
	}
}

// billingPollResponse is the shape the billing panel's poll route answers with.
type billingPollResponse struct {
	Data struct {
		Intent *struct {
			ID string `json:"id"`
		} `json:"intent"`
	} `json:"data"`
}

// TestExpiredChargesAreSwept proves the scheduled sweep retires a charge past
// its window, so a QR the buyer never paid frees its unique code.
func TestExpiredChargesAreSwept(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)

	opened := client.WithToken(owner.Token).PostJSON("/api/v1/pos/payments/qris", map[string]any{
		"amount": 15000,
	}).AssertCreated().JSON[envelope[intentResponse]]().Data.Intent

	if _, err := db.Exec(client.Context(),
		"update payment_intents set expires_at = now() - interval '1 minute' where id = ?", opened.ID,
	); err != nil {
		t.Fatalf("backdate intent: %v", err)
	}

	if _, err := actions.ExpireIntents(client.Context()); err != nil {
		t.Fatalf("ExpireIntents() error = %v", err)
	}

	var status string
	if err := db.SelectOneInto(client.Context(), &status,
		"select status from payment_intents where id = ?", opened.ID,
	); err != nil {
		t.Fatalf("read intent status: %v", err)
	}
	if status != string(models.IntentExpired) {
		t.Fatalf("intent status after sweep = %q, want EXPIRED", status)
	}
}

// platformQRIS builds the platform's own sticker with a merchant name no shop
// carries, so a test can tell the admin QR from the shop's sticker.
func platformQRIS(t *testing.T) string {
	t.Helper()

	fields := []qris.TLV{
		{Tag: "00", Value: "01"},
		{Tag: "01", Value: "11"},
		{Tag: "26", Value: "0014ID.CO.QRIS.WWW0215ID10200123456780303UMI"},
		{Tag: "52", Value: "5814"},
		{Tag: "53", Value: "360"},
		{Tag: "58", Value: "ID"},
		{Tag: "59", Value: "Larisa Admin"},
		{Tag: "60", Value: "Jakarta"},
	}

	body, err := qris.Build(append(fields, qris.TLV{Tag: "63", Value: "0000"}))
	if err != nil {
		t.Fatalf("Build(platform QRIS) error = %v", err)
	}

	return body[:len(body)-4] + qris.CRC16(body[:len(body)-4])
}

// configureLarisaBilling stores Larisa's own QRIS sticker: the row without a
// tenant that collects subscription payments, with a listener token of its own.
func configureLarisaBilling(t *testing.T, client *laraveltest.Client) string {
	t.Helper()

	raw, err := token.Random(32)
	if err != nil {
		t.Fatalf("generate listener token: %v", err)
	}

	if _, err := db.Exec(client.Context(),
		`insert into tenant_payment_configs (id, tenant_id, qris_raw_string, merchant_name, listener_token_hash, is_auto_verify_enabled, created_at, updated_at)
		 values (?, null, ?, ?, ?, true, now(), now())`,
		uuid.New(), platformQRIS(t), "Larisa", token.Hash(raw),
	); err != nil {
		t.Fatalf("insert billing config: %v", err)
	}

	return raw
}
