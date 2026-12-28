import { useState } from 'react';
import type { FormEvent } from 'react';
import { router } from '@inertiajs/react';

import type { AdminTenantFilters } from '@/shared/lib/types';

const tierOptions = [
    { value: '', label: 'Semua paket' },
    { value: 'PRO', label: 'Pro' },
    { value: 'PREMIUM', label: 'Premium' },
];

const statusOptions = [
    { value: '', label: 'Semua status' },
    { value: 'ACTIVE', label: 'Aktif' },
    { value: 'SUSPENDED', label: 'Ditangguhkan' },
];

export default function TenantFilterBar({ filters }: { filters: AdminTenantFilters }) {
    const [q, setQ] = useState(filters.q);
    const [tier, setTier] = useState(filters.tier);
    const [status, setStatus] = useState(filters.status);

    function apply(next: AdminTenantFilters) {
        router.get(
            '/admin/tenants',
            { q: next.q, tier: next.tier, status: next.status },
            {
                preserveState: true,
                preserveScroll: true,
            },
        );
    }

    function submit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        apply({ q, tier, status });
    }

    return (
        <form
            className="flex flex-col lg:flex-row lg:flex-wrap lg:items-center gap-3 bg-surface-container-lowest p-4 rounded-xl border border-outline-variant shadow-sm"
            onSubmit={submit}
        >
            <div className="relative flex-1 lg:min-w-48">
                <span className="material-symbols-outlined absolute left-3 top-1/2 -translate-y-1/2 text-on-surface-variant text-[18px] pointer-events-none">
                    search
                </span>
                <input
                    aria-label="Cari toko atau pemilik"
                    className="w-full h-10 pl-9 pr-3 rounded-lg bg-surface-container-lowest border border-outline-variant font-body-md text-body-md text-on-surface placeholder:text-on-surface-variant focus:outline-none focus:border-primary-container focus:ring-2 focus:ring-primary-container/15"
                    placeholder="Cari toko atau pemilik…"
                    type="text"
                    value={q}
                    onChange={(event) => setQ(event.target.value)}
                />
            </div>
            <select
                aria-label="Filter paket"
                className="h-10 px-3 rounded-lg bg-surface-container-lowest border border-outline-variant font-body-md text-body-md text-on-surface focus:outline-none focus:border-primary-container"
                value={tier}
                onChange={(event) => {
                    setTier(event.target.value);
                    apply({ q, tier: event.target.value, status });
                }}
            >
                {tierOptions.map((option) => (
                    <option key={option.value} value={option.value}>
                        {option.label}
                    </option>
                ))}
            </select>
            <select
                aria-label="Filter status"
                className="h-10 px-3 rounded-lg bg-surface-container-lowest border border-outline-variant font-body-md text-body-md text-on-surface focus:outline-none focus:border-primary-container"
                value={status}
                onChange={(event) => {
                    setStatus(event.target.value);
                    apply({ q, tier, status: event.target.value });
                }}
            >
                {statusOptions.map((option) => (
                    <option key={option.value} value={option.value}>
                        {option.label}
                    </option>
                ))}
            </select>
            <button
                className="inline-flex items-center justify-center gap-1.5 px-4 py-2.5 rounded-lg bg-primary-container text-on-primary hover:bg-primary font-label-lg text-label-lg transition-colors duration-150 active:scale-[0.98]"
                type="submit"
            >
                <span className="material-symbols-outlined text-[18px]">filter_alt</span>
                <span>Cari</span>
            </button>
            {(q || tier || status || filters.q || filters.tier || filters.status) && (
                <button
                    type="button"
                    className="text-sm font-semibold text-primary-container hover:underline"
                    onClick={() => {
                        setQ('');
                        setTier('');
                        setStatus('');
                        apply({ q: '', tier: '', status: '' });
                    }}
                >
                    Hapus filter
                </button>
            )}
        </form>
    );
}
