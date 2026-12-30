package feature_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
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
	QRIS  string          `json:"dynamic_qris"`
}

// TestBillingSubscribeActivatesPlanOnMatch proves the owner's subscription is
// paid with the platform's admin QRIS and a matching notification extends the
// plan by a month.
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
		t.Fatalf("final amount %s, want price %s", invoice.Intent.FinalAmount, invoice.Price)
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

func TestSubscriptionPageUsesAdminQRISWithUniqueAmount(t *testing.T) {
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
	if !intent.FinalAmount.Equal(numeric.FromInt(30000)) || !intent.BaseAmount.Equal(numeric.FromInt(30000)) {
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

func TestSubscriptionAmountsAreUniqueAcrossShopsAndRetriesReuseTheInvoice(t *testing.T) {
	client := tests.New(t).Freeze()
	mailtest.New(client)
	firstOwner := register(t, client, "owner@example.com")
	otherOwner := register(t, client, "other@example.com")
	listener := configureLarisaBilling(t, client)
	const path = "/api/v1/owner/billing/subscribe"
	pro := map[string]any{"plan": string(models.TierPro)}

	first := client.WithToken(firstOwner.Token).PostJSON(path, pro).AssertCreated().
		JSON[envelope[billingResponse]]().Data
	other := client.WithToken(otherOwner.Token).PostJSON(path, pro).AssertCreated().
		JSON[envelope[billingResponse]]().Data
	retry := client.WithToken(firstOwner.Token).PostJSON(path, pro).AssertCreated().
		JSON[envelope[billingResponse]]().Data
	if retry.Intent.ID != first.Intent.ID || retry.QRIS != first.QRIS {
		t.Fatal("retry should return the same payable invoice")
	}
	if !other.Intent.FinalAmount.Equal(numeric.FromInt(30001)) || first.QRIS == other.QRIS {
		t.Fatalf("second shop should have its own QRIS for 30001, got %s", other.Intent.FinalAmount)
	}

	premium := client.WithToken(firstOwner.Token).PostJSON(path, map[string]any{"plan": string(models.TierPremium)}).
		AssertCreated().JSON[envelope[billingResponse]]().Data
	fields, err := qris.Parse(premium.QRIS)
	if err != nil {
		t.Fatal(err)
	}
	expected := numeric.FromInt(80000)
	if !premium.Intent.FinalAmount.Equal(expected) ||
		!slices.Contains(fields, qris.TLV{Tag: "54", Value: expected.String()}) {
		t.Fatalf("expected a Premium QRIS for 80000, got %s", premium.Intent.FinalAmount)
	}
	client.AssertDatabaseHas("payment_intents", db.Values{"id": first.Intent.ID, "status": models.IntentExpired})
	client.AssertDatabaseHas("payment_intents", db.Values{"id": other.Intent.ID, "status": models.IntentPending})

	reopened := client.WithToken(firstOwner.Token).PostJSON(path, pro).AssertCreated().
		JSON[envelope[billingResponse]]().Data
	if !reopened.Intent.FinalAmount.Equal(numeric.FromInt(30002)) {
		t.Fatalf("new Pro invoice should skip the retired amount, got %s", reopened.Intent.FinalAmount)
	}

	client.WithHeader("X-Listener-Token", listener).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "LARISA",
		"raw_text":   "Pembayaran langganan Rp " + groupThousands(other.Intent.FinalAmount.String()),
	}).AssertOK().AssertJSONPath("data.matched", true)
	client.AssertDatabaseHas("payment_intents", db.Values{"id": other.Intent.ID, "status": models.IntentPaid})
	client.AssertDatabaseHas("payment_intents", db.Values{"id": reopened.Intent.ID, "status": models.IntentPending})

	client.Travel(actions.ExpiredCodeCooldown + time.Second)
	reused := client.WithToken(otherOwner.Token).PostJSON(path, pro).AssertCreated().
		JSON[envelope[billingResponse]]().Data
	if !reused.Intent.FinalAmount.Equal(numeric.FromInt(30001)) {
		t.Fatalf("new invoice should reuse the lowest free amount, got %s", reused.Intent.FinalAmount)
	}

	client.Travel(25 * time.Hour)
	if _, err := actions.ExpireIntents(client.Context()); err != nil {
		t.Fatal(err)
	}
	signedIn := loginAPI(t, client, "other@example.com")
	reset := client.WithToken(signedIn.Token).PostJSON(path, pro).AssertCreated().
		JSON[envelope[billingResponse]]().Data
	if reset.Intent.UniqueCode != 0 || !reset.Intent.FinalAmount.Equal(numeric.FromInt(30000)) {
		t.Fatalf("new invoice should return to the plan price, got %s", reset.Intent.FinalAmount)
	}
}

func TestBillingListenerLeavesAmbiguousLegacyAmountsUnmatched(t *testing.T) {
	client := tests.New(t)
	mailtest.New(client)
	firstOwner := register(t, client, "owner@example.com")
	otherOwner := register(t, client, "other@example.com")
	listener := configureLarisaBilling(t, client)
	const path = "/api/v1/owner/billing/subscribe"
	pro := map[string]any{"plan": string(models.TierPro)}
	first := client.WithToken(firstOwner.Token).PostJSON(path, pro).AssertCreated().
		JSON[envelope[billingResponse]]().Data
	other := client.WithToken(otherOwner.Token).PostJSON(path, pro).AssertCreated().
		JSON[envelope[billingResponse]]().Data
	if _, err := db.Table("payment_intents").WhereEq("id", other.Intent.ID).Update(client.Context(), db.Values{
		"unique_code": 0, "final_amount": first.Intent.FinalAmount, "dynamic_qris_string": first.QRIS,
	}); err != nil {
		t.Fatal(err)
	}

	client.WithHeader("X-Listener-Token", listener).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "LARISA", "raw_text": "Pembayaran langganan Rp 30.000",
	}).AssertOK().AssertJSONPath("data.matched", false)
	client.AssertDatabaseHas("payment_intents", db.Values{"id": first.Intent.ID, "status": models.IntentPending})
	client.AssertDatabaseHas("payment_intents", db.Values{"id": other.Intent.ID, "status": models.IntentPending})

	replacement := client.WithToken(firstOwner.Token).PostJSON(path, pro).AssertCreated().
		JSON[envelope[billingResponse]]().Data
	if !replacement.Intent.FinalAmount.Equal(numeric.FromInt(30001)) {
		t.Fatalf("expected a new invoice with an unambiguous amount, got %s", replacement.Intent.FinalAmount)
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
