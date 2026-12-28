export default function MobileMenu() {
    return (
        <label className="mobile-menu fixed left-3 top-2.5 z-40 grid size-11 place-items-center text-primary-container lg:hidden">
            <input type="checkbox" aria-label="Menu navigasi" className="peer sr-only" />
            <span className="material-symbols-outlined peer-checked:hidden" aria-hidden="true">menu</span>
            <span className="material-symbols-outlined hidden peer-checked:block" aria-hidden="true">close</span>
            <span className="fixed inset-x-0 top-16 bottom-0 hidden bg-black/25 peer-checked:block" />
        </label>
    );
}
