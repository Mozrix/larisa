// Package services holds the read models, queries, and resolved views shared by
// the JSON API handlers and the Inertia page handlers, so one business rule has
// one home. Multi-step writes live in package actions.
package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	// OTPLoginEnabled turns the email OTP challenge on for sign-in too, not just
	// for a new account's first verification.
	OTPLoginEnabled bool
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		OTPLoginEnabled: env.Bool("OTP_LOGIN_ENABLED", false),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
