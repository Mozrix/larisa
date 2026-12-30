import { usePage } from '@inertiajs/react';

import OwnerLayout from '@/app/layouts/OwnerLayout';
import BillingCard from '@/components/owner/BillingCard';
import type { BillingStatus, PageProps, PlanPrices, Tenant } from '@/shared/lib/types';

type Props = {
    tenant: Tenant;
    billing: BillingStatus;
    prices: PlanPrices;
};

export default function OwnerLangganan({ tenant, billing, prices }: Props) {
    const plan = usePage<PageProps>().props.auth?.plan ?? null;
    return (
        <OwnerLayout active="langganan" title="Langganan">
            <BillingCard
                trialDays={plan?.is_trial ? plan.days_left : undefined}
                billing={billing}
                prices={prices}
                expiresAt={tenant.subscription_expires_at}
                tier={tenant.subscription_tier}
            />
        </OwnerLayout>
    );
}
