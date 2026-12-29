// Package actions holds the multi-step domain writes shared by the JSON API and
// the Inertia pages.
package actions

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/mail"

	"app/mails"
	"app/models"
	"app/services/security"
	"app/support/emaildomain"
)

const (
	// PasswordResetTTL is the short life of a self-service reset link. A missed
	// link only means requesting a fresh one.
	PasswordResetTTL = 30 * time.Minute
	tokenBytes       = 32
	passwordMinLen   = 8
	passwordMaxBytes = 72

	mailStatusSent   = "sent"
	mailStatusFailed = "failed"
)

// PasswordResetRequest reports what a forgot-password submission did. An empty
// User means no active owner matched the address, so the handler answers the
// same generic message either way.
type PasswordResetRequest struct {
	User       *models.User
	MailStatus string
	MailErr    error
}

// InvalidPasswordResetToken answers a reset link that is unknown, expired,
// already used, or superseded by a newer link.
type InvalidPasswordResetToken struct{}

func (InvalidPasswordResetToken) Error() string {
	return "Tautan reset kata sandi tidak valid atau sudah kedaluwarsa."
}

func (InvalidPasswordResetToken) StatusCode() int {
	return 422
}

// WeakPassword answers a new password the policy refuses.
type WeakPassword struct {
	Reason string
}

func (e WeakPassword) Error() string {
	return e.Reason
}

func (WeakPassword) StatusCode() int {
	return 422
}

// RequestPasswordReset issues a fresh single-use reset link for the active owner
// that owns email and mails it. An unknown or inactive address yields an empty
// request and no error, so the caller always answers the same generic message.
// A reserved domain stops the same way: no token is issued and nothing reaches
// SMTP, because the message could never be delivered. Issuing a new link expires
// every older live link for that user first.
func RequestPasswordReset(ctx context.Context, email string) (PasswordResetRequest, error) {
	email = normalizeEmail(email)
	if emaildomain.Blocked(ctx, email) {
		return PasswordResetRequest{}, nil
	}

	var owner models.User
	var token, tokenHash string

	err := db.Transaction(ctx, func(ctx context.Context) error {
		user, err := db.SelectOne[models.User](ctx,
			"select * from users where email = ? and role = ? and is_active for update",
			email, models.RoleOwner,
		)
		if db.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("request password reset: load owner: %w", err)
		}

		now := date.Now(ctx)
		if _, err := db.Table("password_reset_tokens").
			WhereEq("user_id", user.ID).
			WhereNull("used_at").
			WhereNull("expired_at").
			Update(ctx, db.Values{"expired_at": now}); err != nil {
			return fmt.Errorf("request password reset: expire old tokens: %w", err)
		}

		issued, issuedHash, err := newResetToken()
		if err != nil {
			return err
		}
		if err := db.Table("password_reset_tokens").Insert(ctx, db.Values{
			"id":         uuid.New(),
			"user_id":    user.ID,
			"tenant_id":  user.TenantID.String(),
			"token_hash": issuedHash,
			"expires_at": now.Add(PasswordResetTTL),
			"created_at": now,
		}); err != nil {
			return fmt.Errorf("request password reset: store token: %w", err)
		}

		owner, token, tokenHash = user, issued, issuedHash

		return nil
	})
	if err != nil {
		return PasswordResetRequest{}, err
	}
	if token == "" {
		return PasswordResetRequest{}, nil
	}

	request := PasswordResetRequest{User: &owner, MailStatus: mailStatusSent}
	if err := sendResetLink(ctx, owner, token); err != nil {
		request.MailStatus = mailStatusFailed
		request.MailErr = err
		if err := expireResetToken(ctx, tokenHash); err != nil {
			request.MailErr = errors.Join(request.MailErr, err)
		}
	}

	return request, nil
}

// sendResetLink mails the one-time link. The token travels only in the email
// body, never in an error or a log line.
func sendResetLink(ctx context.Context, owner models.User, token string) error {
	cfg := config.From(ctx)
	link := strings.TrimRight(cfg.App.URL, "/") + "/reset-password?token=" + url.QueryEscape(token)

	return mail.To(mail.Addr(*owner.Email, owner.FullName)).Send(ctx, mails.ResetPassword{
		FullName:       owner.FullName,
		URL:            link,
		ExpiresMinutes: int(PasswordResetTTL.Minutes()),
	})
}

// expireResetToken retires a link whose email could not be delivered, so an
// undelivered token never stays usable.
func expireResetToken(ctx context.Context, tokenHash string) error {
	_, err := db.Table("password_reset_tokens").WhereEq("token_hash", tokenHash).
		Update(ctx, db.Values{"expired_at": date.Now(ctx)})
	if err != nil {
		return fmt.Errorf("expire password reset token: %w", err)
	}

	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// PasswordResetTarget reports the owner a live reset token belongs to, without
// consuming it, so the reset page can warn about a dead link before the user
// types a new password.
func PasswordResetTarget(ctx context.Context, token string) (models.User, error) {
	var user models.User

	err := db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := lockResetToken(ctx, token)
		if err != nil {
			return err
		}
		user = locked.user

		return nil
	})
	if err != nil {
		return models.User{}, err
	}

	return user, nil
}

