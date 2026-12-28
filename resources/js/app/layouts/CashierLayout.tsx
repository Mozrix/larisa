import MobileMenu from '@/app/components/MobileMenu';
import type { ReactNode } from 'react';
import { Link, usePage } from '@inertiajs/react';

import CashierSidebar from '@/components/pos/CashierSidebar';
import type { CashierTab } from '@/components/pos/CashierSidebar';
import FlashToast from '@/app/components/FlashToast';
import type { PageProps } from '@/shared/lib/types';

type CashierLayoutProps = {
    active: CashierTab;
    title: string;
    children: ReactNode;
};

export function CashierHeader({ title }: { title: string }) {
    const account = usePage<PageProps>().props.auth;
    const cashier = account?.user.full_name || 'Kasir';
    return (
        <header className="flex h-16 shrink-0 items-center gap-3 pl-16 pr-3 lg:px-6 bg-surface-container-lowest border-b border-outline-variant">
            <h1 className="truncate font-headline-sm text-lg font-bold mr-auto">{title}</h1>
            <div className="hidden sm:flex min-w-0 items-center gap-2 text-sm text-on-surface-variant">
                <span className="material-symbols-outlined text-primary-container">storefront</span>
                <span className="max-w-52 truncate">{account?.tenant.business_name ?? 'Toko Anda'}</span>
            </div>
            <div className="flex items-center gap-2 sm:border-l sm:border-outline-variant sm:pl-4" title={cashier}>
                <span className="grid size-9 place-items-center rounded-lg bg-primary-fixed font-bold text-primary-container">
                    {cashier.slice(0, 1).toUpperCase()}
                </span>
                <span className="hidden sm:block max-w-40 truncate text-sm font-semibold">{cashier}</span>
            </div>
            <Link
                href="/cashier/lock"
                aria-label="Kunci layar"
                title="Kunci layar"
                className="grid size-10 shrink-0 place-items-center rounded-lg border border-outline-variant hover:bg-primary-fixed"
            >
                <span className="material-symbols-outlined">lock</span>
            </Link>
        </header>
    );
}
export default function CashierLayout({ active, title, children }: CashierLayoutProps) {
    return (
        <div className="cashier-shell flex h-dvh overflow-hidden bg-surface text-on-surface font-body-md text-body-md antialiased selection:bg-primary-fixed selection:text-on-primary-fixed">
            <MobileMenu />
            <CashierSidebar active={active} />
            <div className="flex flex-1 min-w-0 flex-col h-dvh">
                <CashierHeader title={title} />
                <main className="flex-1 overflow-y-auto bg-surface">
                    <div className="p-4 lg:p-8 max-w-[1600px] mx-auto flex flex-col gap-6">{children}</div>
                </main>
            </div>
            <FlashToast />
        </div>
    );
}
