import { formatDate } from '@/shared/lib/format';
import type { AdminTenant } from '@/shared/lib/types';
import { StatusBadge, TierBadge } from './TenantBadges';

type TenantTableProps = {
    tenants: AdminTenant[];
    onManage: (tenant: AdminTenant) => void;
};

function TenantName({ tenant }: { tenant: AdminTenant }) {
    return (
        <>
            <div className="break-words text-sm font-semibold text-on-surface">{tenant.business_name}</div>
            <div className="break-words text-sm text-on-surface-variant">
                {tenant.owner_name ?? 'Pemilik belum terdaftar'}
            </div>
        </>
    );
}

function TenantBadges({ tenant }: { tenant: AdminTenant }) {
    return (
        <div className="flex flex-wrap items-center gap-1.5">
            <TierBadge tier={tenant.subscription_tier} />
            <StatusBadge status={tenant.status} />
        </div>
    );
}

function ManageButton({ tenant, onClick }: { tenant: AdminTenant; onClick: () => void }) {
    return (
        <button
            aria-label={`Kelola ${tenant.business_name}`}
            className="rounded-lg border border-outline-variant px-3 py-2 text-sm font-semibold text-primary hover:bg-surface-container-low"
            type="button"
            onClick={onClick}
        >
            Kelola
        </button>
    );
}

export default function TenantTable({ tenants, onManage }: TenantTableProps) {
    if (tenants.length === 0) {
        return <p className="px-4 py-10 text-center text-sm text-on-surface-variant">Tidak ada toko yang cocok.</p>;
    }

    return (
        <>
            <p className="px-4 py-2 text-sm text-on-surface-variant">{tenants.length} toko</p>
            <ul className="divide-y divide-outline-variant border-t border-outline-variant md:hidden">
                {tenants.map((tenant) => (
                    <li className="grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-3 gap-y-2 p-4" key={tenant.id}>
                        <div className="min-w-0">
                            <TenantName tenant={tenant} />
                        </div>
                        <ManageButton tenant={tenant} onClick={() => onManage(tenant)} />
                        <div className="col-span-2 flex flex-wrap items-center gap-x-3 gap-y-1.5">
                            <TenantBadges tenant={tenant} />
                            <span className="text-xs text-on-surface-variant">
                                Bergabung {formatDate(tenant.created_at)}
                            </span>
                        </div>
                    </li>
                ))}
            </ul>
            <table className="hidden w-full table-fixed border-collapse text-left md:table">
                <thead className="border-y border-outline-variant bg-surface-container-low text-xs text-on-surface-variant">
                    <tr>
                        <th scope="col" className="w-[38%] px-4 py-2.5">
                            Toko dan pemilik
                        </th>
                        <th scope="col" className="px-3 py-2.5">
                            Paket dan status
                        </th>
                        <th scope="col" className="w-28 px-3 py-2.5 lg:w-36">
                            Bergabung
                        </th>
                        <th scope="col" className="w-24 px-4 py-2.5 text-right">
                            Aksi
                        </th>
                    </tr>
                </thead>
                <tbody className="divide-y divide-outline-variant/60">
                    {tenants.map((tenant) => (
                        <tr className="hover:bg-surface-container-low/60" key={tenant.id}>
                            <td className="px-4 py-3">
                                <TenantName tenant={tenant} />
                            </td>
                            <td className="px-3 py-3">
                                <TenantBadges tenant={tenant} />
                            </td>
                            <td className="px-3 py-3 text-sm tabular-nums text-on-surface-variant">
                                {formatDate(tenant.created_at)}
                            </td>
                            <td className="px-4 py-3 text-right">
                                <ManageButton tenant={tenant} onClick={() => onManage(tenant)} />
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </>
    );
}
