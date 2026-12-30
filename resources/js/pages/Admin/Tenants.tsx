import { useState } from 'react';

import AdminLayout from '@/app/layouts/AdminLayout';
import SubscriptionDialog from '@/components/admin/SubscriptionDialog';
import TenantFilterBar from '@/components/admin/TenantFilterBar';
import TenantTable from '@/components/admin/TenantTable';
import type { AdminTenant, AdminTenantFilters } from '@/shared/lib/types';

type Props = {
    tenants: AdminTenant[];
    filters: AdminTenantFilters;
};

export default function AdminTenants({ tenants, filters }: Props) {
    const [managed, setManaged] = useState<AdminTenant | null>(null);

    return (
        <AdminLayout active="tenants" title="Toko dan langganan" subtitle="Kelola paket dan akses setiap toko.">
            <section
                aria-label="Daftar toko"
                className="min-w-0 overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest"
            >
                <TenantFilterBar filters={filters} />
                <TenantTable tenants={tenants} onManage={setManaged} />
            </section>
            {managed !== null && (
                <SubscriptionDialog key={managed.id} tenant={managed} onClose={() => setManaged(null)} />
            )}
        </AdminLayout>
    );
}
