package bootstrap

import (
	"net/netip"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/handlers/authn"
	"app/jobs"
	"app/listeners"
	"app/mails"
	"app/middleware/guard"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/support/clientip"
)

func Options() laravel.Options {
	// TRUSTED_PROXIES lists the reverse proxies—the Docker bridge gateway, a
	// Caddy or Nginx in front of the app—whose X-Forwarded-For and X-Real-IP
	// headers describe the visitor. Empty trusts nobody, so the peer address is
	// used and a forged header is ignored.
	var trustedProxies []netip.Prefix

	return laravel.Options{
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Users: []laravel.UserProvider{laravel.Users[models.User](models.Users{})},
		Configure: func(cfg *config.Config, env *config.Env) {
			trustedProxies = env.Value("TRUSTED_PROXIES", []netip.Prefix(nil), func(raw string) ([]netip.Prefix, error) {
				return clientip.ParseTrustedProxies(strings.Split(raw, ","))
			})
			clientip.SetTrusted(trustedProxies)

			// Browser sessions carry the Larisa brand so the reset flow can revoke
			// the same cookie every surface uses.
			cfg.Session.Cookie = env.String("SESSION_COOKIE", "larisa_session")

			// The log mailer writes full message bodies at debug level, so a
			// password reset link or an OTP code must never reach it outside
			// local development.
			if cfg.App.Env != config.Local && cfg.Mail.Mailer == "log" {
				cfg.Mail.Mailer = "smtp"
			}
		},
		Register: func(app *laravel.Registrar) error {
			app.Mailer("smtp", mails.SMTP{
				Host:     app.Env().String("SMTP_HOST", ""),
				Port:     app.Env().Int("SMTP_PORT", 587),
				Username: app.Env().String("SMTP_USERNAME", ""),
				Password: app.Env().String("SMTP_PASSWORD", ""),
			})

			return nil
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// Trusting the same proxies in Laravel keeps the forwarded headers
			// on the request instead of stripping them before our code reads
			// them, and makes the rate limiter bucket per visitor rather than
			// per gateway.
			if len(trustedProxies) > 0 {
				m.TrustedProxies = proxyCIDRs(trustedProxies)
			}
			// Only the visitor's address and scheme come from a trusted proxy;
			// every other forwarded header, X-Forwarded-Host included, is
			// stripped so a proxy cannot rewrite the host.
			m.TrustedHeaders = []string{"X-Forwarded-For", "X-Forwarded-Proto"}

			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
			m.API.Append(middleware.ThrottlePerMinute(300).WithBucket("api"))

			// Production hardening: a compact access log on stdout and the
			// SQL-injection tripwire. Both are cheap and neither changes a
			// response, so they run on every surface.
			if cfg.App.Env == config.Production {
				m.Global.Append(guard.AccessLog{})
			}
			m.Global.Append(guard.SQLIProbe{})
			m.Global.Append(guard.SecurityHeaders{})
		},
		Views: resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

// proxyCIDRs turns the parsed proxy prefixes back into the CIDR strings
// Laravel's proxy trust list takes.
func proxyCIDRs(prefixes []netip.Prefix) []string {
	cidrs := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		cidrs = append(cidrs, prefix.String())
	}

	return cidrs
}

func share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}

	user := models.CurrentUser(r)
	if user == nil {
		return props, nil
	}

	tenant := authTenant(r, user)
	if tenant == nil {
		return props, nil
	}

	account := services.AccountFor(r, user, tenant)
	props["auth.user"] = account.User
	props["auth.tenant"] = account.Tenant
	props["auth.plan"] = account.Plan

	return props, nil
}

// authTenant prefers the tenant a route middleware already resolved and falls
// back to the signed-in user's tenant, so shared props work on public pages too.
func authTenant(r *web.Request, user *models.User) *models.Tenant {
	if tenant := authn.CurrentTenant(r); tenant != nil {
		return tenant
	}

	tenant, err := model.Find[models.Tenant](r, user.TenantID)
	if err != nil {
		r.Report(err)

		return nil
	}

	return &tenant
}
