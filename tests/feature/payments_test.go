package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"

	"app/models"
	"app/support/qris"
	"app/support/token"
	"app/tests"
)

// staticQRIS builds a static merchant payload with a valid CRC16, the same shape
// the owner's printed sticker carries once jsQR decodes it.
func staticQRIS(t *testing.T) string {
	t.Helper()

	fields := []qris.TLV{
		{Tag: "00", Value: "01"},
		{Tag: "01", Value: "11"},
		{Tag: "26", Value: "0014ID.CO.QRIS.WWW0215ID10200123456780303UMI"},
		{Tag: "52", Value: "5814"},
		{Tag: "53", Value: "360"},
		{Tag: "58", Value: "ID"},
		{Tag: "59", Value: "Warung Bu Tini"},
		{Tag: "60", Value: "Jakarta"},
	}

	body, err := qris.Build(append(fields, qris.TLV{Tag: "63", Value: "0000"}))
	if err != nil {
		t.Fatalf("Build(static QRIS) error = %v", err)
	}

	return body[:len(body)-4] + qris.CRC16(body[:len(body)-4])
}

type paymentConfigResponse struct {
	Configured          bool    `json:"configured"`
	MerchantName        *string `json:"merchant_name"`
	HasListener         bool    `json:"has_listener"`
	IsAutoVerifyEnabled bool    `json:"is_auto_verify_enabled"`
	ListenerToken       string  `json:"listener_token"`
}

type intentResponse struct {
	Intent struct {
		ID          string          `json:"id"`
		Status      string          `json:"status"`
		UniqueCode  int             `json:"unique_code"`
		FinalAmount numeric.Decimal `json:"final_amount"`
		BaseAmount  numeric.Decimal `json:"base_amount"`
	} `json:"intent"`
}

// configureQRIS saves the shop's sticker and returns the listener token it minted.
func configureQRIS(t *testing.T, client *laraveltest.Client, token string) string {
	t.Helper()

	saved := client.WithToken(token).PostJSON("/api/v1/owner/payment-config/qris", map[string]any{
		"qris_raw_string":        staticQRIS(t),
		"is_auto_verify_enabled": true,
		"rotate_token":           true,
	}).AssertOK().JSON[envelope[paymentConfigResponse]]().Data

	if saved.ListenerToken == "" {
		t.Fatal("saving the QRIS config did not return a listener token")
	}

	return saved.ListenerToken
}

// TestPaymentConfigRejectsBadChecksum keeps a corrupted sticker out of the
// database: the CRC16 check is the only thing standing between the owner and a
// QR that every wallet would refuse.
func TestPaymentConfigRejectsBadChecksum(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	payload := staticQRIS(t)
	broken := payload[:len(payload)-4] + "0000"
	if broken == payload {
		broken = payload[:len(payload)-4] + "FFFF"
	}

	client.WithToken(owner.Token).PostJSON("/api/v1/owner/payment-config/qris", map[string]any{
		"qris_raw_string": broken,
	}).AssertStatus(422)
}

// TestPaymentConfigStoresOnlyTokenHash proves the raw listener token is shown
// once and never stored, so a database leak cannot be replayed against the
// webhook.
func TestPaymentConfigStoresOnlyTokenHash(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	token := configureQRIS(t, client, owner.Token)

	var stored string
	if err := db.SelectOneInto(client.Context(), &stored,
		"select listener_token_hash from tenant_payment_configs where tenant_id = ?", owner.Tenant.ID,
	); err != nil {
		t.Fatalf("read listener token hash: %v", err)
	}
	if stored == token || strings.Contains(stored, token) {
		t.Fatalf("stored listener token %q equals or contains the raw token", stored)
	}

	shown := client.WithToken(owner.Token).GetJSON("/api/v1/owner/payment-config/qris").
		AssertOK().JSON[envelope[paymentConfigResponse]]().Data
	if shown.ListenerToken != "" {
		t.Fatal("reading the config returned the listener token again")
	}
	if !shown.HasListener || !shown.Configured {
		t.Fatalf("config after save = %+v, want configured with a listener", shown)
	}
}

