package guard

import (
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/web"

	"app/models"
	"app/services/security"
	"app/support/clientip"
)

// NoteRateLimited records a 429 in the security trail. It sits in front of a
// throttled route, so a client that keeps hammering it leaves one audit row per
// minute at most: RecordEvent's flood cap absorbs the rest, which is what keeps
// a burst from turning into a PostgreSQL write storm.
//
// Wrap a throttle with it:
//
//	route.Post("/login", authn.Login).
//		Middleware(guard.NoteRateLimited{}, middleware.ThrottlePerMinute(10))
type NoteRateLimited struct{}

func (NoteRateLimited) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res.Status != http.StatusTooManyRequests {
		return res
	}

	if err := security.RecordEvent(r, security.Event{
		Type:      models.SecurityRateLimited,
		IPAddress: clientip.FromRequest(r),
		Path:      r.URL.Path,
		UserAgent: userAgent(r),
	}); err != nil {
		r.Report(err)
	}

	return res
}

// userAgent reads the caller's UA for the audit trail, capped so a hostile
// header cannot bloat a row.
func userAgent(r *web.Request) string {
	const maxUserAgent = 500
	return sanitizeAuditField(r.Header.Get("User-Agent"), maxUserAgent)
}

// sanitizeAuditField cleans control characters rejected by PostgreSQL TEXT or
// usable for log spoofing and stops on a valid UTF-8 rune boundary within maxBytes.
func sanitizeAuditField(s string, maxBytes int) string {
	if maxBytes <= 0 || s == "" {
		return ""
	}

	initialCap := len(s)
	if initialCap > maxBytes {
		initialCap = maxBytes
	}

	var b strings.Builder
	b.Grow(initialCap)

	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size

		// Drop invalid single-byte sequences while keeping valid U+FFFD (3 bytes).
		if r == utf8.RuneError && size == 1 {
			continue
		}
		if r == '\r' || r == '\n' || r == '\t' {
			r = ' '
		} else if unicode.IsControl(r) {
			continue
		}

		outLen := utf8.RuneLen(r)
		if outLen < 0 || b.Len()+outLen > maxBytes {
			break
		}
		b.WriteRune(r)
	}

	return b.String()
}
