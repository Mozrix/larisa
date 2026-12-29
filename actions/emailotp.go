package actions

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"

	"app/mails"
	"app/models"
	"app/support/emaildomain"
)

const (
	// OTPTTL is how long a six-digit code stays usable.
	OTPTTL = 5 * time.Minute
	// OTPResendCooldown keeps a visitor from flooding one inbox: a new code
	// cannot be requested until this long after the previous one was issued.
	OTPResendCooldown = 60 * time.Second
	// OTPMaxAttempts is how many wrong guesses burn the live code.
	OTPMaxAttempts = 5
	otpLockout     = 60 * time.Second

	OTPPurposeRegister = "REGISTER"
	OTPPurposeLogin    = "LOGIN"

	otpCodeBound = 1000000
)

// wib is the Western Indonesia time zone the lockout notice shows the visitor.
var wib = time.FixedZone("WIB", 7*60*60)

// OTPCooldown answers a resend inside the 60-second window.
type OTPCooldown struct {
	Until      time.Time
	RetryAfter int
}

func (e OTPCooldown) Error() string {
	return "Tunggu sampai pukul " + e.Until.In(wib).Format("15:04") + " WIB sebelum meminta kode baru."
}

func (OTPCooldown) StatusCode() int {
	return http.StatusTooManyRequests
}

func (e OTPCooldown) Header() http.Header {
	return retryAfterHeader(e.RetryAfter)
}

// OTPLocked answers a code that five wrong guesses burned.
type OTPLocked struct {
	Until      time.Time
	RetryAfter int
}

func (e OTPLocked) Error() string {
	return "Terlalu banyak percobaan. Kode OTP dihanguskan. Coba lagi pukul " +
		e.Until.In(wib).Format("15:04") + " WIB."
}

func (OTPLocked) StatusCode() int {
	return http.StatusTooManyRequests
}

func (e OTPLocked) Header() http.Header {
	return retryAfterHeader(e.RetryAfter)
}

// OTPInvalid answers a code that is wrong, expired, already used, or superseded
// by a newer one.
type OTPInvalid struct{}

func (OTPInvalid) Error() string {
	return "Kode OTP tidak valid atau sudah kedaluwarsa."
}

func (OTPInvalid) StatusCode() int {
	return http.StatusUnprocessableEntity
}

// OTPIssue reports what issuing a code did. Sent is false when the mailer
// refused the message; the code was burned in that case so it cannot be used.
type OTPIssue struct {
	User      models.User
	Sent      bool
	MailErr   error
	ExpiresAt time.Time
}

// IssueOTP generates a fresh six-digit code for the account and purpose, mails
// it, and returns without ever exposing the code to the caller. A live code is
// invalidated first, so only the newest code can be redeemed. A request inside
// the resend cooldown or during a lockout is refused with 429 and Retry-After.
func IssueOTP(ctx context.Context, user models.User, purpose string) (OTPIssue, error) {
	issue := OTPIssue{User: user}
	var code string

	err := db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		latest, found, err := latestOTP(ctx, user.ID, purpose, true)
		if err != nil {
			return err
		}
		if found {
			if latest.LockedUntil != nil && now.Before(*latest.LockedUntil) {
				return OTPLocked{Until: *latest.LockedUntil, RetryAfter: secondsUntil(now, *latest.LockedUntil)}
			}
			if until := latest.CreatedAt.Add(OTPResendCooldown); now.Before(until) {
				return OTPCooldown{Until: until, RetryAfter: secondsUntil(now, until)}
			}
		}

		if _, err := db.Table("email_otp_codes").
			WhereEq("user_id", user.ID).
			WhereEq("purpose", purpose).
			WhereNull("consumed_at").
			Update(ctx, db.Values{"consumed_at": now}); err != nil {
			return fmt.Errorf("issue otp: invalidate old codes: %w", err)
		}

		issued, err := newOTPCode()
		if err != nil {
			return err
		}
		code = issued
		issue.ExpiresAt = now.Add(OTPTTL)

		if err := db.Table("email_otp_codes").Insert(ctx, db.Values{
			"id":         uuid.New(),
			"user_id":    user.ID,
			"purpose":    purpose,
			"code_hash":  hashOTP(ctx, user.ID, purpose, issued),
			"expires_at": issue.ExpiresAt,
			"created_at": now,
		}); err != nil {
			return fmt.Errorf("issue otp: store code: %w", err)
		}

		return nil
	})
	if err != nil {
		return OTPIssue{}, err
	}

	if err := sendOTP(ctx, user, code); err != nil {
		issue.MailErr = err
		if burnErr := burnLiveOTP(ctx, user.ID, purpose); burnErr != nil {
			issue.MailErr = errors.Join(issue.MailErr, burnErr)
		}

		return issue, nil
	}
	issue.Sent = true

	return issue, nil
}

