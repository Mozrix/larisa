package feature_test

import (
	"testing"
	"time"
	"uuid"

	"app/tests"
)

// TestDashboardTrendCoversSevenDays keeps the owner chart honest: the trend
// always carries seven consecutive days ending today, and today's completed
// order shows up in the daily series and the channel breakdown.
func TestDashboardTrendCoversSevenDays(t *testing.T) {
	client := tests.New(t)
	session := register(t, client, "owner@example.com")

	matcha := createProduct(t, client, session.Token, "Matcha", 15000, 5000)
	createMaterial(t, client, session.Token, []uuid.UUID{matcha}, 5000, 100)

	client.WithToken(session.Token).PostJSON("/api/v1/orders", map[string]any{
		"channel":            "DINE_IN",
		"service_identifier": "A-12",
		"items":              []any{map[string]any{"product_id": matcha.String(), "quantity": 2}},
	}).AssertCreated()

	today := time.Now().UTC()
	response := client.ActingAs(&session.User).Get("/dashboard").
		AssertOK().
		AssertInertia("Owner/Dashboard").
		AssertProp("finance.daily.0.date", today.AddDate(0, 0, -29).Format("2006-01-02")).
		AssertProp("finance.daily.23.date", today.AddDate(0, 0, -6).Format("2006-01-02")).
		AssertProp("finance.daily.29.date", today.Format("2006-01-02")).
		AssertPropMissing("finance.daily.30.date").
		AssertProp("finance.channels.0.channel", "DINE_IN")

	response.AssertProp("finance.daily.29.gross_sales", "30000.00")
	response.AssertProp("finance.channels.0.gross_sales", "30000.00")
}
