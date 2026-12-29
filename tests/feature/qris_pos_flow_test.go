package feature_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"

	"app/models"
	"app/tests"
)

// posStatusResponse is the shape the POS polling route answers with.
type posStatusResponse struct {
	Data struct {
		Receipt *struct {
			Order struct {
				Status string `json:"status"`
			} `json:"order"`
			Items []struct {
				Quantity int `json:"quantity"`
			} `json:"items"`
		} `json:"receipt"`
	} `json:"data"`
}

// cartForm builds the indexed form the browser posts for a cart, matching the
// items[0][product_id] shape the request reader nests into a list.
func cartForm(productIDs ...uuid.UUID) url.Values {
	form := url.Values{
		"channel":            {"TAKEAWAY"},
		"service_identifier": {"A-1"},
	}
	for i, id := range productIDs {
		form.Set(fmt.Sprintf("items[%d][product_id]", i), id.String())
		form.Set(fmt.Sprintf("items[%d][quantity]", i), "1")
	}

	return form
}

// openQRISCharge posts a cart to the session route the way the POS page does.
// The route answers an Inertia visit with a redirect back to the POS, so the
// refreshed page carries the charge; the QR isn't posted back as JSON.
func openQRISCharge(t *testing.T, client *laraveltest.Client, items ...uuid.UUID) {
	t.Helper()

	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/qris", cartForm(items...)).
		AssertRedirect("/cashier")
}

// cashierOnShift registers a shop with a QRIS sticker, a product, and a cashier
// at the till, returning the owner token, listener token, and product id.
func cashierOnShift(t *testing.T, client *laraveltest.Client) (string, string, uuid.UUID) {
	t.Helper()

	owner := register(t, client, "owner@example.com")
	listener := configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	return owner.Token, listener, product
}

// latestIntent reads the newest POS charge the shop opened.
func latestIntent(t *testing.T, client *laraveltest.Client, tenantID uuid.UUID) (id, orderID, status string) {
	t.Helper()

	if err := db.SelectOneInto(client.Context(), &id,
		"select id from payment_intents where tenant_id = ? and type = 'POS' order by created_at desc limit 1",
		tenantID,
	); err != nil {
		t.Fatalf("read intent id: %v", err)
	}
	if err := db.SelectOneInto(client.Context(), &orderID,
		"select coalesce(order_id::text, '') from payment_intents where id = ?", id,
	); err != nil {
		t.Fatalf("read intent order id: %v", err)
	}
	if err := db.SelectOneInto(client.Context(), &status,
		"select status from payment_intents where id = ?", id,
	); err != nil {
		t.Fatalf("read intent status: %v", err)
	}

	return id, orderID, status
}

// TestCashierQRISChargeUsesServerPrices ignores a client-supplied amount: the
// charge is built from the cart and the product prices in the database.
func TestCashierQRISChargeUsesServerPrices(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	// The tampered amount rides along with the cart and must be ignored.
	tampered := cartForm(product, product)
	tampered.Set("amount", "1")
	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/qris", tampered).
		AssertRedirect("/cashier")

	var base numeric.Decimal
	if err := db.SelectOneInto(client.Context(), &base,
		"select base_amount from payment_intents where tenant_id = ? and type = 'POS' order by created_at desc limit 1",
		owner.Tenant.ID,
	); err != nil {
		t.Fatalf("read intent base amount: %v", err)
	}
	if !base.Equal(numeric.MustParse("30000")) {
		t.Fatalf("base amount = %s, want the server-computed 30000", base)
	}
}

