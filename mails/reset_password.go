// Package mails holds the application's transactional email types and the
// SMTP transport that delivers them outside local development.
package mails

import "go.laravel.com/mail"

// ResetPassword carries the one-time link an owner uses to set a new password.
// The link is rendered into the email only; it is never stored or logged.
type ResetPassword struct {
	FullName       string
	URL            string
	ExpiresMinutes int
}

func (m ResetPassword) Build() mail.Message {
	return mail.Message{
		Subject: "Reset kata sandi Larisa",
		View:    "mails.reset-password",
		Data:    m,
	}
}