// TestPOSPaymentWebhookSettlesThePendingCharge covers the whole counter flow: the
// cashier opens a dynamic charge, the owner's listener reports the transfer, and
// the charge turns PAID without the server polling anything.
func TestPOSPaymentWebhookSettlesThePendingCharge(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	listener := configureQRIS(t, client, owner.Token)

	opened := client.WithToken(owner.Token).PostJSON("/api/v1/pos/payments/qris", map[string]any{
		"amount": 25000,
	}).AssertCreated().JSON[envelope[intentResponse]]().Data.Intent

	if opened.Status != string(models.IntentPending) {
		t.Fatalf("opened charge status = %q, want PENDING", opened.Status)
	}
	if opened.UniqueCode < 0 || opened.UniqueCode > 999 {
		t.Fatalf("unique code = %d, want a code between 0 and 999", opened.UniqueCode)
	}

	client.WithHeader("X-Listener-Token", listener).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp " + groupThousands(opened.FinalAmount.String()),
	}).AssertOK()

	var status string
	if err := db.SelectOneInto(client.Context(), &status,
		"select status from payment_intents where id = ?", opened.ID,
	); err != nil {
		t.Fatalf("read intent status: %v", err)
	}
	if status != string(models.IntentPaid) {
		t.Fatalf("intent status after webhook = %q, want PAID", status)
	}

	client.AssertDatabaseCount("payment_notifications", 1)
}

// TestPaymentWebhookRejectsUnknownListener keeps an unauthenticated caller from
// settling charges by guessing amounts.
func TestPaymentWebhookRejectsUnknownListener(t *testing.T) {
	client := tests.New(t)
	register(t, client, "owner@example.com")

	client.WithHeader("X-Listener-Token", "not-a-real-token").PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp 25.123",
	}).AssertStatus(401)
}

func TestPaymentListenerDeduplicatesDeliveryAfterAmountIsReused(t *testing.T) {
	client := tests.New(t).Freeze()
	owner := register(t, client, "owner@example.com")
	listener := client.WithHeader("X-Listener-Token", configureQRIS(t, client, owner.Token))
	counter := client.WithToken(owner.Token)
	const openPath = "/api/v1/pos/payments/qris"
	const listenerPath = "/api/v1/webhooks/payment-listener"
	charge := map[string]any{"amount": 25000}
	first := counter.PostJSON(openPath, charge).AssertCreated().
		JSON[envelope[intentResponse]]().Data.Intent
	message := "Pembayaran masuk Rp " + groupThousands(first.FinalAmount.String())
	listener.PostJSON(listenerPath, map[string]any{"source_app": "DANA", "raw_text": message}).
		AssertOK().AssertJSONPath("data.matched", true)

	second := counter.PostJSON(openPath, charge).AssertCreated().
		JSON[envelope[intentResponse]]().Data.Intent
	if !first.FinalAmount.Equal(second.FinalAmount) {
		t.Fatal("expected the new charge to reuse the paid amount")
	}

	listener.PostJSON(listenerPath, map[string]any{
		"source_app": "DANA",
		"raw_text":   strings.Replace(message, "masuk ", "masuk  ", 1),
	}).AssertOK().AssertJSONPath("data.matched", false)
	client.AssertDatabaseCount("payment_notifications", 1)
	client.AssertDatabaseHas("payment_intents", db.Values{"id": second.ID, "status": models.IntentPending})

	listener.PostJSON(listenerPath, map[string]any{"source_app": "DANA", "raw_text": message + " dari Aulia"}).
		AssertOK().AssertJSONPath("data.matched", true)
	client.AssertDatabaseCount("payment_notifications", 2)
	client.AssertDatabaseHas("payment_intents", db.Values{"id": second.ID, "status": models.IntentPaid})
}