// TestCashierQRISChargeThenConfirmDeductsStockOnce covers the whole session flow:
// the cashier opens a charge (draft order PENDING_PAYMENT), then confirms the
// transfer by hand. The order flips PAID and the stock is cut exactly once.
func TestCashierQRISChargeThenConfirmDeductsStockOnce(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")
	openQRISCharge(t, client, product)

	intentID, orderID, intentStatus := latestIntent(t, client, owner.Tenant.ID)
	if intentStatus != string(models.IntentPending) {
		t.Fatalf("intent status = %q, want PENDING", intentStatus)
	}
	if orderID == "" {
		t.Fatal("the charge did not link a draft order")
	}

	var orderStatus string
	if err := db.SelectOneInto(client.Context(), &orderStatus,
		"select status from orders where id = ?", orderID,
	); err != nil {
		t.Fatalf("read draft order status: %v", err)
	}
	if orderStatus != string(models.StatusPendingPayment) {
		t.Fatalf("draft order status = %q, want PENDING_PAYMENT", orderStatus)
	}
	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("500")) {
		t.Fatalf("stock before payment = %s, want 500 (a draft charge must not cut stock)", stock)
	}

	client.From("/cashier").
		Post("/cashier/payments/"+intentID+"/confirm", url.Values{}).
		AssertRedirect("/cashier")

	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after payment = %s, want 400 (one portion deducted)", stock)
	}

	// A second confirm is refused on the page's errors, so the panel shows why
	// nothing settled a second time instead of parsing a raw JSON body.
	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/"+intentID+"/confirm", url.Values{}).
		AssertRedirectBackWithErrors("intent")

	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after a double confirm = %s, want 400 (no second deduction)", stock)
	}

	// The paid status carries the settled order, so the POS prints the receipt
	// without posting a second sale.
	status := client.From("/cashier").Get("/cashier/payments/qris").
		AssertOK().JSON[posStatusResponse]().Data
	if status.Receipt == nil || status.Receipt.Order.Status != string(models.StatusCompleted) {
		t.Fatalf("paid status receipt = %+v, want the completed order", status.Receipt)
	}
	if len(status.Receipt.Items) != 1 {
		t.Fatalf("paid status receipt items = %d, want 1", len(status.Receipt.Items))
	}
}

// TestCashierQRISConfirmRacingTheWebhookDeductsOnce drives the owner's listener
// and the manual confirm into the same charge: only one of them may settle it,
// so the stock is cut exactly once.
func TestCashierQRISConfirmRacingTheWebhookDeductsOnce(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	listener := configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	material := createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")
	openQRISCharge(t, client, product)

	intentID, _, _ := latestIntent(t, client, owner.Tenant.ID)

	var finalAmount numeric.Decimal
	if err := db.SelectOneInto(client.Context(), &finalAmount,
		"select final_amount from payment_intents where id = ?", intentID,
	); err != nil {
		t.Fatalf("read final amount: %v", err)
	}

	client.WithHeader("X-Listener-Token", listener).PostJSON("/api/v1/webhooks/payment-listener", map[string]any{
		"source_app": "DANA",
		"raw_text":   "Pembayaran masuk Rp " + groupThousands(finalAmount.String()),
	}).AssertOK()

	client.From("/cashier").
		Post("/cashier/payments/"+intentID+"/confirm", url.Values{}).
		AssertRedirectBackWithErrors("intent")

	if stock := materialStock(t, client, owner.Token, material); !stock.Equal(numeric.MustParse("400")) {
		t.Fatalf("stock after webhook + manual confirm = %s, want 400 (exactly one deduction)", stock)
	}
}

// TestCashierQRISCancelTurnsTheDraftOrderCancelled closes a charge the buyer
// walked away from, and refuses to cancel one already settled.
func TestCashierQRISCancelTurnsTheDraftOrderCancelled(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")
	openQRISCharge(t, client, product)

	intentID, orderID, _ := latestIntent(t, client, owner.Tenant.ID)

	client.From("/cashier").
		Post("/cashier/payments/"+intentID+"/cancel", url.Values{}).
		AssertRedirect("/cashier")

	var orderStatus string
	if err := db.SelectOneInto(client.Context(), &orderStatus,
		"select status from orders where id = ?", orderID,
	); err != nil {
		t.Fatalf("read order status: %v", err)
	}
	if orderStatus != string(models.StatusCancelled) {
		t.Fatalf("draft order status after cancel = %q, want CANCELLED", orderStatus)
	}

	// Confirming a cancelled charge is refused, and so is cancelling twice.
	client.From("/cashier").
		Post("/cashier/payments/"+intentID+"/confirm", url.Values{}).
		AssertRedirectBackWithErrors("intent")
	client.From("/cashier").
		Post("/cashier/payments/"+intentID+"/cancel", url.Values{}).
		AssertRedirectBackWithErrors("intent")
}

