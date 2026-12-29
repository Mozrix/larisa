package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"uuid"

	"app/models"
	"app/support/token"
	"app/tests"
)

// TestQrisSettingsRequiresOwner keeps the settings form behind the session: a
// guest is bounced to the login page and a cashier is refused, so the sticker
// and the listener token stay with the shop's owner.
func TestQrisSettingsRequiresOwner(t *testing.T) {
	client := tests.New(t)

	// A guest never reaches the handler: the session middleware answers first.
	client.Get("/pengaturan").AssertRedirect("/login")

	register(t, client, "owner@example.com")
	cashier := registerNamed(t, client, "Kopi Senja", "Kasir Andi", "andi@example.com")
	if _, err := db.Table("users").WhereEq("id", cashier.User.ID).Update(client.Context(), db.Values{
		"role": models.RoleCashier,
	}); err != nil {
		t.Fatalf("set cashier role: %v", err)
	}

	// ActingAs signs in the cached user struct, so read the row back after the
	// role change or the gate would still see an owner.
	demoted, err := model.Find[models.User](client.Context(), cashier.User.ID)
	if err != nil {
		t.Fatalf("reload cashier: %v", err)
	}

	client.ActingAs(&demoted).Post("/pengaturan/qris", url.Values{
		"qris_raw_string": {staticQRIS(t)},
	}).AssertForbidden()
	client.ActingAs(&demoted).Put("/pengaturan/qris/auto-verify", url.Values{
		"is_auto_verify_enabled": {"1"},
	}).AssertForbidden()
}

// TestQrisSettingsSavesFromForm stores the sticker through the settings form and
// flashes the listener token once, so the owner can copy it from the redirect.
// The token is minted on the first save for a shop without a config, so no
// rotate flag is needed.
func TestQrisSettingsSavesFromForm(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	flashed := readQrisFlash(t, client, owner, func(c *laraveltest.Client) {
		c.Post("/pengaturan/qris", url.Values{
			"qris_raw_string":        {staticQRIS(t)},
			"is_auto_verify_enabled": {"1"},
		}).AssertRedirect("/pengaturan")
	})
	if flashed.ListenerToken == "" {
		t.Fatal("the first save did not flash a listener token")
	}
	if flashed.Success != "QRIS toko disimpan." {
		t.Fatalf("save flash = %q", flashed.Success)
	}

	client.ActingAs(&owner.User).Get("/pengaturan").
		AssertOK().
		AssertProp("qris_config.merchant_name", "Warung Bu Tini")
}

// TestQrisAutoVerifyMatchesSavedSticker proves the toggle follows the saved
// config, and that a shop with no sticker yet is refused instead of silently
// turning matching on.
func TestQrisAutoVerifyMatchesSavedSticker(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	client.ActingAs(&owner.User).From("/pengaturan").
		Put("/pengaturan/qris/auto-verify", url.Values{
			"is_auto_verify_enabled": {"1"},
		}).
		AssertRedirectBackWithErrors("is_auto_verify_enabled")

	configureQRIS(t, client, owner.Token)

	client.ActingAs(&owner.User).From("/pengaturan").
		Put("/pengaturan/qris/auto-verify", url.Values{
			"is_auto_verify_enabled": {"0"},
		}).
		AssertRedirectBackWithoutErrors()

	client.ActingAs(&owner.User).Get("/pengaturan").
		AssertOK().
		AssertProp("qris_config.is_auto_verify_enabled", false)
}

// qrisFlash captures the settings page's flash after a write, in the shape the
// card reads it: the token, the toast the layout shows, and the error the page
// renders when a write is refused without leaving the page.
type qrisFlash struct {
	ListenerToken string
	Success       string
	Error         string
}

// readQrisFlash performs the write and then a full Inertia visit to the settings
// page, which is where the redirected POST delivers its flash. A redirect alone is
// not an Inertia page, so the flash is read from the page it lands on.
func readQrisFlash(t *testing.T, client *laraveltest.Client, owner session, write func(*laraveltest.Client)) qrisFlash {
	t.Helper()

	write(client.WithHeader("X-Inertia", "true").ActingAs(&owner.User).From("/pengaturan"))

	version := client.WithHeader("X-Inertia", "true").Get("/login").Header.Get("X-Inertia-Version")
	page := client.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		ActingAs(&owner.User).
		Get("/pengaturan").
		AssertOK()

	// Both values are optional: a save on an already paired shop flashes no token.
	flash := page.JSON[struct {
		Flash map[string]string `json:"flash"`
	}]().Flash

	return qrisFlash{
		ListenerToken: flash["listener_token"],
		Success:       flash["success"],
		Error:         flash["error"],
	}
}

