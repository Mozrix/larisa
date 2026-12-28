import AdminLayout from '@/app/layouts/AdminLayout';
import SecurityLogFilterBar from '@/components/admin/SecurityLogFilterBar';
import SecurityLogTable from '@/components/admin/SecurityLogTable';
import SuspiciousIPs from '@/components/admin/SuspiciousIPs';
import type { AdminSecurityLog, AdminSecurityLogFilters, SuspiciousIP } from '@/shared/lib/types';

type Props = {
    logs: AdminSecurityLog[];
    suspicious: SuspiciousIP[];
    suspicious_window: string;
    flood_dropped: number;
    filters: AdminSecurityLogFilters;
};

// AdminSecurityLogs is the console's audit screen: the filtered event trail
// beside the sources that keep failing, so a brute-force attempt reads at a
// glance without opening a log file. flood_dropped says how many events the
// flood cap absorbed since boot, so the trail is read as sampled, not complete.
export default function AdminSecurityLogs({ logs, suspicious, suspicious_window, flood_dropped, filters }: Props) {
    return (
        <AdminLayout
            active="security-logs"
            title="Log keamanan"
            subtitle="Telusuri aktivitas masuk dan peringatan keamanan."
        >
            <SecurityLogFilterBar filters={filters} />
            <div className="grid grid-cols-1 2xl:grid-cols-12 gap-5 items-start">
                <div className="2xl:col-span-8 min-w-0">
                    <SecurityLogTable logs={logs} />
                </div>
                <div className="2xl:col-span-4 min-w-0 flex flex-col gap-5">
                    <SuspiciousIPs suspicious={suspicious} window={suspicious_window} />
                    {flood_dropped > 0 && (
                        <p className="font-body-sm text-body-sm text-on-surface-variant">
                            {flood_dropped} kejadian tidak dicatat karena batas log tercapai.
                        </p>
                    )}
                </div>
            </div>
        </AdminLayout>
    );
}
