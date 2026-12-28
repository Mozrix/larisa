import { Link } from '@inertiajs/react';

import { formatDate } from '@/shared/lib/format';
import type { AdminTenant } from '@/shared/lib/types';
import { TierBadge } from './TenantBadges';

function trialDeadline(tenant: AdminTenant) {
    const limit = new Date(tenant.created_at);
    limit.setUTCDate(limit.getUTCDate() + 14);
    return formatDate(limit.getTime() < Date.parse(tenant.trial_ends_at) ? limit.toISOString() : tenant.trial_ends_at);
}

export default function FollowUpQueue({ followUps }: { followUps: AdminTenant[] }) {
    return (
        <div className="xl:col-span-4 min-w-0 bg-surface-container-lowest border border-outline-variant rounded-xl p-6 shadow-sm flex flex-col justify-between">
            <div>
                <div className="mb-5">
                    <h2 className="font-headline-sm text-headline-sm text-on-surface">Uji coba segera berakhir</h2>
                    <p className="font-body-sm text-body-sm text-on-surface-variant mt-0.5">
                        Toko dengan sisa waktu 3 hari atau kurang.
                    </p>
                </div>
                <div className="divide-y divide-outline-variant/60">
                    {followUps.map((tenant, index) => (
                        <div
                            className={`py-3.5 flex items-center justify-between gap-3 ${
                                index === 0 ? 'pt-0' : ''
                            } ${index === followUps.length - 1 ? 'pb-0' : ''}`}
                            key={tenant.id}
                        >
                            <div className="min-w-0">
                                <p className="font-title-md text-title-md text-on-surface truncate">
                                    {tenant.business_name}
                                </p>
                                <div className="flex items-center gap-1.5 mt-1 flex-wrap">
                                    <span className="font-body-sm text-body-sm text-on-surface-variant">
                                        Berakhir {trialDeadline(tenant)}
                                    </span>
                                    <TierBadge tier={tenant.subscription_tier} />
                                </div>
                            </div>
                            <Link
                                className="shrink-0 px-3.5 py-2 rounded-lg bg-primary-container text-on-primary hover:bg-primary font-label-md text-label-md transition-colors duration-150"
                                href={`/admin/tenants?q=${encodeURIComponent(tenant.business_name)}`}
                            >
                                Kelola
                            </Link>
                        </div>
                    ))}
                    {followUps.length === 0 && (
                        <p className="py-4 font-body-sm text-body-sm text-on-surface-variant">
                            Tidak ada uji coba yang berakhir dalam 3 hari.
                        </p>
                    )}
                </div>
            </div>
            <div className="pt-4 mt-4 border-t border-outline-variant/60">
                <Link
                    className="inline-flex items-center gap-1.5 font-label-md text-label-md text-secondary hover:text-on-secondary-fixed-variant transition-colors duration-150"
                    href="/admin/tenants"
                >
                    <span>Lihat semua toko</span>
                    <span className="material-symbols-outlined" style={{ fontSize: 16 }}>
                        arrow_forward
                    </span>
                </Link>
            </div>
        </div>
    );
}
