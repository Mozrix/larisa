import Dialog from '@/shared/components/ui/Dialog';
import { useState } from 'react';
import { router } from '@inertiajs/react';

import { formatDateTime } from '@/shared/lib/format';
import type { AdminSession } from '@/shared/lib/types';

type SessionTableProps = {
    sessions: AdminSession[];
};

const roleLabels: Record<AdminSession['role'], string> = {
    SUPER_ADMIN: 'Super Admin',
    OWNER: 'Pemilik',
    CASHIER: 'Kasir',
};

export default function SessionTable({ sessions }: SessionTableProps) {
    const [revoking, setRevoking] = useState<string | null>(null);
    const [selected, setSelected] = useState<AdminSession | null>(null);

    function forceLogout(session: AdminSession) {
        setRevoking(session.id);
        router.post(
            `/admin/sessions/${session.id}/revoke`,
            {},
            {
                preserveScroll: true,
                onSuccess: () => setSelected(null),
                onFinish: () => setRevoking(null),
            },
        );
    }

    return (
        <section className="bg-surface-container-lowest border border-outline-variant rounded-xl shadow-sm overflow-hidden">
            <div className="px-6 py-4 border-b border-outline-variant flex flex-wrap items-center justify-between gap-3">
                <h2 className="font-title-md text-title-md text-on-surface">Daftar sesi</h2>
                <span className="font-label-md text-label-md text-on-surface-variant">{sessions.length} sesi</span>
            </div>
            <div className="overflow-x-auto">
                <table className="w-full text-left border-collapse">
                    <thead>
                        <tr className="bg-surface-container-low border-b border-outline-variant">
                            {['Pengguna', 'Toko', 'Peran', 'IP', 'Terakhir aktif'].map((heading) => (
                                <th
                                    className="py-3 px-6 font-label-sm text-label-sm text-on-surface-variant font-semibold"
                                    key={heading}
                                >
                                    {heading}
                                </th>
                            ))}
                            <th className="py-3 px-6 font-label-sm text-label-sm text-on-surface-variant font-semibold text-right">
                                Aksi
                            </th>
                        </tr>
                    </thead>
                    <tbody className="divide-y divide-outline-variant/60">
                        {sessions.length === 0 ? (
                            <tr>
                                <td
                                    className="py-10 px-6 text-center font-body-sm text-body-sm text-on-surface-variant"
                                    colSpan={6}
                                >
                                    Tidak ada sesi yang cocok.
                                </td>
                            </tr>
                        ) : (
                            sessions.map((session) => (
                                <SessionRow
                                    key={session.id}
                                    revoking={revoking === session.id}
                                    session={session}
                                    onRevoke={() => setSelected(session)}
                                />
                            ))
                        )}
                    </tbody>
                </table>
            </div>
            {selected && (
                <Dialog
                    title="Akhiri sesi ini?"
                    icon="logout"
                    onClose={() => {
                        if (!revoking) setSelected(null);
                    }}
                >
                    <div className="mt-4 space-y-4 text-sm">
                        <p>Pengguna harus masuk lagi di perangkat ini. Sesi lain tetap aktif.</p>
                        <div className="rounded-lg bg-surface-container-low p-4 break-words">
                            <p className="font-semibold">
                                {selected.user_name ?? selected.user_email ?? 'Pengguna terhapus'}
                            </p>
                            <p>
                                {selected.tenant_name} {selected.ip_address}
                            </p>
                            <p>Terakhir aktif {formatDateTime(selected.last_active_at)}</p>
                            <p className="mt-2 text-xs text-on-surface-variant break-all">
                                {selected.user_agent || 'Perangkat tidak diketahui'}
                            </p>
                        </div>
                        <div className="flex justify-end gap-2">
                            <button
                                type="button"
                                disabled={!!revoking}
                                onClick={() => setSelected(null)}
                                className="rounded-lg border border-outline-variant px-4 py-2"
                            >
                                Batal
                            </button>
                            <button
                                type="button"
                                disabled={!!revoking}
                                onClick={() => forceLogout(selected)}
                                className="rounded-lg bg-error px-4 py-2 text-white font-semibold disabled:opacity-60"
                            >
                                {revoking ? 'Mengakhiri…' : 'Akhiri sesi'}
                            </button>
                        </div>
                    </div>
                </Dialog>
            )}
        </section>
    );
}

type SessionRowProps = {
    session: AdminSession;
    revoking: boolean;
    onRevoke: () => void;
};

function SessionRow({ session, revoking, onRevoke }: SessionRowProps) {
    return (
        <tr className="hover:bg-surface-container-low/60 transition-colors">
            <td className="py-4 px-6">
                <div className="font-body-md text-body-md font-medium text-on-surface">
                    {session.user_name ?? 'Pengguna terhapus'}
                </div>
                <div className="font-label-sm text-label-sm text-on-surface-variant">{session.user_email ?? '—'}</div>
            </td>
            <td className="py-4 px-6 font-body-sm text-body-sm text-on-surface-variant">
                {session.tenant_name ?? '—'}
            </td>
            <td className="py-4 px-6 font-body-sm text-body-sm text-on-surface-variant">
                {roleLabels[session.role] ?? session.role}
            </td>
            <td className="py-4 px-6 font-body-sm text-body-sm text-on-surface-variant tabular-nums">
                {session.ip_address ?? '—'}
            </td>
            <td className="py-4 px-6 font-body-sm text-body-sm text-on-surface-variant tabular-nums">
                {formatDateTime(session.last_active_at)}
            </td>
            <td className="py-4 px-6 text-right">
                {session.revoked_at || Date.parse(session.expires_at) <= Date.now() ? (
                    <span className="text-sm text-on-surface-variant">Berakhir</span>
                ) : (
                    <button
                        className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-error text-error hover:bg-error-container/60 font-label-md text-label-md transition-colors duration-150 active:scale-[0.98] disabled:opacity-50"
                        disabled={revoking}
                        type="button"
                        onClick={onRevoke}
                    >
                        <span className="material-symbols-outlined text-[18px]">logout</span>
                        <span>{revoking ? 'Mengakhiri…' : 'Akhiri sesi'}</span>
                    </button>
                )}
            </td>
        </tr>
    );
}
