package mails

import (
	"context"

	"go.laravel.com/mail"
)

// VerifyOTP carries the six-digit code that proves ownership of an account's
// email. The code is rendered into the email only; it is never stored or logged
// in plaintext.
type VerifyOTP struct {
	FullName       string
	Code           string
	ExpiresMinutes int
}

func (m VerifyOTP) Build(_ context.Context) mail.Message {
	return mail.Message{
		Subject: "Kode verifikasi Larisa",
		View:    "mails.verify-otp",
		Data:    m,
	}
}
