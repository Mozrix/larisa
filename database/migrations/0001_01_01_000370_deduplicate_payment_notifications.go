package migrations

import (
	"context"

	"go.laravel.com/db"
)

func deduplicatePaymentNotifications(ctx context.Context) error {
	if _, err := db.Exec(ctx, "alter table payment_notifications add column dedup_key text unique"); err != nil {
		return err
	}

	// Keep historical rows for reconciliation and reserve each previously seen notification.
	_, err := db.Exec(ctx, `
		with fingerprints as (
			select id, received_at, matched_intent_id,
				coalesce(tenant_id::text, 'platform') || ':' ||
				encode(sha256(convert_to(btrim(regexp_replace(raw_text, '[[:space:]]+', ' ', 'g')), 'UTF8')), 'hex') as dedup_key
			from payment_notifications
			where parsed_amount is not null
		), canonical as (
			select distinct on (dedup_key) id, dedup_key
			from fingerprints
			order by dedup_key, matched_intent_id is null, received_at, id
		)
		update payment_notifications as note
		set dedup_key = canonical.dedup_key
		from canonical where note.id = canonical.id`)

	return err
}
