package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addBillingSettings(ctx context.Context) error {
	if _, err := db.Unprepared(ctx, `
		create table billing_settings (
			id integer primary key check (id = 1),
			pro_price integer not null check (pro_price > 0),
			premium_price integer not null check (premium_price > 0)
		);
		insert into billing_settings (id, pro_price, premium_price) values (1, 30000, 80000);
		alter table payment_intents add column subscription_plan text
			check (subscription_plan is null or (type = 'SUBSCRIPTION' and subscription_plan in ('PRO', 'PREMIUM')));
		update payment_intents
		set subscription_plan = case base_amount when 30000 then 'PRO' when 80000 then 'PREMIUM' end
		where type = 'SUBSCRIPTION' and base_amount in (30000, 80000);
	`); err != nil {
		return err
	}

	return nil
}