// paymentConfigRow is the stored config as the tests compare it across actions,
// so a rotation or a toggle can prove exactly which columns it touched.
type paymentConfigRow struct {
	QRISRawString       string
	ListenerTokenHash   string
	IsAutoVerifyEnabled bool
	UpdatedAt           time.Time
}

func readPaymentConfigRow(t *testing.T, client *laraveltest.Client, tenantID uuid.UUID) paymentConfigRow {
	t.Helper()

	var row paymentConfigRow
	if err := db.SelectOneInto(client.Context(), &row,
		"select qris_raw_string, listener_token_hash, is_auto_verify_enabled, updated_at from tenant_payment_configs where tenant_id = ?",
		tenantID,
	); err != nil {
		t.Fatalf("read payment config: %v", err)
	}

	return row
}

// demoteToCashier registers a second shop and turns its owner into a cashier, so
// the settings gates can be exercised against a role that must never reach them.
func demoteToCashier(t *testing.T, client *laraveltest.Client) models.User {
	t.Helper()

	cashier := registerNamed(t, client, "Kopi Senja", "Kasir Andi", "andi@example.com")
	if _, err := db.Table("users").WhereEq("id", cashier.User.ID).Update(client.Context(), db.Values{
		"role": models.RoleCashier,
	}); err != nil {
		t.Fatalf("set cashier role: %v", err)
	}

	// ActingAs signs in the cached struct, so read the row back after the change.
	demoted, err := model.Find[models.User](client.Context(), cashier.User.ID)
	if err != nil {
		t.Fatalf("reload cashier: %v", err)
	}

	return demoted
}

// TestQrisRotateTokenKeepsStickerAndToggleAndRetiresTheOldToken proves the
// rotation endpoint is a narrow write: it mints a new token and flashes it, while
// the saved sticker and the auto-verify flag stay as they were. The old token
// stops authenticating the listener at once and the new one takes over.
func TestQrisRotateTokenKeepsStickerAndToggleAndRetiresTheOldToken(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	oldToken := configureQRIS(t, client, owner.Token)

	before := readPaymentConfigRow(t, client, owner.Tenant.ID)

	// The rotation is an Inertia visit, so the answer must be a redirect the
	// client can follow, not a JSON body it cannot parse.
	flashed := readQrisFlash(t, client, owner, func(c *laraveltest.Client) {
		c.Post("/pengaturan/qris/rotate-token", url.Values{}).
			AssertRedirect("/pengaturan")
	})
	if flashed.ListenerToken == "" {
		t.Fatal("rotation flashed no listener token")
	}
	if flashed.Success != "Token listener berhasil diputar. Perbarui token pada perangkat listener." {
		t.Fatalf("rotation flash = %q", flashed.Success)
	}

	after := readPaymentConfigRow(t, client, owner.Tenant.ID)
	if after.ListenerTokenHash == before.ListenerTokenHash {
		t.Fatal("rotation left the listener token hash unchanged")
	}
	if want := token.Hash(flashed.ListenerToken); after.ListenerTokenHash != want {
		t.Fatalf("stored hash = %q, want the hash of the token it flashed", after.ListenerTokenHash)
	}
	if after.QRISRawString != before.QRISRawString {
		t.Fatal("rotation changed the stored QRIS string")
	}
	if !after.IsAutoVerifyEnabled {
		t.Fatal("rotation cleared is_auto_verify_enabled, want it to stay true")
	}

	newToken := flashed.ListenerToken

	// The listener phone still holds the retired token: it must be refused now.
	client.WithHeader("X-Listener-Token", oldToken).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp 25.000",
	}).AssertUnauthorized()

	client.WithHeader("X-Listener-Token", newToken).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp 25.000",
	}).AssertOK()
}

// TestQrisRotateTokenWithoutConfigFailsCleanly keeps a shop with no sticker from
// reading a rotation as a success. The card is an Inertia visit, so the refusal is
// a redirect back with an error flash the page renders, not a 500 or the error page.
func TestQrisRotateTokenWithoutConfigFailsCleanly(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")

	flash := readQrisFlash(t, client, owner, func(c *laraveltest.Client) {
		c.Post("/pengaturan/qris/rotate-token", url.Values{}).
			AssertRedirect("/pengaturan")
	})
	if flash.ListenerToken != "" {
		t.Fatal("a shop with no sticker was handed a listener token")
	}
	if flash.Error != "Simpan QRIS statis toko terlebih dahulu sebelum memutar token listener." {
		t.Fatalf("rotation without config flash = %q", flash.Error)
	}

	client.AssertDatabaseCount("tenant_payment_configs", 0)
}

