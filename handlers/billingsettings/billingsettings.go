package billingsettings

import (
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
)

type updateForm struct {
	ProPrice      int64   `json:"pro_price"`
	PremiumPrice  int64   `json:"premium_price"`
	QRISRawString *string `json:"qris_raw_string"`
}

func (f *updateForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ProPrice, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.PremiumPrice, rule.Required, rule.Min(1), rule.Max(999_999_999)),
		rule.Field(&f.QRISRawString, rule.Max(2000)),
	)
}

func Edit(r *web.Request) *web.Response {
	prices, err := actions.ReadPlanPrices(r)
	if err != nil {
		return web.Fail(err)
	}
	qris, err := actions.ReadBillingQRIS(r)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}

	return inertia.Render("Admin/BillingSettings", inertia.Props{
		"prices":   prices,
		"qris":     qris.QRISRawString,
		"merchant": qris.MerchantName,
	})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Validate[updateForm]()
	if err != nil {
		return web.Fail(err)
	}
	listenerToken, err := actions.SaveBillingSettings(r, actions.PlanPrices{
		ProPrice: form.ProPrice, PremiumPrice: form.PremiumPrice,
	}, form.QRISRawString)
	if errors.Is(err, actions.ErrInvalidQRIS) {
		return web.Invalid("qris_raw_string", err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}
	if listenerToken != "" {
		inertia.Flash(r, "listener_token", listenerToken)
	}
	inertia.Flash(r, "success", "Pengaturan tagihan disimpan.")

	return web.Redirect("/admin/billing")
}