// TestCashierCanConfirmAChargeByHand is the manual fallback for a listener that
// is offline: the cashier settles the charge and a second confirm is refused.
func TestCashierCanConfirmAChargeByHand(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)

	opened := client.WithToken(owner.Token).PostJSON("/api/v1/pos/payments/qris", map[string]any{
		"amount": 40000,
	}).AssertCreated().JSON[envelope[intentResponse]]().Data.Intent

	client.WithToken(owner.Token).PostJSON("/api/v1/pos/payments/"+opened.ID+"/confirm", map[string]any{}).
		AssertOK()
	client.WithToken(owner.Token).PostJSON("/api/v1/pos/payments/"+opened.ID+"/confirm", map[string]any{}).
		AssertStatus(409)
}

// groupThousands lays an amount out the way an Indonesian notification app does,
// so the parser's separator handling is exercised end to end.
func groupThousands(digits string) string {
	whole := digits
	fraction := ""
	if index := strings.IndexByte(digits, '.'); index >= 0 {
		whole, fraction = digits[:index], digits[index:]
	}

	var grouped strings.Builder
	for index, digit := range whole {
		if index > 0 && (len(whole)-index)%3 == 0 {
			grouped.WriteByte('.')
		}
		grouped.WriteRune(digit)
	}

	return grouped.String() + fraction
}

// TestPaymentConfigAPIHonoursRotateToken proves the API's rotate_token flag still
// rotates the stored hash after the web form stopped sending one. The flag is
// read from the same JSON body Validate already decoded, so a body that was
// drained would leave the hash untouched and fail here.
func TestPaymentConfigAPIHonoursRotateToken(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	oldToken := configureQRIS(t, client, owner.Token)

	before := readPaymentConfigRow(t, client, owner.Tenant.ID)

	rotated := client.WithToken(owner.Token).PostJSON("/api/v1/owner/payment-config/qris", map[string]any{
		"qris_raw_string":        staticQRIS(t),
		"is_auto_verify_enabled": true,
		"rotate_token":           true,
	}).AssertOK().JSON[envelope[paymentConfigResponse]]().Data

	if rotated.ListenerToken == "" || rotated.ListenerToken == oldToken {
		t.Fatalf("rotate_token returned %q, want a fresh token", rotated.ListenerToken)
	}

	after := readPaymentConfigRow(t, client, owner.Tenant.ID)
	if after.ListenerTokenHash == before.ListenerTokenHash {
		t.Fatal("rotate_token left the listener token hash unchanged")
	}
	if want := token.Hash(rotated.ListenerToken); after.ListenerTokenHash != want {
		t.Fatalf("stored hash = %q, want the hash of the token it returned", after.ListenerTokenHash)
	}

	// The old hash is gone, so the phone still holding the old token is refused
	// and the token just issued is accepted.
	client.WithHeader("X-Listener-Token", oldToken).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp 25.000",
	}).AssertUnauthorized()
	client.WithHeader("X-Listener-Token", rotated.ListenerToken).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp 25.000",
	}).AssertOK()
}

// TestPaymentConfigAPIKeepsTokenWithoutRotateToken pins the other side: a plain
// re-save without the flag leaves the paired listener working.
func TestPaymentConfigAPIKeepsTokenWithoutRotateToken(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)

	before := readPaymentConfigRow(t, client, owner.Tenant.ID)

	saved := client.WithToken(owner.Token).PostJSON("/api/v1/owner/payment-config/qris", map[string]any{
		"qris_raw_string":        staticQRIS(t),
		"is_auto_verify_enabled": true,
	}).AssertOK().JSON[envelope[paymentConfigResponse]]().Data

	if saved.ListenerToken != "" {
		t.Fatal("re-saving without rotate_token returned a new listener token")
	}

	after := readPaymentConfigRow(t, client, owner.Tenant.ID)
	if after.ListenerTokenHash != before.ListenerTokenHash {
		t.Fatal("re-saving without rotate_token reset the listener token hash")
	}
}
