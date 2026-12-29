package actions

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"app/models"
)

// TestWrongPINAnswersTheFifthAttemptWithTheLockout keeps the counter and the
// answer aligned: attempts one to four stay a plain rejection, the fifth trips
// the lock and already answers 429 with a positive Retry-After and a WIB notice.
func TestWrongPINAnswersTheFifthAttemptWithTheLockout(t *testing.T) {
	now := time.Now()
	cashier := models.User{}

	for attempt := 1; attempt < 5; attempt++ {
		cashier.RegisterFailedPIN(now)

		var rejected CashierPINRejected
		if err := pinFailure(cashier, now); !errors.As(err, &rejected) {
			t.Fatalf("attempt %d answered %T, want CashierPINRejected", attempt, err)
		}
	}

	cashier.RegisterFailedPIN(now)

	err := pinFailure(cashier, now)
	var locked CashierLocked
	if !errors.As(err, &locked) {
		t.Fatalf("fifth attempt answered %T, want CashierLocked", err)
	}
	if locked.StatusCode() != 429 {
		t.Fatalf("fifth attempt status = %d, want 429", locked.StatusCode())
	}
	if !strings.HasSuffix(locked.Error(), "WIB.") {
		t.Fatalf("fifth attempt message = %q, want it to end in WIB", locked.Error())
	}
	retryAfter := locked.Header().Get("Retry-After")
	if seconds, convErr := strconv.Atoi(retryAfter); convErr != nil || seconds <= 0 {
		t.Fatalf("fifth attempt Retry-After = %q, want a positive number of seconds", retryAfter)
	}
}

// TestLockedCashierStaysLockedUntilTheWindowPasses guards the sixth attempt and
// the moment the lock lapses.
func TestLockedCashierStaysLockedUntilTheWindowPasses(t *testing.T) {
	now := time.Now()
	cashier := models.User{}
	for range 5 {
		cashier.RegisterFailedPIN(now)
	}

	var locked CashierLocked
	if err := pinFailure(cashier, now.Add(time.Minute)); !errors.As(err, &locked) {
		t.Fatalf("inside the window answered %T, want CashierLocked", err)
	}
	if !locked.Until.Equal(*cashier.PINLockedUntil) {
		t.Fatalf("lockout until = %v, want %v", locked.Until, *cashier.PINLockedUntil)
	}

	var rejected CashierPINRejected
	afterWindow := locked.Until.Add(time.Second)
	if err := pinFailure(cashier, afterWindow); !errors.As(err, &rejected) {
		t.Fatalf("after the window answered %T, want CashierPINRejected", err)
	}
}
