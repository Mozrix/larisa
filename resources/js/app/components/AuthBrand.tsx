export default function AuthBrand() {
    return (
        <div className="relative z-10 flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-3">
                <div className="w-9 h-9 rounded-lg bg-on-primary/10 border border-on-primary/20 flex items-center justify-center">
                    <span className="material-symbols-outlined text-on-primary text-[20px]">eco</span>
                </div>
                <span className="font-headline-md text-headline-md font-bold tracking-tight text-on-primary">
                    Larisa
                </span>
            </div>
            <span className="inline-flex items-center px-2.5 py-1 rounded-lg bg-secondary-fixed text-on-secondary-fixed font-label-md text-label-md">
                Sistem Kontrol Laba UMKM
            </span>
        </div>
    );
}
