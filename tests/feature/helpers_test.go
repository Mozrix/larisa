package feature_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/numeric"

	"app/models"
)

type session struct {
	Token  string        `json:"token"`
	User   models.User   `json:"user"`
	Tenant models.Tenant `json:"tenant"`
}

type envelope[T any] struct {
	Status  string `json:"status"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

type created struct {
	ID uuid.UUID `json:"id"`
}

type materialResponse struct {
	ID           uuid.UUID       `json:"id"`
	CurrentStock numeric.Decimal `json:"current_stock"`
}

type orderResponse struct {
	Order struct {
		ID uuid.UUID `json:"id"`
	} `json:"order"`
	Products []struct {
		ID             uuid.UUID `json:"id"`
		AvailableStock *int      `json:"available_stock"`
	} `json:"products"`
}

type financeResponse struct {
	Daily []struct {
		Date       string          `json:"date"`
		GrossSales numeric.Decimal `json:"gross_sales"`
		COGS       numeric.Decimal `json:"cogs"`
	} `json:"daily"`
}

type terminalToken struct {
	TerminalToken string `json:"terminal_token"`
	TerminalURL   string `json:"terminal_url"`
}

type cashierSummary struct {
	ID                uuid.UUID `json:"id"`
	FullName          string    `json:"full_name"`
	CashierCode       *string   `json:"cashier_code"`
	IsActive          bool      `json:"is_active"`
	PINStatus         string    `json:"pin_status"`
	TransactionsToday int       `json:"transactions_today"`
}

// dailyTotals sums the daily-only payload so tests can assert period totals.
func dailyTotals(t *testing.T, report financeResponse) (gross, cogs numeric.Decimal) {
	t.Helper()

	gross, cogs = numeric.MustParse("0"), numeric.MustParse("0")
	for _, day := range report.Daily {
		gross = gross.Add(day.GrossSales)
		cogs = cogs.Add(day.COGS)
	}

	return gross, cogs
}

func register(t *testing.T, client *laraveltest.Client, email string) session {
	t.Helper()

	return registerAccount(t, client, "Kopi Senja", "Pemilik", email)
}

// registerAccount walks the public API sign-up: the account starts unverified,
// the fixture marks the address verified, and login opens the session. Sign-up
// itself never returns a token, so every fixture follows the verified path.
func registerAccount(t *testing.T, client *laraveltest.Client, businessName, fullName, email string) session {
	t.Helper()

	verifyAddress(t, client, createUnverifiedAccount(t, client, businessName, fullName, email))

	return loginAPI(t, client, email)
}

// createUnverifiedAccount submits the API sign-up and returns the created user
// id; the account owes its OTP and holds no session.
func createUnverifiedAccount(t *testing.T, client *laraveltest.Client, businessName, fullName, email string) uuid.UUID {
	t.Helper()

	client.PostJSON("/api/v1/auth/register", map[string]any{
		"business_name":         businessName,
		"full_name":             fullName,
		"email":                 email,
		"password":              "password123",
		"password_confirmation": "password123",
	}).AssertStatus(http.StatusAccepted)

	var id uuid.UUID
	if err := db.SelectOneInto(client.Context(), &id, "select id from users where email = ?", email); err != nil {
		t.Fatalf("read registered user: %v", err)
	}

	return id
}

// createVerifiedAccount registers a verified account without signing it in, for
// tests that drive the sign-in flow themselves.
func createVerifiedAccount(t *testing.T, client *laraveltest.Client, businessName, fullName, email string) {
	t.Helper()

	verifyAddress(t, client, createUnverifiedAccount(t, client, businessName, fullName, email))
}

// verifyAddress marks a fixture account verified so tests that are not about
// the OTP gate can sign in and reach the back-office.
func verifyAddress(t *testing.T, client *laraveltest.Client, userID uuid.UUID) {
	t.Helper()

	if _, err := db.Table("users").WhereEq("id", userID).
		Update(client.Context(), db.Values{"email_verified_at": time.Now().UTC()}); err != nil {
		t.Fatalf("verify fixture user: %v", err)
	}
}

// loginAPI signs in through the JSON endpoint and returns the opened session.
func loginAPI(t *testing.T, client *laraveltest.Client, email string) session {
	t.Helper()

	return client.PostJSON("/api/v1/auth/login", map[string]any{
		"email":    email,
		"password": "password123",
	}).AssertOK().JSON[envelope[session]]().Data
}

func createProduct(t *testing.T, client *laraveltest.Client, token, name string, price, hpp int) uuid.UUID {
	t.Helper()

	return client.WithToken(token).PostJSON("/api/v1/products", map[string]any{
		"category":      "Kopi",
		"name":          name,
		"selling_price": price,
		"hpp_amount":    hpp,
	}).AssertCreated().JSON[created]().ID
}

func createMaterial(t *testing.T, client *laraveltest.Client, token string, productIDs []uuid.UUID, stock, takaran int) uuid.UUID {
	t.Helper()

	ids := make([]string, len(productIDs))
	for i, id := range productIDs {
		ids[i] = id.String()
	}

	return client.WithToken(token).PostJSON("/api/v1/raw-materials", map[string]any{
		"name":            "Susu UHT",
		"base_unit":       "ml",
		"current_stock":   stock,
		"min_stock_alert": 0,
		"recipes": []any{
			map[string]any{"product_ids": ids, "quantity_required": takaran},
		},
	}).AssertCreated().JSON[created]().ID
}

func materialStock(t *testing.T, client *laraveltest.Client, token string, id uuid.UUID) numeric.Decimal {
	t.Helper()

	return client.WithToken(token).GetJSON(fmt.Sprintf("/api/v1/raw-materials/%s", id)).
		AssertOK().JSON[materialResponse]().CurrentStock
}

func rotateTerminalToken(t *testing.T, client *laraveltest.Client, token string) terminalToken {
	t.Helper()

	return client.WithToken(token).
		PostJSON("/api/v1/cashiers/terminal-token/rotate", map[string]any{}).
		AssertCreated().
		JSON[envelope[terminalToken]]().Data
}

func createCashier(t *testing.T, client *laraveltest.Client, token, name, code, pin string) cashierSummary {
	t.Helper()

	return client.WithToken(token).
		PostJSON("/api/v1/cashiers", map[string]any{
			"full_name":    name,
			"cashier_code": code,
			"pin":          pin,
		}).
		AssertCreated().
		JSON[envelope[cashierSummary]]().Data
}

func signInCashier(t *testing.T, client *laraveltest.Client, terminal string, cashierID uuid.UUID, pin string) string {
	t.Helper()

	return client.PostJSON("/api/v1/auth/cashier-pin", map[string]any{
		"terminal_token": terminal,
		"cashier_id":     cashierID.String(),
		"pin":            pin,
	}).AssertOK().JSON[envelope[session]]().Data.Token
}

// assertPageFile keeps Inertia component names honest: the framework only checks
// resources/js/pages itself, and the pages now live per role.
func assertPageFile(t *testing.T, component string) {
	t.Helper()

	path := filepath.Join("..", "..", "resources", "js", "pages", filepath.FromSlash(component)+".tsx")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected the Inertia page %q at %s: %v", component, path, err)
	}
}
