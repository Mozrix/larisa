package feature_test

import (
	"fmt"
	"net/url"
	"testing"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/models"
	"app/tests"
)

func registerNamed(t *testing.T, client *laraveltest.Client, businessName, fullName, email string) session {
	t.Helper()

	return registerAccount(t, client, businessName, fullName, email)
}

func setTenantState(t *testing.T, client *laraveltest.Client, tenantID uuid.UUID, values db.Values) {
	t.Helper()

	if _, err := db.Table("tenants").WhereEq("id", tenantID).Update(client.Context(), values); err != nil {
		t.Fatalf("update tenant fixture: %v", err)
	}
}

// createSuperAdmin registers a platform account, promotes it, and parks its own
// tenant on the free plan so assertions count only the shops each test sets up.
func createSuperAdmin(t *testing.T, client *laraveltest.Client) session {
	t.Helper()

	admin := registerNamed(t, client, "Platform Larisa", "Super Admin", "admin@example.com")
	if _, err := db.Table("users").WhereEq("id", admin.User.ID).Update(client.Context(), db.Values{
		"role": models.RoleSuperAdmin,
	}); err != nil {
		t.Fatalf("promote super admin: %v", err)
	}
	admin.User.Role = models.RoleSuperAdmin

	old := time.Now().UTC().AddDate(0, 0, -60)
	setTenantState(t, client, admin.Tenant.ID, db.Values{
		"subscription_tier": models.TierFree,
		"is_active":         true,
		"created_at":        old,
		"trial_ends_at":     old,
	})

	return admin
}

// TestAdminConsoleIsSuperAdminOnly proves the console's pages and subscription
// form refuse owners and cashiers before any console handler runs.
func TestAdminConsoleIsSuperAdminOnly(t *testing.T) {
	client := tests.New(t)
	owner := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	target := registerNamed(t, client, "Teh Manis", "Pak Budi", "budi@example.com")

	cashier := createCashier(t, client, owner.Token, "Kasir Andi", "K01", "123456")
	terminal := rotateTerminalToken(t, client, owner.Token)
	openCashierShift(t, client, terminal.TerminalToken, cashier.ID.String(), "123456")

	path := fmt.Sprintf("/admin/tenants/%s/subscription", target.Tenant.ID)

	client.Get("/admin").AssertForbidden()
	client.Get("/admin/dashboard").AssertForbidden()
	client.Get("/admin/tenants").AssertForbidden()
	client.Patch(path, url.Values{"status": {"SUSPENDED"}}).AssertForbidden()

	client.Post("/logout", url.Values{})
	client.Post("/login", url.Values{"email": {"sari@example.com"}, "password": {"password123"}}).
		AssertRedirect("/dashboard")

	client.Get("/admin/dashboard").AssertForbidden()
	client.Get("/admin/tenants").AssertForbidden()
	client.Patch(path, url.Values{"status": {"SUSPENDED"}}).AssertForbidden()
}

// TestAdminDashboardSummarisesTenantsAndMRR checks the platform totals, the
// active plan split, the paid MRR estimate, and the newest tenant ordering.
func TestAdminDashboardSummarisesTenantsAndMRR(t *testing.T) {
	client := tests.New(t)
	admin := createSuperAdmin(t, client)

	past := time.Now().UTC().AddDate(0, 0, -30)
	trialFuture := time.Now().UTC().AddDate(0, 0, 10)

	pro := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	setTenantState(t, client, pro.Tenant.ID, db.Values{
		"subscription_tier": models.TierPro,
		"is_active":         true,
		"created_at":        past,
		"trial_ends_at":     past,
	})

	premium := registerNamed(t, client, "Teh Manis", "Pak Budi", "budi@example.com")
	setTenantState(t, client, premium.Tenant.ID, db.Values{
		"subscription_tier": models.TierPremium,
		"is_active":         true,
		"created_at":        past,
		"trial_ends_at":     past,
	})

	trial := registerNamed(t, client, "Matcha Bar", "Bu Rina", "rina@example.com")
	setTenantState(t, client, trial.Tenant.ID, db.Values{
		"subscription_tier": models.TierPremium,
		"is_active":         true,
		"created_at":        time.Now().UTC().AddDate(0, 0, -13),
		"trial_ends_at":     trialFuture,
	})

	suspended := registerNamed(t, client, "Kedai Sepi", "Pak Joko", "joko@example.com")
	setTenantState(t, client, suspended.Tenant.ID, db.Values{
		"subscription_tier": models.TierPro,
		"is_active":         false,
		"created_at":        time.Now().UTC(),
		"trial_ends_at":     past,
	})

	client.ActingAs(&admin.User).Get("/admin/dashboard").
		AssertOK().
		AssertInertia("Admin/Dashboard").
		AssertTitle("Larisa — Ringkasan SaaS").
		AssertProp("dashboard.total_tenants", 5).
		AssertProp("dashboard.active_tenants", 4).
		AssertProp("dashboard.tier_counts.pro", 1).
		AssertProp("dashboard.tier_counts.premium", 2).
		AssertProp("dashboard.tier_counts.free", 1).
		AssertProp("dashboard.mrr", 110000).
		AssertProp("dashboard.trial_tenants", 1).
		AssertProp("dashboard.trial_ending_soon", 1).
		AssertProp("dashboard.suspended_tenants", 1).
		AssertProp("dashboard.follow_ups.0.business_name", "Matcha Bar").
		AssertProp("dashboard.monthly_growth.5.pro", 1).
		AssertProp("dashboard.monthly_growth.5.premium", 2).
		AssertProp("dashboard.recent_tenants.0.business_name", "Kedai Sepi")
	assertPageFile(t, "Admin/Dashboard")
}

