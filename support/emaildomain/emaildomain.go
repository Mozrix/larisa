// Package emaildomain refuses reserved documentation and test domains before
// real mail is dialed, so a doomed address never bounces through a live SMTP
// relay.
package emaildomain

import (
	"context"
	"strings"

	"go.laravel.com/config"
)

// reservedDomains are the RFC 2606 documentation domains that never accept mail.
var reservedDomains = map[string]bool{
	"example.com": true,
	"example.org": true,
	"example.net": true,
}

// reservedSuffixes are the special-use names reserved for tests and local use.
var reservedSuffixes = []string{".test", ".invalid", ".localhost", ".local"}

// IsReserved reports whether email's domain is reserved for documentation or
// tests, so any delivery attempt would bounce.
func IsReserved(email string) bool {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return false
	}

	domain := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(email[at+1:])), ".")
	if reservedDomains[domain] {
		return true
	}
	for _, suffix := range reservedSuffixes {
		if strings.HasSuffix(domain, suffix) {
			return true
		}
	}

	return false
}

// Blocked reports whether email must not reach the mailer. The guard only
// applies once mail is real—an SMTP mailer or production—so local logs and
// test fixtures keep working with reserved domains.
func Blocked(ctx context.Context, email string) bool {
	cfg := config.From(ctx)
	if cfg.Mail.Mailer != "smtp" && cfg.App.Env != config.Production {
		return false
	}

	return IsReserved(email)
}
