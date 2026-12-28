import { usePage } from '@inertiajs/react';

import OwnerLayout from '@/app/layouts/OwnerLayout';
import BillingCard from '@/components/owner/BillingCard';
import type { BillingStatus, PageProps, Tenant } from '@/shared/lib/types';

type Props = {
    tenant: Tenant;
    billing: BillingStatus;
};

export default function OwnerLangganan({ tenant, billing }: Props) {
    const plan = usePage<PageProps>().props.auth?.plan ?? null;
    return (
        <OwnerLayout active="langganan" title="Langganan">
            <BillingCard
                trialDays={plan?.is_trial ? plan.days_left : undefined}
                billing={billing}
                expiresAt={tenant.subscription_expires_at}
                tier={tenant.subscription_tier}
            />
        </OwnerLayout>
    );
}