// CompletePasswordReset sets a new bcrypt password from a live reset link,
// consumes the link, and revokes every active session the user holds. All
// writes share one transaction, so a reset that leaves an old session alive
// cannot commit.
func CompletePasswordReset(ctx context.Context, token, password string) (models.User, error) {
	if err := validNewPassword(password); err != nil {
		return models.User{}, err
	}

	hashed, err := hash.Make(ctx, password)
	if err != nil {
		return models.User{}, err
	}

	var user models.User

	err = db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := lockResetToken(ctx, token)
		if err != nil {
			return err
		}

		if _, err := db.Table("users").WhereEq("id", locked.user.ID).Update(ctx, db.Values{
			"password_hash":  hashed,
			"remember_token": nil,
		}); err != nil {
			return fmt.Errorf("complete password reset: update password: %w", err)
		}
		if _, err := db.Table("password_reset_tokens").WhereEq("id", locked.tokenID).Update(ctx, db.Values{
			"used_at": date.Now(ctx),
		}); err != nil {
			return fmt.Errorf("complete password reset: consume token: %w", err)
		}
		if err := security.RevokeUserSessions(ctx, locked.user.ID); err != nil {
			return err
		}
		if err := revokeBrowserSessions(ctx, locked.user.ID); err != nil {
			return err
		}

		user = locked.user

		return nil
	})
	if err != nil {
		return models.User{}, err
	}

	return user, nil
}

// revokeBrowserSessions deletes every database session row a user still holds,
// so a stolen session cookie cannot outlive the password reset.
func revokeBrowserSessions(ctx context.Context, userID uuid.UUID) error {
	cfg := config.From(ctx)
	if cfg.Session.Driver != "database" {
		return nil
	}

	if _, err := db.Table(cfg.Session.Table).WhereEq("user_id", userID).Delete(ctx); err != nil {
		return fmt.Errorf("complete password reset: revoke browser sessions: %w", err)
	}

	return nil
}

type lockedReset struct {
	tokenID uuid.UUID
	user    models.User
}

// lockResetToken verifies a token and locks its live row, so two redemptions of
// the same link cannot both pass. The lookup is by hash, so the plaintext token
// never reaches a query or a log line.
func lockResetToken(ctx context.Context, token string) (lockedReset, error) {
	if token == "" {
		return lockedReset{}, InvalidPasswordResetToken{}
	}

	row, err := db.SelectOne[struct {
		ID        uuid.UUID  `db:"id"`
		UserID    uuid.UUID  `db:"user_id"`
		ExpiresAt time.Time  `db:"expires_at"`
		UsedAt    *time.Time `db:"used_at"`
		ExpiredAt *time.Time `db:"expired_at"`
	}](ctx,
		"select id, user_id, expires_at, used_at, expired_at from password_reset_tokens where token_hash = ? for update",
		hashResetToken(token),
	)
	if db.IsNotFound(err) {
		return lockedReset{}, InvalidPasswordResetToken{}
	}
	if err != nil {
		return lockedReset{}, fmt.Errorf("verify password reset: %w", err)
	}

	now := date.Now(ctx)
	if row.UsedAt != nil || row.ExpiredAt != nil || !now.Before(row.ExpiresAt) {
		return lockedReset{}, InvalidPasswordResetToken{}
	}

	user, err := db.SelectOne[models.User](ctx,
		"select * from users where id = ? and role = ? and is_active",
		row.UserID, models.RoleOwner,
	)
	if db.IsNotFound(err) {
		return lockedReset{}, InvalidPasswordResetToken{}
	}
	if err != nil {
		return lockedReset{}, fmt.Errorf("verify password reset: load owner: %w", err)
	}

	return lockedReset{tokenID: row.ID, user: user}, nil
}

// validNewPassword mirrors the sign-up policy. The byte cap keeps a password
// inside bcrypt's 72-byte window, because a longer one would be silently cut.
func validNewPassword(password string) error {
	if len([]rune(password)) < passwordMinLen {
		return WeakPassword{Reason: "Kata sandi baru minimal 8 karakter."}
	}
	if len(password) > passwordMaxBytes {
		return WeakPassword{Reason: "Kata sandi baru maksimal 72 byte."}
	}

	return nil
}

// newResetToken returns a CSPRNG token and its SHA-256 hex digest, which fits
// the 64-char unique token_hash column.
func newResetToken() (string, string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate password reset token: %w", err)
	}

	token := base64.RawURLEncoding.EncodeToString(raw)

	return token, hashResetToken(token), nil
}

func hashResetToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}
