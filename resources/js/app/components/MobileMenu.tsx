export default function MobileMenu() {
    return (
        <label className="mobile-menu fixed left-3 top-2.5 z-40 grid size-11 place-items-center text-primary-container lg:hidden">
            <input type="checkbox" aria-label="Menu navigasi" className="peer sr-only" />
            <span className="grid place-items-center peer-checked:hidden" aria-hidden="true">
                <span className="material-symbols-outlined">menu</span>
            </span>
            <span className="hidden place-items-center peer-checked:grid" aria-hidden="true">
                <span className="material-symbols-outlined">close</span>
            </span>
            <span className="fixed inset-x-0 top-16 bottom-0 hidden bg-black/25 peer-checked:block" />
        </label>
    );
}
