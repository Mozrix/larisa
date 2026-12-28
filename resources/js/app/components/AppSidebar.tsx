import type { ReactNode } from 'react';
import { Link } from '@inertiajs/react';

export type AppSidebarBrand = {
    icon: string;
    name: string;
    badge?: string;
};

export type AppSidebarItem = {
    key: string;
    icon: string;
    label: string;
    href: string;
};

type AppSidebarProps = {
    brand: AppSidebarBrand;
    items: AppSidebarItem[];
    active: string;
    footer?: ReactNode;
    collapsed: boolean;
    onToggle: () => void;
};
export default function AppSidebar({ brand, items, active, footer, collapsed, onToggle }: AppSidebarProps) {
    return (
        <aside
            className={`sidebar-transition fixed top-0 left-0 z-40 h-dvh flex flex-col gap-5 p-4 bg-primary text-on-primary ${collapsed ? 'lg:w-[72px]' : 'lg:w-[230px]'}`}
        >
            <div className="flex items-center justify-center gap-2">
                <div className={`flex min-w-0 flex-1 items-center gap-2 ${collapsed ? 'lg:hidden' : ''}`}>
                    <span className="grid size-9 place-items-center rounded-lg bg-white/10 text-primary-fixed">
                        <span className="material-symbols-outlined">{brand.icon}</span>
                    </span>
                    <div>
                        <p className="font-bold tracking-tight">{brand.name}</p>
                        <p className="text-xs text-primary-fixed">{brand.badge}</p>
                    </div>
                </div>
                <button
                    type="button"
                    className="hidden lg:grid size-9 place-items-center rounded-lg hover:bg-white/10"
                    aria-expanded={!collapsed}
                    aria-label={collapsed ? 'Perluas navigasi' : 'Ringkas navigasi'}
                    onClick={onToggle}
                >
                    <span className="material-symbols-outlined">{collapsed ? 'dock_to_left' : 'dock_to_right'}</span>
                </button>
            </div>
            <nav aria-label="Navigasi admin" className="min-h-0 flex-1 space-y-1 overflow-y-auto">
                {items.map((item) => (
                    <Link
                        key={item.key}
                        href={item.href}
                        aria-label={item.label}
                        title={collapsed ? item.label : undefined}
                        aria-current={item.key === active ? 'page' : undefined}
                        className={`flex items-center gap-3 py-2.5 px-3 rounded-lg text-sm transition-colors ${collapsed ? 'lg:justify-center lg:px-0' : ''} ${item.key === active ? 'bg-primary-fixed text-on-primary-fixed font-semibold' : 'text-on-primary-container hover:bg-white/10'}`}
                    >
                        <span aria-hidden="true" className="material-symbols-outlined">
                            {item.icon}
                        </span>
                        <span className={collapsed ? 'lg:hidden' : ''}>{item.label}</span>
                    </Link>
                ))}
            </nav>
            <div className="border-t border-white/15 pt-3">{footer}</div>
        </aside>
    );
}
