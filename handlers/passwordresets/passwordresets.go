// Package passwordresets carries the self-service password reset: an owner asks
// for a link by email, the link arrives through the mailer, and the owner sets
// a new password from it. Tokens live as SHA-256 digests in
// password_reset_tokens and never appear in a log line or an audit row.
package passwordresets

import (
	"errors"
	"strings"
	"time"

	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services/security"
	"app/support/clientip"
)

// forgotPasswordMessage is identical for a known and an unknown address, so the
// form cannot be used to enumerate accounts.
const forgotPasswordMessage = "Jika email terdaftar, tautan reset sudah kami kirim. Cek inbox atau folder spam, dan pastikan ejaan email sudah benar."

// ShowForgot renders the forgot-password form.
func ShowForgot(r *web.Request) *web.Response {
	return inertia.Render("Auth/ForgotPassword")
}

// SendResetLink mails a one-time reset link when the address belongs to an
// active owner, and always flashes the same generic message.
func SendResetLink(r *web.Request) *web.Response {
	form, err := r.Validate[ForgotPassword]()
	if err != nil {
		return web.Fail(err)
	}

	email := strings.ToLower(strings.TrimSpace(form.Email))
	if _, err := rate.Attempt(r, "forgot-password:"+email, rate.Per(5, 15*time.Minute)); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("email", "Terlalu banyak permintaan reset. Coba lagi dalam :seconds detik."))
		}

		return web.Fail(err)
	}

	request, err := actions.RequestPasswordReset(r, email)
	if err != nil {
		return web.Fail(err)
	}
	if request.MailErr != nil {
		r.Report(request.MailErr)
	}

	noteResetRequested(r, email, request)
	inertia.Flash(r, "status", forgotPasswordMessage)

	return web.Redirect("/forgot-password")
}

// resetTokenKey parks the reset token in the session so the browser address
// bar, Referer, and page props never carry it after the link lands.
const resetTokenKey = "password_reset_token"

// ShowReset renders the reset form for a live token. A link's query token is
// moved into the session and answered with a redirect to the clean URL, so the
// secret leaves the address bar immediately. A dead link shows an expired page
// instead, so the user learns that before typing a password.
func ShowReset(r *web.Request) *web.Response {
	if raw := r.URL.Query().Get("token"); raw != "" {
		if len(raw) <= MaxTokenLength {
			r.Session().Put(resetTokenKey, raw)
		}

		return web.Redirect("/reset-password")
	}

	token, _ := r.Session().Value[string](resetTokenKey)
	if len(token) > MaxTokenLength {
		r.Session().Forget(resetTokenKey)

		return inertia.Render("Auth/ResetPassword", inertia.Props{"valid": false})
	}

	owner, err := actions.PasswordResetTarget(r, token)
	if err != nil {
		var invalid actions.InvalidPasswordResetToken
		if errors.As(err, &invalid) {
			r.Session().Forget(resetTokenKey)

			return inertia.Render("Auth/ResetPassword", inertia.Props{"valid": false})
		}

		return web.Fail(err)
	}

	return inertia.Render("Auth/ResetPassword", inertia.Props{
		"valid":     true,
		"full_name": owner.FullName,
	})
}

// UpdateReset sets the new password from a live link, consumes the link, and
// revokes every active session the owner holds, so the reset logs the account
// out everywhere.
func UpdateReset(r *web.Request) *web.Response {
	form, err := r.Validate[ResetPassword]()
	if err != nil {
		return web.Fail(err)
	}

	token, _ := r.Session().Value[string](resetTokenKey)
	if token == "" {
		token = form.Token
	}

	owner, err := actions.CompletePasswordReset(r, token, form.Password)
	if err != nil {
		r.Session().Forget(resetTokenKey)

		var invalid actions.InvalidPasswordResetToken
		if errors.As(err, &invalid) {
			return web.Invalid("token", invalid.Error())
		}

		var weak actions.WeakPassword
		if errors.As(err, &weak) {
			return web.Invalid("password", weak.Error())
		}

		return web.Fail(err)
	}

	r.Session().Forget(resetTokenKey)
	noteResetCompleted(r, owner)
	inertia.Flash(r, "success", "Kata sandi sudah diperbarui. Silakan masuk dengan kata sandi baru.")

	return web.Redirect("/login")
}

// ForgotPassword is the forgot-password form's body.
type ForgotPassword struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *ForgotPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(150)),
	)
}

// ResetPassword is the reset form's body. The live token normally rides in the
// session the reset link parked; an explicit body token stays accepted as a
// fallback and is length-bounded before the action hashes and looks it up.
type ResetPassword struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *ResetPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Max(MaxTokenLength)),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password, rule.Confirmed),
	)
}

// noteResetRequested records that a reset link was processed for an owner. Only
// the non-sensitive mail status and ids reach the audit trail; the token never
// does.
func noteResetRequested(r *web.Request, email string, request actions.PasswordResetRequest) {
	if request.User == nil {
		return
	}

	event := security.Event{
		Type:       models.SecurityPasswordReset,
		IPAddress:  clientip.FromRequest(r),
		Path:       r.URL.Path,
		UserAgent:  userAgent(r),
		Identifier: email,
		Detail: map[string]any{
			"mail_status": request.MailStatus,
			"user_id":     request.User.ID.String(),
			"tenant_id":   request.User.TenantID.String(),
		},
	}
	if err := security.RecordEvent(r, event); err != nil {
		r.Report(err)
	}
}

// noteResetCompleted records a finished reset without the token or password;
// only who reset it and from where reach the audit trail.
func noteResetCompleted(r *web.Request, owner models.User) {
	event := security.Event{
		Type:       models.SecurityPasswordResetCompleted,
		IPAddress:  clientip.FromRequest(r),
		Path:       r.URL.Path,
		UserAgent:  userAgent(r),
		Identifier: emailOf(owner),
		Detail: map[string]any{
			"user_id":   owner.ID.String(),
			"tenant_id": owner.TenantID.String(),
		},
	}
	if err := security.RecordEvent(r, event); err != nil {
		r.Report(err)
	}
}

func emailOf(user models.User) string {
	if user.Email == nil {
		return ""
	}

	return *user.Email
}

func userAgent(r *web.Request) string {
	const maxUserAgent = 500

	agent := r.Header.Get("User-Agent")
	if len(agent) > maxUserAgent {
		return agent[:maxUserAgent]
	}

	return agent
}

// MaxTokenLength bounds a reset token before it reaches the database, so a
// megabyte path segment is refused without a query.
const MaxTokenLength = 128
