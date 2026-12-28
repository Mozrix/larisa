import { formatRupiah } from '@/shared/lib/format';
import type { AdminDashboard } from '@/shared/lib/types';

export default function AdminKpiCards({ dashboard }: { dashboard: AdminDashboard }) {
    const paidTenants = dashboard.tier_counts.pro + dashboard.tier_counts.premium - dashboard.trial_tenants;

    return (
        <section aria-label="Ringkasan Metrik Utama" className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-5">
            <div className="bg-primary text-on-primary rounded-xl p-5 shadow-sm flex flex-col justify-between">
                <div className="flex items-start justify-between gap-2 mb-3">
                    <p className="font-label-md text-label-md text-primary-fixed">Estimasi pendapatan bulanan</p>
                    <span className="material-symbols-outlined text-primary-fixed-dim">payments</span>
                </div>
                <div>
                    <p className="font-headline-lg text-headline-lg break-words tabular-nums tracking-tight mb-3">
                        {formatRupiah(dashboard.mrr)}
                    </p>
                    <span className="inline-flex items-center gap-1 px-2 py-1 rounded-lg bg-primary-fixed text-on-primary-fixed font-label-md text-label-md">
                        <span className="material-symbols-outlined" style={{ fontSize: 16 }}>
                            verified
                        </span>
                        <span>{paidTenants} toko di luar masa uji coba</span>
                    </span>
                </div>
            </div>
            <div className="bg-surface-container-lowest border border-outline-variant rounded-xl p-5 shadow-sm flex flex-col justify-between">
                <div className="flex items-start justify-between gap-2 mb-3">
                    <p className="font-label-md text-label-md text-on-surface-variant">Toko aktif</p>
                    <span className="material-symbols-outlined text-on-surface-variant">storefront</span>
                </div>
                <div>
                    <p className="font-headline-lg text-headline-lg break-words tabular-nums text-on-surface mb-3">
                        {dashboard.active_tenants}
                    </p>
                    <p className="font-body-sm text-body-sm text-on-surface-variant">
                        {dashboard.tier_counts.pro} Pro • {dashboard.tier_counts.premium} Premium
                    </p>
                </div>
            </div>
            <div className="bg-surface-container-lowest border border-outline-variant rounded-xl p-5 shadow-sm flex flex-col justify-between">
                <div className="flex items-start justify-between gap-2 mb-3">
                    <p className="font-label-md text-label-md text-on-surface-variant">Masa uji coba</p>
                    <span className="material-symbols-outlined text-secondary">hourglass_top</span>
                </div>
                <div>
                    <p className="font-headline-lg text-headline-lg break-words tabular-nums text-on-surface mb-3">
                        {dashboard.trial_tenants}
                    </p>
                    <p className="font-label-md text-label-md text-secondary">
                        {dashboard.trial_ending_soon} berakhir dalam 3 hari
                    </p>
                </div>
            </div>
            <div className="bg-surface-container-lowest border border-outline-variant rounded-xl p-5 shadow-sm flex flex-col justify-between">
                <div className="flex items-start justify-between gap-2 mb-3">
                    <p className="font-label-md text-label-md text-on-surface-variant">Toko ditangguhkan</p>
                    <span className="material-symbols-outlined text-on-surface-variant">pending_actions</span>
                </div>
                <div>
                    <p className="font-headline-lg text-headline-lg break-words tabular-nums text-on-surface mb-3">
                        {dashboard.suspended_tenants}
                    </p>
                    <span
                        className={`inline-flex items-center gap-1 px-2 py-1 rounded-lg font-label-md text-label-md ${
                            dashboard.suspended_tenants > 0
                                ? 'bg-tertiary-fixed text-on-tertiary-fixed'
                                : 'bg-primary-fixed text-on-primary-fixed'
                        }`}
                    >
                        <span className="material-symbols-outlined" style={{ fontSize: 16 }}>
                            {dashboard.suspended_tenants > 0 ? 'priority_high' : 'check_circle'}
                        </span>
                        <span>{dashboard.suspended_tenants > 0 ? 'Perlu ditinjau' : 'Tidak ada penangguhan'}</span>
                    </span>
                </div>
            </div>
        </section>
    );
}
