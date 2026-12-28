package authn

import (
	"errors"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services/security"
	"app/support/clientip"
)

const (
	pendingOTPUserKey    = "otp_pending_user"
	pendingOTPPurposeKey = "otp_pending_purpose"
)

// VerifyOTPForm is the six-digit code the visitor types on the verify page.
type VerifyOTPForm struct {
	Code string `json:"code"`
}

func (f *VerifyOTPForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required, rule.Regex(`^\d{6}$`)),
	)
}

// ShowVerifyOTP renders the six-digit code form for the pending account. A
// visitor without a pending challenge is sent back to the login page.
func ShowVerifyOTP(r *web.Request) *web.Response {
	userID, purpose, ok := pendingOTP(r)
	if !ok {
		return web.Redirect("/login")
	}

	user, err := model.Find[models.User](r, userID)
	if db.IsNotFound(err) {
		forgetPendingOTP(r)

		return web.Redirect("/login")
	}
	if err != nil {
		return web.Fail(err)
	}
	if purpose == actions.OTPPurposeRegister && user.EmailVerifiedAt != nil {
		forgetPendingOTP(r)

		return web.Redirect(homePath(&user))
	}

	cooldown, err := actions.OTPResendCooldownSeconds(r, user.ID, purpose)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Auth/VerifyOtp", inertia.Props{
		"email":           emailOf(user),
		"purpose":         purpose,
		"resend_cooldown": cooldown,
	})
}

// StoreVerifyOTP redeems the code: it consumes the OTP, stamps email_verified_at
// in UTC, and only then opens the full browser session.
func StoreVerifyOTP(r *web.Request) *web.Response {
	form, err := r.Validate[VerifyOTPForm]()
	if err != nil {
		return web.Fail(err)
	}

	userID, purpose, ok := pendingOTP(r)
	if !ok {
		return web.Redirect("/login")
	}

	user, err := model.Find[models.User](r, userID)
	if db.IsNotFound(err) {
		forgetPendingOTP(r)

		return web.Redirect("/login")
	}
	if err != nil {
		return web.Fail(err)
	}

	verified, err := actions.ConfirmOTP(r, userID, purpose, form.Code)
	if err != nil {
		var invalid actions.OTPInvalid
		if errors.As(err, &invalid) {
			noteOTPEvent(r, models.SecurityOTPFailed, emailOf(user), map[string]any{
				"purpose": purpose,
				"reason":  "invalid",
			})

			return web.Invalid("code", invalid.Error())
		}

		var locked actions.OTPLocked
		if errors.As(err, &locked) {
			noteOTPEvent(r, models.SecurityOTPLockout, emailOf(user), map[string]any{
				"purpose":     purpose,
				"retry_after": locked.RetryAfter,
			})

			return web.Fail(err)
		}

		return web.Fail(err)
	}

	forgetPendingOTP(r)

	tenant, err := model.Find[models.Tenant](r, verified.TenantID)
	if err != nil {
		return web.Fail(err)
	}
	if suspended(&tenant, &verified) {
		return web.Invalid("email", suspendedMessage)
	}

	if err := auth.Login(r, &verified, false); err != nil {
		return web.Fail(err)
	}
	openWebSession(r, &verified, &tenant)

	inertia.Flash(r, "success", "Email terverifikasi. Selamat datang di Larisa.")

	return web.Redirect(homePath(&verified))
}

// ResendOTP issues a fresh code for the pending challenge. The 60-second
// cooldown and any lockout answer 429 with Retry-After.
func ResendOTP(r *web.Request) *web.Response {
	userID, purpose, ok := pendingOTP(r)
	if !ok {
		return web.Redirect("/login")
	}

	user, err := model.Find[models.User](r, userID)
	if db.IsNotFound(err) {
		forgetPendingOTP(r)

		return web.Redirect("/login")
	}
	if err != nil {
		return web.Fail(err)
	}

	return startOTPChallenge(r, &user, purpose)
}

// otpOutcome reports what issuing a code did, so the web and JSON sign-in
// paths can answer a cooldown without sending a duplicate email.
type otpOutcome int

const (
	otpSent otpOutcome = iota
	otpRecentlySent
	otpMailFailed
)

// otpChallengeResult carries the outcome and, for a reused code, the cooldown
// the strict resend path answers with.
type otpChallengeResult struct {
	outcome  otpOutcome
	cooldown actions.OTPCooldown
}

