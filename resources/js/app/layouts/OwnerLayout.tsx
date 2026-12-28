import MobileMenu from '@/app/components/MobileMenu';
import { useState } from 'react';
import type { ReactNode } from 'react';
import { Link, router, usePage } from '@inertiajs/react';

import FlashToast from '@/app/components/FlashToast';
import type { PageProps } from '@/shared/lib/types';
import { canReach, currentRole, ownerNav } from '@/app/navigation';

type OwnerLayoutProps = {
    children: ReactNode;
    active?: string;
    section?: string;
    title?: string;
};

export default function OwnerLayout({ children, active = 'dashboard', title = 'Dashboard' }: OwnerLayoutProps) {
    const [collapsed, setCollapsed] = useState(false);
    const account = usePage<PageProps>().props.auth ?? null;
    const plan = account?.plan ?? null;
    const role = currentRole(account);
    const userName = account?.user.full_name ?? 'Pemilik';
    const businessName = account?.tenant.business_name ?? 'Toko Anda';

    function logout() {
        router.post('/logout');
    }

    const textClass = collapsed ? 'lg:hidden' : '';
    const ojolConnected = plan?.ojol_sync === true;
    const initials = userName
        .split(' ')
        .slice(0, 2)
        .map((part) => part.charAt(0))
        .join('')
        .toUpperCase();

    return (
        <div className="owner-shell">
            {/* Persistent Left Sidebar (SideNavBar) */}
            <MobileMenu />
            <aside
                className={`sidebar-transition fixed top-0 left-0 h-screen bg-primary border-r border-outline-variant dark:border-outline-variant flex flex-col justify-between p-4 z-40 overflow-hidden ${
                    collapsed ? 'w-[72px]' : 'w-[230px]'
                }`}
            >
                {/* Top Section: Brand + Store Identity + Navigation */}
                <div className="flex flex-col min-h-0 gap-5">
                    <div className="flex items-center justify-center gap-2">
                        <div className={`flex flex-1 items-center min-w-0 gap-2 ${textClass}`}>
                            <div className="w-8 h-8 rounded-lg bg-primary-fixed/15 text-primary-fixed flex items-center justify-center shrink-0">
                                <span className="material-symbols-outlined">storefront</span>
                            </div>
                            <div className={`min-w-0 flex-1 ${textClass}`}>
                                <p className="font-label-lg text-label-lg text-on-primary truncate">{businessName}</p>
                                <p className="font-label-sm text-label-sm text-on-primary-container truncate">
                                    {plan?.label ?? 'Memuat paket...'}
                                </p>
                            </div>
                        </div>
                        <button
                            aria-label="Toggle Sidebar"
                            className="p-1.5 rounded-lg text-on-primary-container hover:text-on-primary hover:bg-white/10 transition-colors duration-150 shrink-0"
                            type="button"
                            onClick={() => setCollapsed((value) => !value)}
                        >
                            <span className="material-symbols-outlined">
                                {collapsed ? 'dock_to_left' : 'dock_to_right'}
                            </span>
                        </button>
                    </div>
                    {/* Navigation Menu List */}
                    <nav aria-label="Navigasi utama" className="flex min-h-0 flex-col gap-1 overflow-y-auto">
                        {ownerNav.map((item) => {
                            const isActive = item.key === active;
                            const unlocked = canReach(item, plan, role);
                            const itemClass = `flex shrink-0 items-center gap-3 px-3 py-2.5 rounded-lg ${collapsed ? 'lg:justify-center lg:px-0' : ''} transition-colors duration-150 active:scale-[0.98] ${
                                !unlocked
                                    ? 'text-on-primary-container/50 cursor-not-allowed'
                                    : isActive
                                      ? 'bg-primary-fixed dark:bg-primary-fixed text-on-primary-fixed dark:text-on-primary-fixed font-semibold'
                                      : 'text-on-primary-container dark:text-on-primary-container hover:text-on-primary dark:hover:text-on-primary hover:bg-white/10'
                            }`;
                            const label = (
                                <>
                                    <span
                                        className="material-symbols-outlined shrink-0"
                                        style={isActive ? { fontVariationSettings: "'FILL' 1" } : undefined}
                                    >
                                        {item.icon}
                                    </span>
                                    <span className={`font-label-lg text-label-lg whitespace-nowrap ${textClass}`}>
                                        {item.label}
                                    </span>
                                    {!unlocked && (
                                        <span className={`material-symbols-outlined ml-auto shrink-0 ${textClass}`}>
                                            lock
                                        </span>
                                    )}
                                </>
                            );

                            if (item.href && unlocked) {
                                return (
                                    <Link
                                        aria-current={isActive ? 'page' : undefined}
                                        className={itemClass}
                                        aria-label={item.label}
                                        title={collapsed ? item.label : undefined}
                                        href={item.href}
                                        key={item.key}
                                    >
                                        {label}
                                    </Link>
                                );
                            }

                            return (
                                <a
                                    aria-current={isActive ? 'page' : undefined}
                                    className={itemClass}
                                    aria-label={item.label}
                                    title={collapsed ? item.label : undefined}
                                    href="#"
                                    key={item.key}
                                    onClick={(event) => {
                                        if (!unlocked) {
                                            event.preventDefault();
                                        }
                                    }}
                                >
                                    {label}
                                </a>
                            );
                        })}
                    </nav>
                </div>
                <div className="mt-4 shrink-0 border-t border-white/15 pt-3">
                    <button
                        type="button"
                        popoverTarget="owner-account"
                        aria-label="Menu akun"
                        title={userName}
                        className={`flex w-full items-center rounded-lg text-left text-on-primary hover:bg-white/10 py-1.5 ${collapsed ? 'justify-center' : 'gap-3 px-1'}`}
                    >
                        <span className="size-9 shrink-0 rounded-full bg-primary-fixed text-on-primary-fixed grid place-items-center font-semibold text-sm">
                            {initials}
                        </span>
                        <span className={`min-w-0 flex-1 ${textClass}`}>
                            <span className="block truncate text-sm font-semibold">{userName}</span>
                            <span className="block text-xs text-on-primary-container">Pemilik</span>
                        </span>
                        {!collapsed && <span className="material-symbols-outlined">unfold_more</span>}
                    </button>
                    <div
                        popover="auto"
                        id="owner-account"
                        className="fixed inset-auto left-3 bottom-20 m-0 rounded-2xl w-56 border border-outline-variant bg-surface-container-lowest p-2 text-sm text-on-surface shadow-lg"
                    >
                        <p className="truncate px-3 py-2 font-semibold">{userName}</p>
                        <Link
                            href="/pengaturan"
                            className="flex items-center gap-2 rounded-lg p-3 hover:bg-surface-container-low"
                        >
                            <span className="material-symbols-outlined">settings</span>Pengaturan toko
                        </Link>
                        <button
                            type="button"
                            onClick={logout}
                            className="flex w-full items-center gap-2 rounded-lg p-3 text-error hover:bg-error-container"
                        >
                            <span className="material-symbols-outlined">logout</span>Keluar
                        </button>
                    </div>
                </div>
            </aside>
            {/* Fixed Top Header Bar (TopNavBar) */}
            <header
                className={`sidebar-transition fixed top-0 right-0 h-16 bg-surface-container-lowest dark:bg-inverse-surface border-b border-outline-variant dark:border-outline-variant shadow-sm dark:shadow-none flex items-center justify-between max-lg:left-0 pl-16 pr-3 lg:px-6 z-30 ${
                    collapsed ? 'lg:left-[72px]' : 'lg:left-[230px]'
                }`}
            >
                {/* Left Side: Dynamic Breadcrumb & Title */}
                <div className="flex items-center gap-2">
                    <h1 className="font-headline-sm text-headline-sm text-on-surface">{title}</h1>
                    {/* Live Sync Status Pill */}
                    {ojolConnected ? (
                        <div className="hidden lg:flex items-center gap-2 px-3 py-1.5 rounded-lg bg-primary-fixed/60 border border-primary-fixed-dim/50 text-on-primary-fixed">
                            <span className="w-2 h-2 rounded-full bg-primary-container animate-pulse"></span>
                            <span className="material-symbols-outlined text-primary-container" style={{ fontSize: 16 }}>
                                sync
                            </span>
                            <span className="font-label-md text-label-md">Sinkronisasi ojol tersedia</span>
                        </div>
                    ) : (
                        <Link
                            className="hidden lg:flex items-center gap-2 px-3 py-1.5 rounded-lg bg-surface-container-low border border-outline-variant text-on-surface-variant hover:bg-surface-container"
                            href="/pengaturan"
                        >
                            <span className="material-symbols-outlined" style={{ fontSize: 16 }}>
                                sync_disabled
                            </span>
                            <span className="font-label-md text-label-md">Sinkronisasi ojol nonaktif</span>
                        </Link>
                    )}
                </div>
                {/* Right Utility Cluster */}
                <div className="flex items-center gap-3">
                    {/* Quick Action Button */}
                    <Link
                        className="inline-flex items-center gap-1.5 px-2 sm:px-4 py-2 rounded-lg bg-primary-container hover:bg-primary text-on-primary font-label-lg text-label-lg transition-colors duration-150 active:scale-[0.98]"
                        href="/kasir"
                    >
                        <span className="material-symbols-outlined" style={{ fontSize: 18 }}>
                            manage_accounts
                        </span>
                        <span className="max-sm:sr-only">Akses Kasir</span>
                    </Link>
                </div>
            </header>
            {/* Main Content Canvas */}
            <main
                className={`sidebar-transition pt-16 min-h-screen bg-background ${collapsed ? 'lg:ml-[72px]' : 'lg:ml-[230px]'}`}
            >
                <div className="p-4 lg:p-8 max-w-[1440px] mx-auto flex flex-col gap-6">{children}</div>
            </main>
            <FlashToast />
        </div>
    );
}
