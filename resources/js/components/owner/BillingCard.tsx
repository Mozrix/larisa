import { useEffect, useMemo, useState } from 'react';
import { router, usePage } from '@inertiajs/react';

import type { BillingStatus, PageProps, PaymentIntent, PlanPrices, SubscriptionTier } from '@/shared/lib/types';
import { formatRupiah, toNumber } from '@/shared/lib/format';
import { qrisImage } from '@/shared/lib/qris';

type Props = {
    tier: string;
    trialDays?: number;
    expiresAt: string | null;
    billing: BillingStatus;
    prices: PlanPrices;
};

type Plan = {
    tier: 'PRO' | 'PREMIUM';
    label: string;
    price: keyof PlanPrices;
    benefits: string[];
    icons: string[];
};

const plans: Plan[] = [
    {
        tier: 'PRO',
        label: 'Pro',
        price: 'pro_price',
        icons: ['point_of_sale', 'inventory_2', 'monitoring', 'receipt_long'],
        benefits: [
            'Kasir PIN dan semua fitur Gratis',
            'Stok bahan dan resep',
            'Laporan laba bersih',
            'Riwayat dan pembatalan pesanan',
        ],
    },
    {
        tier: 'PREMIUM',
        label: 'Premium',
        price: 'premium_price',
        icons: ['verified', 'devices', 'sync', 'support_agent'],
        benefits: ['Semua fitur Pro', 'Hubungkan HP kasir', 'Sinkronisasi pesanan ojol', 'Dukungan prioritas'],
    },
];

const pollInterval = 5000;

// isUnexpired reports whether an invoice can still be paid: only a PENDING
// invoice inside its window keeps the QR panel open.
function isUnexpired(intent: PaymentIntent | null): boolean {
    return intent !== null && intent.status === 'PENDING' && new Date(intent.expires_at).getTime() > Date.now();
}

