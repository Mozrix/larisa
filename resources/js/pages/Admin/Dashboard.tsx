import AdminLayout from '@/app/layouts/AdminLayout';
import AdminKpiCards from '@/components/admin/AdminKpiCards';
import FollowUpQueue from '@/components/admin/FollowUpQueue';
import GrowthChart from '@/components/admin/GrowthChart';
import RecentTenantsTable from '@/components/admin/RecentTenantsTable';
import type { AdminDashboard as AdminDashboardData } from '@/shared/lib/types';

type Props = {
    dashboard: AdminDashboardData;
};

export default function AdminDashboard({ dashboard }: Props) {
    function exportGrowthCsv() {
        const header = ['Bulan', 'Toko Pro', 'Toko Premium', 'Total toko'];
        const rows = dashboard.monthly_growth.map((month) => [
            month.month,
            String(month.pro),
            String(month.premium),
            String(month.pro + month.premium),
        ]);
        const csv = [header, ...rows]
            .map((row) => row.map((cell) => `"${cell.replace(/"/g, '""')}"`).join(','))
            .join('\n');
        const url = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8;' }));
        const link = document.createElement('a');

        link.href = url;
        link.download = 'pertumbuhan-toko-larisa.csv';
        document.body.appendChild(link);
        link.click();
        document.body.removeChild(link);
        URL.revokeObjectURL(url);
    }

    return (
        <AdminLayout
            active="dashboard"
            title="Ringkasan platform"
            subtitle="Pendapatan bulanan dan status toko di Larisa."
            headerActions={
                <button
                    className="inline-flex items-center gap-2 px-4 py-2 rounded-lg border border-secondary text-secondary bg-surface-container-lowest hover:bg-secondary-fixed/40 font-label-lg text-label-lg transition-all duration-150 active:scale-95"
                    title="Ekspor pertumbuhan toko per paket"
                    type="button"
                    onClick={exportGrowthCsv}
                >
                    <span className="material-symbols-outlined">download</span>
                    <span>Ekspor CSV</span>
                </button>
            }
        >
            <AdminKpiCards dashboard={dashboard} />
            <section className="grid grid-cols-1 xl:grid-cols-12 gap-5 items-stretch">
                <GrowthChart growth={dashboard.monthly_growth} />
                <FollowUpQueue followUps={dashboard.follow_ups} />
            </section>
            <RecentTenantsTable tenants={dashboard.recent_tenants} />
        </AdminLayout>
    );
}
