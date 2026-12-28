import MobileMenu from '@/app/components/MobileMenu';
import type { ReactNode } from 'react';
import { router, usePage, useRemember } from '@inertiajs/react';

import AppSidebar from '@/app/components/AppSidebar';
import FlashToast from '@/app/components/FlashToast';
import { adminNav } from '@/app/navigation';
import type { PageProps } from '@/shared/lib/types';

type AdminLayoutProps = {
    active: string;
    title: string;
    subtitle?: string;
    headerActions?: ReactNode;
    children: ReactNode;
};
export default function AdminLayout({ active, title, subtitle, headerActions, children }: AdminLayoutProps) {
    const account = usePage<PageProps>().props.auth ?? null;
    const userName = account?.user.full_name ?? 'Super Admin';
    const initials = userName
        .split(' ')
        .slice(0, 2)
        .map((part) => part.charAt(0))
        .join('')
        .toUpperCase();

    function logout() {
        router.post('/logout');
    }

    const [collapsed, setCollapsed] = useRemember(false, 'AdminSidebar');
    const footer = (
        <>
            <button
                type="button"
                popoverTarget="admin-account"
                aria-label="Menu akun"
                title={userName}
                className={`flex items-center w-full text-left gap-2 py-2 rounded-lg hover:bg-white/10 ${collapsed ? 'lg:justify-center' : ''}`}
            >
                <span className="size-9 shrink-0 grid place-items-center rounded-full bg-primary-fixed text-primary font-bold text-sm">
                    {initials}
                </span>
                <span className={`min-w-0 flex-1 ${collapsed ? 'lg:hidden' : ''}`}>
                    <span className="block text-sm truncate font-semibold">{userName}</span>
                    <span className="text-xs text-primary-fixed">Super Admin</span>
                </span>
                <span className={collapsed ? 'lg:hidden' : ''}>
                    <span className="material-symbols-outlined">unfold_more</span>
                </span>
            </button>
            <div
                id="admin-account"
                popover="auto"
                className="fixed inset-auto left-3 bottom-20 m-0 w-56 rounded-xl border border-outline-variant bg-white p-2 shadow-lg text-on-surface text-sm"
            >
                <p className="px-3 py-2 font-semibold truncate">{userName}</p>
                <button
                    type="button"
                    onClick={logout}
                    className="flex items-center gap-2 rounded-lg hover:bg-error-container text-error p-3 w-full"
                >
                    <span className="material-symbols-outlined">logout</span>Keluar
                </button>
            </div>
        </>
    );
    return (
        <div className="admin-shell min-h-screen bg-background text-on-surface font-body-md text-body-md antialiased">
            <MobileMenu />
            <AppSidebar
                active={active}
                collapsed={collapsed}
                onToggle={() => setCollapsed((value) => !value)}
                brand={{ icon: 'eco', name: 'Larisa', badge: 'Panel admin' }}
                items={adminNav}
                footer={footer}
            />
            <div className={`sidebar-transition min-w-0 ${collapsed ? 'lg:ml-[72px]' : 'lg:ml-[230px]'}`}>
                <header className="sticky top-0 z-30 flex items-center justify-between gap-3 h-16 pl-16 pr-4 lg:px-6 bg-white border-b border-outline-variant shadow-sm">
                    <span className="font-headline-sm text-headline-sm truncate">
                        {adminNav.find((item) => item.key === active)?.label}
                    </span>
                    <span className="inline-flex shrink-0 items-center gap-1.5 rounded-lg bg-primary-fixed text-primary px-3 py-1.5 text-xs font-semibold">
                        <span className="material-symbols-outlined" aria-hidden="true">
                            admin_panel_settings
                        </span>
                        Admin
                    </span>
                </header>
                <main className="p-4 lg:p-8 w-full max-w-[1440px] mx-auto flex flex-col gap-6">
                    <div className="flex flex-wrap items-center justify-between gap-4">
                        <div>
                            <h1 className="font-headline-lg text-headline-lg tracking-tight">{title}</h1>
                            {subtitle && <p className="mt-1 text-sm text-on-surface-variant">{subtitle}</p>}
                        </div>
                        {headerActions}
                    </div>
                    {children}
                </main>
            </div>
            <FlashToast />
        </div>
    );
}