// TestQrisSettingsWritesRefuseCashier keeps the token and the toggle with the
// shop's owner; a cashier is refused before the handler runs.
func TestQrisSettingsWritesRefuseCashier(t *testing.T) {
	client := tests.New(t)
	register(t, client, "owner@example.com")
	demoted := demoteToCashier(t, client)

	client.WithHeader("X-Inertia", "true").ActingAs(&demoted).
		Post("/pengaturan/qris/rotate-token", url.Values{}).
		AssertForbidden()
	client.WithHeader("X-Inertia", "true").ActingAs(&demoted).
		Post("/pengaturan/qris/auto-verify", url.Values{
			"is_auto_verify_enabled": {"1"},
		}).
		AssertForbidden()
}

// TestQrisAutoVerifyToggleLeavesStickerAndTokenAlone proves the toggle is a
// narrow write in both directions: flipping it never touches the stored sticker
// or the listener token hash the paired phone signs with.
func TestQrisAutoVerifyToggleLeavesStickerAndTokenAlone(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)

	before := readPaymentConfigRow(t, client, owner.Tenant.ID)

	flashed := readQrisFlash(t, client, owner, func(c *laraveltest.Client) {
		c.Post("/pengaturan/qris/auto-verify", url.Values{
			"is_auto_verify_enabled": {"0"},
		}).AssertRedirect("/pengaturan")
	})
	if flashed.Success != "Pengaturan verifikasi otomatis diperbarui." {
		t.Fatalf("toggle flash = %q", flashed.Success)
	}

	disabled := readPaymentConfigRow(t, client, owner.Tenant.ID)
	if disabled.IsAutoVerifyEnabled {
		t.Fatal("toggle off left is_auto_verify_enabled true")
	}
	if disabled.ListenerTokenHash != before.ListenerTokenHash {
		t.Fatal("toggle off changed the listener token hash")
	}
	if disabled.QRISRawString != before.QRISRawString {
		t.Fatal("toggle off changed the stored QRIS string")
	}

	client.WithHeader("X-Inertia", "true").
		ActingAs(&owner.User).
		From("/pengaturan").
		Post("/pengaturan/qris/auto-verify", url.Values{
			"is_auto_verify_enabled": {"1"},
		}).
		AssertRedirect("/pengaturan")

	enabled := readPaymentConfigRow(t, client, owner.Tenant.ID)
	if !enabled.IsAutoVerifyEnabled {
		t.Fatal("toggle on left is_auto_verify_enabled false")
	}
	if enabled.ListenerTokenHash != before.ListenerTokenHash {
		t.Fatal("toggle on changed the listener token hash")
	}
	if enabled.QRISRawString != before.QRISRawString {
		t.Fatal("toggle on changed the stored QRIS string")
	}
}

// TestQrisSaveKeepsListenerAndToggleOnExistingConfig proves re-saving a sticker
// on a shop that already has a config does not reset the paired listener or the
// auto-verify flag.
func TestQrisSaveKeepsListenerAndToggleOnExistingConfig(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)

	before := readPaymentConfigRow(t, client, owner.Tenant.ID)

	flashed := readQrisFlash(t, client, owner, func(c *laraveltest.Client) {
		c.Post("/pengaturan/qris", url.Values{
			"qris_raw_string":        {staticQRIS(t)},
			"is_auto_verify_enabled": {"1"},
		}).AssertRedirect("/pengaturan")
	})
	if flashed.ListenerToken != "" {
		t.Fatal("re-saving the sticker minted a new listener token")
	}
	if flashed.Success != "QRIS toko disimpan." {
		t.Fatalf("save flash = %q", flashed.Success)
	}

	after := readPaymentConfigRow(t, client, owner.Tenant.ID)
	if after.ListenerTokenHash != before.ListenerTokenHash {
		t.Fatal("re-saving the sticker reset the listener token hash")
	}
	if !after.IsAutoVerifyEnabled {
		t.Fatal("re-saving the sticker cleared is_auto_verify_enabled")
	}
	if after.QRISRawString != before.QRISRawString {
		t.Fatal("re-saving the same sticker changed the stored QRIS string")
	}
}