// ConfirmOTP checks a code against the live row, consumes it, and stamps
// email_verified_at in one transaction. The hash comparison is constant time
// and a wrong guess increments the attempt counter; the fifth wrong guess burns
// the code and returns OTPLocked.
func ConfirmOTP(ctx context.Context, userID uuid.UUID, purpose, code string) (models.User, error) {
	var user models.User
	var rejected error

	err := db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		row, found, err := latestOTP(ctx, userID, purpose, true)
		if err != nil {
			return err
		}
		if !found || row.ConsumedAt != nil {
			rejected = OTPInvalid{}

			return nil
		}
		if row.LockedUntil != nil && now.Before(*row.LockedUntil) {
			rejected = OTPLocked{Until: *row.LockedUntil, RetryAfter: secondsUntil(now, *row.LockedUntil)}

			return nil
		}
		if !now.Before(row.ExpiresAt) {
			rejected = OTPInvalid{}

			return nil
		}

		expected := hashOTP(ctx, userID, purpose, code)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(row.CodeHash)) != 1 {
			rejected = recordOTPFailure(ctx, row, now)

			return nil
		}

		if _, err := db.Table("email_otp_codes").WhereEq("id", row.ID).
			Update(ctx, db.Values{"consumed_at": now}); err != nil {
			return fmt.Errorf("confirm otp: consume code: %w", err)
		}
		if _, err := db.Table("users").
			WhereEq("id", userID).
			WhereNull("email_verified_at").
			Update(ctx, db.Values{"email_verified_at": now.UTC()}); err != nil {
			return fmt.Errorf("confirm otp: verify email: %w", err)
		}

		loaded, err := db.SelectOne[models.User](ctx, "select * from users where id = ?", userID)
		if err != nil {
			return fmt.Errorf("confirm otp: load user: %w", err)
		}
		user = loaded

		return nil
	})
	if err != nil {
		return models.User{}, err
	}
	if rejected != nil {
		return models.User{}, rejected
	}

	return user, nil
}

// OTPResendCooldownSeconds reports how long the visitor must still wait before
// requesting another code, so the verify page can start its countdown.
func OTPResendCooldownSeconds(ctx context.Context, userID uuid.UUID, purpose string) (int, error) {
	row, found, err := latestOTP(ctx, userID, purpose, false)
	if err != nil || !found {
		return 0, err
	}

	now := date.Now(ctx)
	if row.LockedUntil != nil && now.Before(*row.LockedUntil) {
		return secondsUntil(now, *row.LockedUntil), nil
	}
	if until := row.CreatedAt.Add(OTPResendCooldown); now.Before(until) {
		return secondsUntil(now, until), nil
	}

	return 0, nil
}