// BillingCard opens a Larisa subscription invoice: picking a plan shows its
// benefits first, "Lanjut" opens an invoice priced by the server and paid with
// the platform admin QRIS, and the panel polls it until the listener matches the
// transfer.
export default function BillingCard({ tier, expiresAt, billing, trialDays, prices }: Props) {
    const page = usePage<PageProps & { billing?: BillingStatus }>();
    const [selected, setSelected] = useState<Plan | null>(null);
    const [invoice, setInvoice] = useState<PaymentIntent | null>(null);
    const [qr, setQr] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);

    const currentTier = (['FREE', 'PRO', 'PREMIUM'].includes(tier) ? tier : 'FREE') as SubscriptionTier;

    const expiryLabel = useMemo(() => {
        if (expiresAt === null) {
            return 'Belum aktif berbayar';
        }

        return new Date(expiresAt).toLocaleDateString('id-ID', { day: '2-digit', month: 'long', year: 'numeric' });
    }, [expiresAt]);

    // The redirect after opening an invoice flashes its id, so the panel opens on
    // this visit only: coming back to the page later never reopens a stale QR.
    const flashedId = typeof page.flash?.billing_intent === 'string' ? page.flash.billing_intent : null;
    const incoming = billing.intent;

    useEffect(() => {
        if (incoming === null || flashedId === null || incoming.id !== flashedId || !isUnexpired(incoming)) {
            return;
        }

        setInvoice(incoming);
        setSelected(null);
        setError(null);
    }, [incoming, flashedId]);

    const payload = invoice?.dynamic_qris_string ?? null;

    useEffect(() => {
        if (payload === null) {
            setQr(null);

            return;
        }

        let cancelled = false;
        void qrisImage(payload).then((image) => {
            if (!cancelled) {
                setQr(image);
            }
        });

        return () => {
            cancelled = true;
        };
    }, [payload]);

    const pending = isUnexpired(invoice);

    // Poll only while an invoice is waiting. The cleanup clears the timer the
    // moment the invoice settles or the page unmounts, so leaving the screen
    // never leaves a timer or a QR hanging.
    useEffect(() => {
        if (!pending) {
            return;
        }

        let cancelled = false;
        const timer = window.setInterval(() => {
            void (async () => {
                try {
                    const response = await fetch('/langganan/qris', { headers: { Accept: 'application/json' } });
                    if (!response.ok || cancelled) {
                        return;
                    }

                    const body = (await response.json()) as { data?: { intent?: PaymentIntent | null } };
                    if (cancelled) {
                        return;
                    }

                    const latest = body.data?.intent ?? null;
                    if (latest === null || latest.status !== 'PENDING') {
                        setInvoice(null);
                        if (latest?.status === 'PAID') {
                            router.reload();
                        }

                        return;
                    }

                    setInvoice(latest);
                } catch {
                    // A dropped poll retries on the next tick.
                }
            })();
        }, pollInterval);

        return () => {
            cancelled = true;
            window.clearInterval(timer);
        };
    }, [pending]);

    function closeModal() {
        setSelected(null);
        setError(null);
    }

    function proceed() {
        if (selected === null || busy) {
            return;
        }

        setBusy(true);
        setError(null);

        router.post(
            '/langganan/qris',
            { plan: selected.tier },
            {
                preserveScroll: true,
                onError: (errors: Record<string, string>) => {
                    const first = Object.values(errors).find(
                        (message) => typeof message === 'string' && message !== '',
                    );
                    setError(first ?? 'Gagal membuat tagihan langganan.');
                    setSelected(null);
                },
                onFinish: () => setBusy(false),
            },
        );
    }

    return (
        <section className="w-full bg-surface-container-lowest border border-outline-variant rounded-xl p-6 shadow-sm flex flex-col gap-4">
            <div className="flex flex-wrap items-center gap-3 rounded-2xl bg-primary-container p-5 text-on-primary">
                <span className="material-symbols-outlined rounded-lg bg-white/10 p-3">workspace_premium</span>
                <div>
                    <h2 className="text-lg font-semibold">
                        {trialDays !== undefined
                            ? 'Uji coba Premium'
                            : currentTier === 'FREE'
                              ? 'Paket Gratis'
                              : currentTier === 'PRO'
                                ? 'Paket Pro'
                                : 'Paket Premium'}
                    </h2>
                    {trialDays !== undefined ? (
                        <p className="text-sm">{trialDays} hari tersisa</p>
                    ) : (
                        expiresAt && <p className="text-sm">Berlaku hingga {expiryLabel}</p>
                    )}
                </div>
            </div>
            {error !== null && (
                <div
                    className="rounded-lg border border-error/40 bg-error-container px-4 py-2.5 font-body-sm text-body-sm text-on-error-container"
                    role="alert"
                >
                    {error}
                </div>
            )}

            <div className="grid gap-5 md:grid-cols-2">
                {plans.map((plan) => (
                    <article
                        key={plan.tier}
                        className="flex flex-col rounded-2xl border border-outline-variant p-5 sm:p-6 transition-colors hover:border-primary-container"
                    >
                        <div className="flex items-center gap-3">
                            <span
                                className={`material-symbols-outlined rounded-lg p-3 ${plan.tier === 'PRO' ? 'bg-primary-fixed text-on-primary-fixed' : 'bg-amber-100 text-amber-900'}`}
                            >
                                {plan.tier === 'PRO' ? 'storefront' : 'diamond'}
                            </span>
                            <h3 className="font-headline-sm text-headline-sm">{plan.label}</h3>
                        </div>
                        <p className="my-5 text-sm text-on-surface-variant">
                            <strong className="text-2xl text-on-surface">{formatRupiah(prices[plan.price])}</strong> /
                            bulan
                        </p>
                        <ul className="mb-6 flex-1 space-y-3 border-t border-outline-variant pt-5">
                            {plan.benefits.map((benefit, index) => (
                                <li key={benefit} className="flex items-center gap-3 text-sm">
                                    <span
                                        aria-hidden="true"
                                        className={`material-symbols-outlined rounded-lg p-2 ${['bg-sky-100 text-sky-800', 'bg-amber-100 text-amber-800', 'bg-emerald-100 text-emerald-800', 'bg-violet-100 text-violet-800'][index]}`}
                                    >
                                        {plan.icons[index]}
                                    </span>
                                    {benefit}
                                </li>
                            ))}
                        </ul>
                        <button
                            className="rounded-lg bg-primary-container text-on-primary py-3 font-semibold text-sm hover:bg-primary disabled:opacity-50"
                            disabled={busy || pending}
                            type="button"
                            onClick={() => {
                                setError(null);
                                setSelected(plan);
                            }}
                        >
                            Pilih {plan.label}
                        </button>
                    </article>
                ))}
            </div>

            {pending && invoice !== null && qr !== null && (
                <div className="rounded-lg border border-outline-variant bg-surface-container-low p-4 flex flex-col gap-3">
                    <div className="flex items-start justify-between gap-3">
                        <div>
                            <p className="font-label-lg text-label-lg text-on-surface">Tagihan Langganan</p>
                            <p className="font-body-sm text-body-sm text-on-surface-variant">
                                Bayar sesuai total yang tertera.
                                {invoice.unique_code > 0 &&
                                    ` Total sudah termasuk kode tagihan ${formatRupiah(invoice.unique_code)}.`}
                            </p>
                        </div>
                        <span className="font-headline-sm text-headline-sm text-on-surface tabular-nums whitespace-nowrap">
                            {formatRupiah(toNumber(invoice.final_amount))}
                        </span>
                    </div>
                    <img
                        alt="QRIS tagihan langganan"
                        className="w-48 h-48 rounded-lg bg-white p-2 self-center"
                        src={qr}
                    />
                    <p className="font-body-sm text-body-sm text-on-surface-variant text-center">
                        Pindai dengan e-wallet atau m-banking. Paket aktif setelah pembayaran terverifikasi.
                    </p>
                </div>
            )}

            {selected !== null && (
                <div
                    aria-modal="true"
                    className="fixed inset-0 z-[70] flex items-center justify-center bg-on-surface/40 backdrop-blur-md p-4"
                    role="dialog"
                    onClick={closeModal}
                >
                    <div
                        className="w-[400px] max-h-[90vh] overflow-y-auto bg-surface-container-lowest rounded-xl border border-outline-variant shadow-2xl flex flex-col"
                        onClick={(event) => event.stopPropagation()}
                    >
                        <div className="px-6 py-4 border-b border-outline-variant flex items-center justify-between">
                            <h3 className="font-title-md text-title-md text-on-surface">Paket {selected.label}</h3>
                            <button
                                aria-label="Tutup detail paket"
                                className="text-on-surface-variant hover:text-on-surface rounded-lg p-1 transition-colors"
                                disabled={busy}
                                type="button"
                                onClick={closeModal}
                            >
                                <span className="material-symbols-outlined text-[20px]">close</span>
                            </button>
                        </div>

                        <div className="px-6 py-4 flex flex-col gap-3">
                            <p className="font-headline-sm text-headline-sm text-on-surface tabular-nums">
                                {formatRupiah(prices[selected.price])}
                                <span className="font-body-sm text-body-sm text-on-surface-variant"> / bulan</span>
                            </p>

                            <ul className="flex flex-col gap-2">
                                {selected.benefits.map((benefit) => (
                                    <li
                                        className="flex items-start gap-2 font-body-sm text-body-sm text-on-surface"
                                        key={benefit}
                                    >
                                        <span className="material-symbols-outlined text-[18px] text-secondary">
                                            check_circle
                                        </span>
                                        {benefit}
                                    </li>
                                ))}
                            </ul>

                            {error !== null && (
                                <div
                                    className="rounded-lg border border-error/40 bg-error-container px-3 py-2 font-body-sm text-body-sm text-on-error-container"
                                    role="alert"
                                >
                                    {error}
                                </div>
                            )}

                            <div className="flex gap-2 pt-1">
                                <button
                                    className="flex-1 px-3 py-2 rounded-lg border border-outline-variant text-on-surface font-label-lg text-label-lg hover:bg-surface-container transition-colors duration-150 active:scale-[0.98] disabled:opacity-60"
                                    disabled={busy}
                                    type="button"
                                    onClick={closeModal}
                                >
                                    Batalkan
                                </button>
                                <button
                                    className="flex-1 px-3 py-2 rounded-lg bg-primary-container text-on-primary font-label-lg text-label-lg hover:bg-primary transition-colors duration-150 active:scale-[0.98] disabled:opacity-60"
                                    disabled={busy}
                                    type="button"
                                    onClick={proceed}
                                >
                                    {busy ? 'Menyiapkan...' : 'Lanjut'}
                                </button>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </section>
    );
}
