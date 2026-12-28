package mails

import (
	"context"
	"fmt"
	"net"
	"net/smtp"
	"strconv"

	"go.laravel.com/mail"
)

// SMTP delivers mail through an SMTP relay. The framework ships Resend, SES,
// and the local log mailer; this transport covers self-hosted SMTP without
// pulling in another dependency.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
}

func (s SMTP) Send(ctx context.Context, email *mail.Email) error {
	if s.Host == "" {
		return fmt.Errorf("smtp: SMTP_HOST is not configured")
	}

	raw, err := email.MIME(ctx)
	if err != nil {
		return fmt.Errorf("smtp: render message: %w", err)
	}

	recipients := make([]string, 0, len(email.To)+len(email.CC)+len(email.BCC))
	for _, address := range append(append(email.To, email.CC...), email.BCC...) {
		recipients = append(recipients, address.Email)
	}

	var auth smtp.Auth
	if s.Username != "" {
		auth = smtp.PlainAuth("", s.Username, s.Password, s.Host)
	}

	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	if err := smtp.SendMail(addr, auth, email.From.Email, recipients, raw); err != nil {
		return fmt.Errorf("smtp: send message: %w", err)
	}

	return nil
}