// recordOTPFailure increments the attempt counter and burns the code once the
// fifth guess misses, returning the rejection the caller should surface.
func recordOTPFailure(ctx context.Context, row otpRow, now time.Time) error {
	attempts := row.Attempts + 1
	values := db.Values{"attempts": attempts}
	failure := error(OTPInvalid{})

	if attempts >= OTPMaxAttempts {
		until := now.Add(otpLockout)
		values["consumed_at"] = now
		values["locked_until"] = until
		failure = OTPLocked{Until: until, RetryAfter: secondsUntil(now, until)}
	}

	if _, err := db.Table("email_otp_codes").WhereEq("id", row.ID).
		Update(ctx, values); err != nil {
		return fmt.Errorf("confirm otp: record failure: %w", err)
	}

	return failure
}

type otpRow struct {
	ID          uuid.UUID  `db:"id"`
	CodeHash    string     `db:"code_hash"`
	Attempts    int        `db:"attempts"`
	ExpiresAt   time.Time  `db:"expires_at"`
	ConsumedAt  *time.Time `db:"consumed_at"`
	LockedUntil *time.Time `db:"locked_until"`
	CreatedAt   time.Time  `db:"created_at"`
}

// latestOTP loads the newest code for the account and purpose, optionally
// locking the row so two redemptions cannot race.
func latestOTP(ctx context.Context, userID uuid.UUID, purpose string, lock bool) (otpRow, bool, error) {
	query := `select id, code_hash, attempts, expires_at, consumed_at, locked_until, created_at
		from email_otp_codes where user_id = ? and purpose = ?
		order by created_at desc limit 1`
	if lock {
		query += " for update"
	}

	row, err := db.SelectOne[otpRow](ctx, query, userID, purpose)
	if db.IsNotFound(err) {
		return otpRow{}, false, nil
	}
	if err != nil {
		return otpRow{}, false, fmt.Errorf("load otp: %w", err)
	}

	return row, true, nil
}

// burnLiveOTP retires the live code when its email could not be delivered, so
// an undelivered code never stays redeemable.
func burnLiveOTP(ctx context.Context, userID uuid.UUID, purpose string) error {
	_, err := db.Table("email_otp_codes").
		WhereEq("user_id", userID).
		WhereEq("purpose", purpose).
		WhereNull("consumed_at").
		Update(ctx, db.Values{"consumed_at": date.Now(ctx)})
	if err != nil {
		return fmt.Errorf("burn otp: %w", err)
	}

	return nil
}

// sendOTP mails the code. The code travels only in the email body, never in an
// error or a log line.
func sendOTP(ctx context.Context, user models.User, code string) error {
	if user.Email == nil || *user.Email == "" {
		return fmt.Errorf("send otp: account has no email address")
	}
	if emaildomain.Blocked(ctx, *user.Email) {
		return fmt.Errorf("send otp: reserved email domain")
	}

	return mail.To(mail.Addr(*user.Email, user.FullName)).Send(ctx, mails.VerifyOTP{
		FullName:       user.FullName,
		Code:           code,
		ExpiresMinutes: int(OTPTTL.Minutes()),
	})
}

// newOTPCode returns a six-digit code from crypto/rand, zero padded so every
// code has the same width.
func newOTPCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(otpCodeBound))
	if err != nil {
		return "", fmt.Errorf("generate otp: %w", err)
	}

	return fmt.Sprintf("%06d", n.Int64()), nil
}

// hashOTP binds the code to the account and purpose with the app key, so a
// leaked digest cannot be reused on another row or brute-forced without it.
func hashOTP(ctx context.Context, userID uuid.UUID, purpose, code string) string {
	mac := hmac.New(sha256.New, []byte(config.From(ctx).App.Key))
	mac.Write([]byte(purpose + ":" + userID.String() + ":" + code))

	return hex.EncodeToString(mac.Sum(nil))
}

func secondsUntil(now, until time.Time) int {
	seconds := int(until.Sub(now).Seconds())
	if seconds < 1 {
		return 1
	}

	return seconds
}

func retryAfterHeader(seconds int) http.Header {
	return http.Header{"Retry-After": {strconv.Itoa(seconds)}}
}
