package guard

import "go.laravel.com/web"

// contentSecurityPolicy pins scripts to same-origin, so a stray injected
// snippet cannot load or run cross-origin code. Styles and fonts allow the
// Google Fonts host the shell loads from; images allow inline data URIs and
// https catalog images.
const contentSecurityPolicy = "default-src 'self'; " +
	"script-src 'self'; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
	"font-src 'self' https://fonts.gstatic.com; " +
	"img-src 'self' data: https:; " +
	"connect-src 'self'; " +
	"frame-ancestors 'self'"

// SecurityHeaders adds the response hardening headers the framework does not
// set on its own. It wraps every surface, so HTML pages, JSON answers, and
// error pages carry the same policy.
type SecurityHeaders struct{}

func (SecurityHeaders) Handle(r *web.Request, next web.Next) *web.Response {
	return next(r).
		WithHeader("Content-Security-Policy", contentSecurityPolicy).
		WithHeader("Referrer-Policy", "strict-origin-when-cross-origin")
}
