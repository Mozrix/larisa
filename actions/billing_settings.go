package actions

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/numeric"

	"app/models"
	"app/support/qris"
)

type PlanPrices struct {
	ProPrice     int64 `json:"pro_price"`
	PremiumPrice int64 `json:"premium_price"`
}

func (p PlanPrices) priceFor(plan models.SubscriptionTier) (numeric.Decimal, error) {
	switch plan {
	case models.TierPro:
		return numeric.FromInt(p.ProPrice), nil
	case models.TierPremium:
		return numeric.FromInt(p.PremiumPrice), nil
	default:
		return numeric.Decimal{}, ErrPlanNotBillable
	}
}

func ReadPlanPrices(ctx context.Context) (PlanPrices, error) {
	return db.SelectOne[PlanPrices](ctx, "select pro_price, premium_price from billing_settings where id = 1")
}

func ReadBillingQRIS(ctx context.Context) (models.TenantPaymentConfig, error) {
	return db.SelectOne[models.TenantPaymentConfig](ctx,
		"select * from tenant_payment_configs where tenant_id is null order by id limit 1")
}

func SaveBillingSettings(ctx context.Context, prices PlanPrices, newQRIS *string) (string, error) {
	var payload, merchant, listenerToken string
	if newQRIS != nil {
		payload = strings.TrimSpace(*newQRIS)
		var err error
		merchant, err = qris.Validate(payload)
		if err != nil {
			return "", paymentConfigError{reason: qrisReason(err)}
		}
		if _, err := qris.Dynamic(payload, numeric.FromInt(1)); err != nil {
			return "", paymentConfigError{reason: qrisReason(err)}
		}
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		// Updating the singleton first also serializes QRIS changes with invoice creation.
		if _, err := db.Exec(ctx, "update billing_settings set pro_price = ?, premium_price = ? where id = 1",
			prices.ProPrice, prices.PremiumPrice,
		); err != nil {
			return fmt.Errorf("billing: save prices: %w", err)
		}
		if newQRIS == nil {
			return nil
		}

		config, err := ReadBillingQRIS(ctx)
		existing := err == nil
		if err != nil && !db.IsNotFound(err) {
			return err
		}

		if !config.HasListener() {
			raw, hash, err := mintListenerToken()
			if err != nil {
				return err
			}
			config.ListenerTokenHash = &hash
			listenerToken = raw
		}

		now := date.Now(ctx)
		if existing {
			_, err := db.Exec(ctx, `update tenant_payment_configs
				set qris_raw_string = ?, merchant_name = ?, listener_token_hash = ?, updated_at = ?
				where id = ?`, payload, optionalString(merchant), config.ListenerTokenHash, now, config.ID)
			return err
		}
		config.QRISRawString = payload
		config.MerchantName = optionalString(merchant)
		config.CreatedAt = now
		config.UpdatedAt = now
		return model.Create(ctx, &config)
	})
	if err != nil {
		return "", err
	}

	return listenerToken, nil
}
