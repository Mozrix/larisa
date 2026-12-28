import { router } from '@inertiajs/react';
import { useState } from 'react';
import AdminLayout from '@/app/layouts/AdminLayout';
import SessionTable from '@/components/admin/SessionTable';
import type { AdminSession, AdminSessionFilters } from '@/shared/lib/types';

type Props = {
    sessions: AdminSession[];
    filters: AdminSessionFilters;
};

export default function AdminSessions({ sessions, filters }: Props) {
    const [q, setQ] = useState(filters.q);
    const [role, setRole] = useState(filters.role);
    function apply(query: string, selectedRole: string) {
        router.get(
            '/admin/sessions',
            { q: query, role: selectedRole, active: filters.active },
            { preserveState: true, preserveScroll: true, replace: true },
        );
    }
    return (
        <AdminLayout
            active="sessions"
            title="Sesi pengguna"
            subtitle={
                filters.active === 'all'
                    ? 'Termasuk sesi yang sudah berakhir.'
                    : 'Pantau perangkat yang masih terhubung.'
            }
        >
            <form
                className="flex flex-col lg:flex-row gap-3 rounded-xl bg-white p-4 border border-outline-variant shadow-sm"
                onSubmit={(event) => {
                    event.preventDefault();
                    apply(q, role);
                }}
            >
                <label className="relative min-w-0 flex-1">
                    <span className="material-symbols-outlined absolute left-3 top-1/2 -translate-y-1/2 text-on-surface-variant">
                        search
                    </span>
                    <input
                        type="search"
                        className="text-sm border border-outline-variant rounded-lg pl-10 pr-3 w-full"
                        aria-label="Cari sesi"
                        placeholder="Cari nama, email, toko, atau IP"
                        value={q}
                        onChange={(event) => setQ(event.target.value)}
                    />
                </label>
                <select
                    aria-label="Filter peran"
                    className="rounded-lg px-3 border border-outline-variant text-sm"
                    value={role}
                    onChange={(event) => {
                        setRole(event.target.value);
                        apply(q, event.target.value);
                    }}
                >
                    <option value="">Semua peran</option>
                    <option value="OWNER">Pemilik</option>
                    <option value="CASHIER">Kasir</option>
                    <option value="SUPER_ADMIN">Super Admin</option>
                </select>
                <button
                    type="submit"
                    className="inline-flex items-center justify-center gap-2 bg-primary-container hover:bg-primary text-on-primary rounded-lg text-sm font-semibold px-4"
                >
                    <span className="material-symbols-outlined">filter_alt</span>Cari
                </button>
                {(q || role || filters.q || filters.role) && (
                    <button
                        type="button"
                        className="text-sm font-semibold text-primary-container hover:underline"
                        onClick={() => {
                            setQ('');
                            setRole('');
                            apply('', '');
                        }}
                    >
                        Hapus filter
                    </button>
                )}
            </form>
            <SessionTable sessions={sessions} />
        </AdminLayout>
    );
}
