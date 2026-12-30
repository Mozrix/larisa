package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/mailtest"

	"app/mails"
	"app/tests"
)

func TestAPIRateLimitIsSharedAcrossRoutesAndIsolatedByIP(t *testing.T) {
	client := tests.New(t).Freeze()
	owner := register(t, client, "owner@example.com")
	caller := client.WithIP("203.0.113.60")

	for range 299 {
		caller.GetJSON("/api/version").AssertOK()
	}
	caller.GetJSON("/api/v1/me").AssertUnauthorized().
		AssertHeader("X-RateLimit-Remaining", "0")

	caller.WithToken(owner.Token).GetJSON("/api/v1/me").
		AssertTooManyRequests().AssertHeaderPresent("Retry-After")
	caller.WithHeader("X-Forwarded-For", "203.0.113.61").GetJSON("/api/version").
		AssertTooManyRequests()
	caller.WithIP("203.0.113.61").WithToken(owner.Token).
		GetJSON("/api/v1/me").AssertOK()

	client.Travel(time.Second)
	caller.WithToken(owner.Token).GetJSON("/api/v1/me").AssertOK()
}

func TestPasswordLoginLimitIsSharedAcrossWebAndAPI(t *testing.T) {
	client := tests.New(t).Freeze()
	const email = "owner@example.com"
	createVerifiedAccount(t, client, "Kopi Senja", "Bu Sari", email)
	createVerifiedAccount(t, client.WithIP("203.0.113.70"), "Teh Manis", "Pak Budi", "other@example.com")

	for request := 1; request <= 5; request++ {
		caller := client.WithIP(fmt.Sprintf("203.0.113.%d", request))
		caller.PostJSON("/api/v1/auth/login", map[string]any{
			"email": email, "password": "wrong-password",
		}).AssertUnprocessable()
		caller.From("/login").Post("/login", url.Values{
			"email": {strings.ToUpper(email)}, "password": {"wrong-password"},
		}).AssertRedirectBackWithErrors("email")
	}

	caller := client.WithIP("203.0.113.11")
	login := map[string]any{"email": email, "password": "password123"}
	caller.PostJSON("/api/v1/auth/login", login).
		AssertTooManyRequests().AssertHeaderPresent("Retry-After")
	caller.Post("/login", url.Values{"email": {email}, "password": {"password123"}}).
		AssertTooManyRequests().AssertHeaderPresent("Retry-After")
	loginAPI(t, caller, "other@example.com")

	client.Travel(time.Minute)
	caller.PostJSON("/api/v1/auth/login", login).AssertOK()
}

func TestPaymentListenerRateLimitStopsAdditionalNotifications(t *testing.T) {
	client := tests.New(t).Freeze()
	owner := register(t, client, "owner@example.com")
	listener := client.WithHeader("X-Listener-Token", configureQRIS(t, client, owner.Token))
	const path = "/api/v1/webhooks/payment-listener"
	body := map[string]any{"source_app": "DANA", "raw_text": "Pemberitahuan dari DANA"}
	for range 60 {
		listener.PostJSON(path, body).AssertOK()
	}

	listener.PostJSON(path, body).AssertTooManyRequests().
		AssertHeaderPresent("Retry-After")
	client.AssertDatabaseCount("payment_notifications", 60)

	client.Travel(time.Second)
	listener.PostJSON(path, body).AssertOK()
	client.AssertDatabaseCount("payment_notifications", 61)
}

func TestForgotPasswordRateLimitFollowsEmailAcrossIPs(t *testing.T) {
	client := tests.New(t).Freeze()
	emails := mailtest.New(client)
	const email = "owner@example.com"
	register(t, client, email)

	for request := 1; request <= 5; request++ {
		caller := client.WithIP(fmt.Sprintf("203.0.113.%d", request))
		requestResetToken(t, caller, emails, email)
	}

	client.WithIP("203.0.113.6").From("/forgot-password").
		Post("/forgot-password", url.Values{"email": {strings.ToUpper(email)}}).
		AssertRedirectBackWithErrors("email")
	if sent := len(emails.Sent[mails.ResetPassword]()); sent != 5 {
		t.Fatalf("expected five reset emails, got %d", sent)
	}
	client.AssertDatabaseCount("password_reset_tokens", 5)
}

func TestOTPEndpointsThrottleRequestsWithoutPendingChallenge(t *testing.T) {
	client := tests.New(t).Freeze()
	emails := mailtest.New(client)
	verifyForm := url.Values{"code": {"123456"}}

	for range 10 {
		client.Post("/verify-otp", verifyForm).AssertRedirect("/login")
	}
	client.Post("/verify-otp", verifyForm).AssertTooManyRequests().
		AssertHeaderPresent("Retry-After")

	for range 5 {
		client.Post("/resend-otp", url.Values{}).AssertRedirect("/login")
	}
	client.Post("/resend-otp", url.Values{}).AssertTooManyRequests().
		AssertHeaderPresent("Retry-After")
	emails.AssertNothingSent()
	client.AssertDatabaseCount("email_otp_codes", 0)
}