// startOTPChallenge mails a fresh code, parks the account in the session as
// pending, and sends the browser to the verify page. A resend inside the
// cooldown answers 429 with Retry-After, because the visitor asked for a new
// message.
func startOTPChallenge(r *web.Request, user *models.User, purpose string) *web.Response {
	result, guard := issueOTPChallenge(r, user, purpose)
	if guard != nil {
		return guard
	}
	if result.outcome == otpRecentlySent {
		return web.Fail(result.cooldown)
	}

	rememberPendingOTP(r, user.ID, purpose)
	flashOTPOutcome(r, result.outcome)

	return web.Redirect("/verify-otp")
}

// startSignInChallenge parks the account for verification after a password
// sign-in. A code issued moments ago is reused instead of answering the
// cooldown as an error, so the visitor lands on the verify page either way.
func startSignInChallenge(r *web.Request, user *models.User, purpose string) *web.Response {
	result, guard := issueOTPChallenge(r, user, purpose)
	if guard != nil {
		return guard
	}

	rememberPendingOTP(r, user.ID, purpose)
	flashOTPOutcome(r, result.outcome)

	return web.Redirect("/verify-otp")
}

// flashOTPOutcome tells the visitor on the verify page what the challenge did.
func flashOTPOutcome(r *web.Request, outcome otpOutcome) {
	switch outcome {
	case otpMailFailed:
		inertia.Flash(r, "error", "Gagal mengirim kode OTP. Silakan kirim ulang.")
	case otpRecentlySent:
		inertia.Flash(r, "status", "Kode OTP 6 digit sudah dikirim ke email Anda. Periksa kotak masuk atau kirim ulang.")
	default:
		inertia.Flash(r, "status", "Kode OTP 6 digit sudah dikirim ke email Anda.")
	}
}

// issueOTPChallenge mails a fresh code and records the audit trail, shared by
// the web challenge, the JSON auth endpoints, and the resend. A cooldown is
// reported as a reused code rather than an error; a mail failure is reported
// and returned so the caller decides how to surface it.
func issueOTPChallenge(r *web.Request, user *models.User, purpose string) (otpChallengeResult, *web.Response) {
	issue, err := actions.IssueOTP(r, *user, purpose)
	if err != nil {
		var cooldown actions.OTPCooldown
		if errors.As(err, &cooldown) {
			noteOTPEvent(r, models.SecurityOTPFailed, emailOf(*user), map[string]any{
				"purpose":     purpose,
				"reason":      "cooldown",
				"retry_after": cooldown.RetryAfter,
			})

			return otpChallengeResult{outcome: otpRecentlySent, cooldown: cooldown}, nil
		}

		var locked actions.OTPLocked
		if errors.As(err, &locked) {
			noteOTPEvent(r, models.SecurityOTPLockout, emailOf(*user), map[string]any{
				"purpose":     purpose,
				"retry_after": locked.RetryAfter,
			})

			return otpChallengeResult{}, web.Fail(err)
		}

		return otpChallengeResult{}, web.Fail(err)
	}

	detail := map[string]any{
		"purpose":   purpose,
		"user_id":   user.ID.String(),
		"tenant_id": user.TenantID.String(),
	}
	if issue.MailErr != nil {
		r.Report(issue.MailErr)
		detail["mail_status"] = "failed"
		noteOTPEvent(r, models.SecurityOTPFailed, emailOf(*user), detail)

		return otpChallengeResult{outcome: otpMailFailed}, nil
	}

	detail["mail_status"] = "sent"
	noteOTPEvent(r, models.SecurityOTPSent, emailOf(*user), detail)

	return otpChallengeResult{outcome: otpSent}, nil
}

// rememberPendingOTP parks the account in the session until its code is
// accepted, so the verify page knows who is waiting without a full sign-in.
func rememberPendingOTP(r *web.Request, userID uuid.UUID, purpose string) {
	r.Session().Put(pendingOTPUserKey, userID.String())
	r.Session().Put(pendingOTPPurposeKey, purpose)
}

func pendingOTP(r *web.Request) (uuid.UUID, string, bool) {
	raw, ok := r.Session().Value[string](pendingOTPUserKey)
	if !ok {
		return uuid.Nil(), "", false
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil(), "", false
	}
	purpose, ok := r.Session().Value[string](pendingOTPPurposeKey)
	if !ok || purpose == "" {
		return uuid.Nil(), "", false
	}

	return id, purpose, true
}

func forgetPendingOTP(r *web.Request) {
	r.Session().Forget(pendingOTPUserKey, pendingOTPPurposeKey)
}

func noteOTPEvent(r *web.Request, eventType models.SecurityEventType, email string, detail map[string]any) {
	reportEvent(r, security.Event{
		Type:       eventType,
		IPAddress:  clientip.FromRequest(r),
		Identifier: email,
		Path:       r.URL.Path,
		UserAgent:  userAgent(r),
		Detail:     detail,
	})
}

func emailOf(user models.User) string {
	if user.Email == nil {
		return ""
	}

	return *user.Email
}