// TestCashierQRISRoutesRefuseAGuestAndALockedShift keeps the QRIS counter routes
// behind the same session and shift lock as the rest of the cashier screens.
func TestCashierQRISRoutesRefuseAGuestAndALockedShift(t *testing.T) {
	guest := tests.New(t)
	guest.Post("/cashier/payments/qris", url.Values{"channel": {"TAKEAWAY"}}).AssertRedirect("/login")
	guest.Get("/cashier/payments/qris").AssertRedirect("/login")

	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	client.Get("/cashier/lock").AssertOK()

	client.From("/cashier").
		Post("/cashier/payments/qris", cartForm(product)).
		AssertRedirect("/cashier/lock")
}

// posPagePayment is the payment prop of the POS page an Inertia visit renders:
// the open charge and the draft order it settles.
type posPagePayment struct {
	Intent *struct {
		ID                string `json:"id"`
		Status            string `json:"status"`
		UniqueCode        int    `json:"unique_code"`
		FinalAmount       string `json:"final_amount"`
		DynamicQRISString string `json:"dynamic_qris_string"`
	} `json:"intent"`
	Order *struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"order"`
	Receipt *struct {
		Order struct {
			ID string `json:"id"`
		} `json:"order"`
	} `json:"receipt"`
}

// TestCashierQRISWebMutationsAnswerTheInertiaVisit is the regression guard: the
// browser posts these three routes, so each must answer with a redirect the
// Inertia client follows. A JSON body instead makes Inertia raise "a plain JSON
// response was received" over the POS.
func TestCashierQRISWebMutationsAnswerTheInertiaVisit(t *testing.T) {
	client := tests.New(t).WithoutRedirects()
	ownerToken, _, product := cashierOnShift(t, client)

	opened := client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/qris", cartForm(product))
	if status := opened.Status; status != http.StatusFound && status != http.StatusSeeOther {
		t.Fatalf("opening the charge status = %d, want a 302/303 redirect to the POS", status)
	}
	if strings.HasPrefix(opened.Body, "{\"status\"") {
		t.Fatalf("opening the charge answered raw JSON, not a redirect: %s", opened.Body)
	}

	tenantID := client.WithToken(ownerToken).Get("/api/v1/settings").
		AssertOK().JSON[models.Tenant]().ID
	intentID, _, _ := latestIntent(t, client, tenantID)

	confirmed := client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/"+intentID+"/confirm", url.Values{})
	if status := confirmed.Status; status != http.StatusFound && status != http.StatusSeeOther {
		t.Fatalf("confirming status = %d, want a 302/303 redirect to the POS", status)
	}
	if strings.HasPrefix(confirmed.Body, "{\"status\"") {
		t.Fatalf("confirming answered raw JSON, not a redirect: %s", confirmed.Body)
	}

	// The charge is settled now, so cancelling it is refused on the page's errors
	// instead of a raw JSON conflict.
	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/"+intentID+"/cancel", url.Values{}).
		AssertRedirectBackWithErrors("intent")
}

// TestCashierQRISCancelAnswersTheInertiaVisit cancels a charge that is still
// open: the route redirects back to the POS, never answering with a JSON body.
func TestCashierQRISCancelAnswersTheInertiaVisit(t *testing.T) {
	client := tests.New(t).WithoutRedirects()
	ownerToken, _, product := cashierOnShift(t, client)

	client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/qris", cartForm(product))

	tenantID := client.WithToken(ownerToken).Get("/api/v1/settings").
		AssertOK().JSON[models.Tenant]().ID
	intentID, _, _ := latestIntent(t, client, tenantID)

	cancelled := client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/"+intentID+"/cancel", url.Values{})
	if status := cancelled.Status; status != http.StatusFound && status != http.StatusSeeOther {
		t.Fatalf("cancelling status = %d, want a 302/303 redirect to the POS", status)
	}
	if strings.HasPrefix(cancelled.Body, "{\"status\"") {
		t.Fatalf("cancelling answered raw JSON, not a redirect: %s", cancelled.Body)
	}
}

// TestCashierPOSPageKeepsTheOpenChargeAfterAReload proves the POS page carries
// the pending charge as its payment prop, so the QR dialog opens on the redirect
// that follows the charge: a reload never loses the QR.
func TestCashierPOSPageKeepsTheOpenChargeAfterAReload(t *testing.T) {
	client := tests.New(t).WithoutRedirects()
	_, _, product := cashierOnShift(t, client)

	opened := client.WithHeader("X-Inertia", "true").
		From("/cashier").
		Post("/cashier/payments/qris", cartForm(product))
	if status := opened.Status; status != http.StatusFound && status != http.StatusSeeOther {
		t.Fatalf("opening the charge status = %d, want a redirect to the POS", status)
	}
	// The built asset version is what a browser sends with every visit once it
	// rendered the app; schema:test builds no manifest, so read it from a page.
	version := client.WithHeader("X-Inertia", "true").Get("/login").Header.Get("X-Inertia-Version")

	page := client.WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Version", version).
		Get("/cashier").
		AssertOK().
		Prop[posPagePayment]("payment")

	if page.Intent == nil || page.Intent.Status != string(models.IntentPending) {
		t.Fatalf("POS page payment intent = %+v, want the open PENDING charge", page.Intent)
	}
	if page.Intent.DynamicQRISString == "" {
		t.Fatal("the open charge reached the POS page without its dynamic QRIS payload")
	}
	if page.Order == nil || page.Order.Status != string(models.StatusPendingPayment) {
		t.Fatalf("POS page draft order = %+v, want the PENDING_PAYMENT draft", page.Order)
	}
	if page.Receipt != nil {
		t.Fatalf("an unpaid draft reached the POS page as a receipt: %+v", page.Receipt)
	}
}

func TestQRISRoutesRefuseAnotherTenant(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")
	openQRISCharge(t, client, product)

	intentID, _, _ := latestIntent(t, client, owner.Tenant.ID)

	stranger := tests.New(t)
	other := register(t, stranger, "other@example.com")
	stranger.WithToken(other.Token).
		PostJSON("/api/v1/pos/payments/"+intentID+"/confirm", map[string]any{}).
		AssertNotFound()
}

// TestFinanceReportIgnoresUnpaidDraftOrders keeps a PENDING_PAYMENT draft out of
// the omzet, so the dashboard only counts money that actually came in.
func TestFinanceReportIgnoresUnpaidDraftOrders(t *testing.T) {
	client := tests.New(t)
	owner := register(t, client, "owner@example.com")
	configureQRIS(t, client, owner.Token)
	product := createProduct(t, client, owner.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, owner.Token, []uuid.UUID{product}, 500, 100)

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")
	openQRISCharge(t, client, product)

	report := client.WithToken(owner.Token).GetJSON("/api/v1/reports/finance").
		AssertOK().JSON[envelope[financeResponse]]().Data
	gross, _ := dailyTotals(t, report)
	if len(report.Daily) != 0 || !gross.Equal(numeric.MustParse("0")) {
		t.Fatalf("finance report counted an unpaid draft: %+v", report.Daily)
	}
}