// TestAdminTenantsFilterBySearchPlanAndStatus lists the platform's shops and
// narrows them by shop name, owner name, plan, and status.
func TestAdminTenantsFilterBySearchPlanAndStatus(t *testing.T) {
	client := tests.New(t)
	admin := createSuperAdmin(t, client)

	kopi := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	setTenantState(t, client, kopi.Tenant.ID, db.Values{
		"subscription_tier": models.TierPro,
		"is_active":         true,
		"created_at":        time.Now().UTC().AddDate(0, 0, -2),
	})

	teh := registerNamed(t, client, "Teh Manis", "Pak Budi", "budi@example.com")
	setTenantState(t, client, teh.Tenant.ID, db.Values{
		"subscription_tier": models.TierPremium,
		"is_active":         true,
		"created_at":        time.Now().UTC().AddDate(0, 0, -1),
	})

	adminClient := client.ActingAs(&admin.User)

	adminClient.Get("/admin/tenants").
		AssertOK().
		AssertInertia("Admin/Tenants").
		AssertTitle("Larisa — Data UMKM & Paket").
		AssertProp("tenants.0.business_name", "Teh Manis").
		AssertProp("tenants.1.business_name", "Kopi Senja").
		AssertPropMissing("tenants.0.password_hash").
		AssertPropMissing("tenants.0.pin_hash").
		AssertPropMissing("tenants.0.pos_terminal_token_hash")
	assertPageFile(t, "Admin/Tenants")

	adminClient.Get("/admin/tenants?q=sari").
		AssertOK().
		AssertProp("tenants.0.business_name", "Kopi Senja").
		AssertPropMissing("tenants.1.business_name")
	adminClient.Get("/admin/tenants?q=budi").
		AssertOK().
		AssertProp("tenants.0.business_name", "Teh Manis").
		AssertPropMissing("tenants.1.business_name")
	adminClient.Get("/admin/tenants?tier=PREMIUM").
		AssertOK().
		AssertProp("tenants.0.business_name", "Teh Manis").
		AssertPropMissing("tenants.1.business_name")

	setTenantState(t, client, teh.Tenant.ID, db.Values{"is_active": false})

	adminClient.Get("/admin/tenants?status=SUSPENDED").
		AssertOK().
		AssertProp("tenants.0.business_name", "Teh Manis").
		AssertPropMissing("tenants.1.business_name")
	adminClient.Get("/admin/tenants?status=ACTIVE").
		AssertOK().
		AssertProp("tenants.0.business_name", "Kopi Senja").
		AssertPropMissing("tenants.2.business_name")
}

// TestAdminUpdatesTenantSubscriptionAndSuspendsTenant changes a shop's plan and
// status, then proves a suspended tenant is locked out of web and API.
func TestAdminUpdatesTenantSubscriptionAndSuspendsTenant(t *testing.T) {
	client := tests.New(t)
	admin := createSuperAdmin(t, client)
	target := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	path := fmt.Sprintf("/admin/tenants/%s/subscription", target.Tenant.ID)

	adminClient := client.ActingAs(&admin.User)
	adminClient.From("/admin/tenants").
		Patch(path, url.Values{"subscription_tier": {"PREMIUM"}, "status": {"SUSPENDED"}}).
		AssertRedirectBackWithoutErrors()

	updated, err := model.Find[models.Tenant](client.Context(), target.Tenant.ID)
	if err != nil {
		t.Fatalf("reload tenant: %v", err)
	}
	if updated.SubscriptionTier != models.TierPremium || updated.IsActive {
		t.Fatalf("expected PREMIUM + SUSPENDED, got %s active=%v", updated.SubscriptionTier, updated.IsActive)
	}

	client.ActingAs(&target.User).Get("/dashboard").AssertForbidden()
	client.WithToken(target.Token).GetJSON("/api/v1/products").AssertForbidden()

	client.ActingAs(&admin.User).From("/admin/tenants").
		Patch(path, url.Values{"status": {"ACTIVE"}}).
		AssertRedirectBackWithoutErrors()

	updated, err = model.Find[models.Tenant](client.Context(), target.Tenant.ID)
	if err != nil {
		t.Fatalf("reload tenant: %v", err)
	}
	if updated.SubscriptionTier != models.TierPremium || !updated.IsActive {
		t.Fatalf("expected PREMIUM + ACTIVE, got %s active=%v", updated.SubscriptionTier, updated.IsActive)
	}

	client.ActingAs(&target.User).Get("/dashboard").AssertOK()
}

// TestAdminSubscriptionUpdateValidatesInputAndTarget rejects an unsupported
// plan and answers 404 for an unknown tenant.
func TestAdminSubscriptionUpdateValidatesInputAndTarget(t *testing.T) {
	client := tests.New(t)
	admin := createSuperAdmin(t, client)
	target := registerNamed(t, client, "Kopi Senja", "Bu Sari", "sari@example.com")
	adminClient := client.ActingAs(&admin.User)

	adminClient.From("/admin/tenants").
		Patch(fmt.Sprintf("/admin/tenants/%s/subscription", target.Tenant.ID), url.Values{
			"subscription_tier": {"FREE"},
		}).
		AssertRedirectBackWithErrors("subscription_tier")

	adminClient.Patch(
		"/admin/tenants/00000000-0000-0000-0000-000000000000/subscription",
		url.Values{"status": {"ACTIVE"}},
	).AssertNotFound()
}
