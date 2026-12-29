package tests

import (
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":              "testing",
			"APP_DEBUG":            "true",
			"BCRYPT_ROUNDS":        "4",
			"BROADCAST_CONNECTION": "discard",
			"CACHE_STORE":          "memory",
			"FEATURE_STORE":        "memory",
			"INERTIA_SSR":          "false",
			"MAIL_MAILER":          "log",
			"OTEL_SDK_DISABLED":    "true",
			"QUEUE_CONNECTION":     "sync",
			"SEARCH_ENGINE":        "database",
			"SESSION_DRIVER":       "memory",
			"SMS_SENDER":           "log",
			"WORKFLOW_STORE":       "memory",
		}),
		laraveltest.RefreshDatabase,
	}, with...)

	options := bootstrap.Options()
	configure := options.Configure
	options.Configure = func(cfg *config.Config, env *config.Env) {
		configure(cfg, env)
		// The application swaps the log mailer for SMTP outside local envs so
		// message bodies never reach logs. Tests keep the log mailer: fakes
		// replace it when a test asserts mail, and the rest must not hit a
		// real SMTP server.
		cfg.Mail.Mailer = "log"
	}

	return laraveltest.New(t, options, with...)
}
