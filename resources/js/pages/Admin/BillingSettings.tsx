import { useEffect, useState } from 'react';
import { useForm, usePage } from '@inertiajs/react';

import AdminLayout from '@/app/layouts/AdminLayout';
import { decodeQRISFile, qrisImage } from '@/shared/lib/qris';
import type { PageProps, PlanPrices } from '@/shared/lib/types';

type Props = {
    prices: PlanPrices;
    qris: string;
    merchant: string | null;
};

const priceFields = [
    { key: 'pro_price', label: 'Pro' },
    { key: 'premium_price', label: 'Premium' },
] as const;

const imageTypes = ['image/png', 'image/jpeg', 'image/webp'];

function readPreview(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => {
            if (typeof reader.result === 'string') {
                resolve(reader.result);
            } else {
                reject(new Error('Preview gambar tidak tersedia.'));
            }
        };
        reader.onerror = () => reject(reader.error);
        reader.readAsDataURL(file);
    });
}

export default function AdminBillingSettings({ prices, qris, merchant }: Props) {
    const flashedToken = usePage<PageProps>().flash?.listener_token;
    const form = useForm({
        pro_price: prices.pro_price as number | '',
        premium_price: prices.premium_price as number | '',
        qris_raw_string: null as string | null,
    });
    const [savedPreview, setSavedPreview] = useState<string | null>(null);
    const [upload, setUpload] = useState<{ preview: string; filename: string } | null>(null);
    const [fileError, setFileError] = useState<string | null>(null);
    const [reading, setReading] = useState(false);

    useEffect(() => {
        setSavedPreview(null);
        if (qris === '') {
            return;
        }
        let active = true;
        void qrisImage(qris)
            .then((image) => {
                if (active) {
                    setSavedPreview(image);
                }
            })
            .catch(() => {
                if (active) {
                    setSavedPreview(null);
                }
            });
        return () => {
            active = false;
        };
    }, [qris]);

    async function chooseImage(file: File) {
        setUpload(null);
        setFileError(null);
        form.setData('qris_raw_string', null);
        form.clearErrors('qris_raw_string');
        if (!imageTypes.includes(file.type) || file.size > 5 * 1024 * 1024) {
            setFileError('Pilih gambar PNG, JPG, atau WebP berukuran maksimal 5 MB.');
            return;
        }

        setReading(true);
        try {
            const [payload, preview] = await Promise.all([decodeQRISFile(file), readPreview(file)]);
            setUpload({ preview, filename: file.name });
            form.setData('qris_raw_string', payload);
        } catch {
            setFileError('QRIS tidak terbaca. Coba unggah gambar yang lebih jelas.');
        } finally {
            setReading(false);
        }
    }

    function save(event: React.FormEvent<HTMLFormElement>) {
        event.preventDefault();
        form.put('/admin/billing', {
            preserveScroll: true,
            onSuccess: () => {
                form.reset('qris_raw_string');
                setUpload(null);
                setFileError(null);
            },
        });
    }

    const preview = upload?.preview ?? savedPreview;
    const busy = reading || form.processing;
    const qrisError = fileError ?? form.errors.qris_raw_string;

    return (
        <AdminLayout
            active="billing"
            title="Pengaturan tagihan"
            subtitle="Atur harga langganan dan QRIS penerima pembayaran."
        >
            <form onSubmit={save} className="flex flex-col gap-5">
                <div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
                    <section className="rounded-xl border border-outline-variant bg-surface-container-lowest p-5 sm:p-6">
                        <h2 className="font-headline-sm text-headline-sm text-on-surface">Harga paket</h2>
                        <div className="mt-5 grid gap-5">
                            {priceFields.map(({ key, label }) => (
                                <div key={key}>
                                    <label htmlFor={key} className="block text-sm font-semibold text-on-surface">
                                        Paket {label}
                                    </label>
                                    <div className="mt-2 flex items-center gap-2 rounded-lg border border-outline-variant bg-surface-container-low px-3 focus-within:border-primary">
                                        <span className="text-sm text-on-surface-variant">Rp</span>
                                        <input
                                            id={key}
                                            type="number"
                                            min={1}
                                            max={999_999_999}
                                            step={1}
                                            required
                                            aria-invalid={Boolean(form.errors[key])}
                                            aria-describedby={form.errors[key] ? `${key}-error` : undefined}
                                            value={form.data[key]}
                                            onChange={(event) =>
                                                form.setData(
                                                    key,
                                                    event.target.value === '' ? '' : Number(event.target.value),
                                                )
                                            }
                                            className="min-w-0 flex-1 bg-transparent py-2.5 text-base font-semibold tabular-nums outline-none"
                                        />
                                        <span className="text-sm text-on-surface-variant">/ bulan</span>
                                    </div>
                                    {form.errors[key] && (
                                        <p id={`${key}-error`} className="mt-1 text-sm text-error">
                                            {form.errors[key]}
                                        </p>
                                    )}
                                </div>
                            ))}
                        </div>
                        <p className="mt-5 text-sm text-on-surface-variant">
                            Harga baru berlaku untuk invoice yang baru dibuat.
                        </p>
                    </section>

                    <section className="rounded-xl border border-outline-variant bg-surface-container-lowest p-5 sm:p-6">
                        <h2 className="font-headline-sm text-headline-sm text-on-surface">QRIS merchant</h2>
                        <div className="mt-5 grid items-start gap-5 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
                            <figure className="min-w-0">
                                <div className="grid aspect-square max-h-72 place-items-center overflow-hidden rounded-lg border border-outline-variant bg-surface-container-low">
                                    {preview === null ? (
                                        <div className="grid justify-items-center gap-2 p-5 text-center text-on-surface-variant">
                                            <span className="material-symbols-outlined text-4xl" aria-hidden="true">
                                                qr_code_2
                                            </span>
                                            <p className="text-sm">
                                                {qris === '' ? 'Belum ada QRIS' : 'Memuat preview QRIS'}
                                            </p>
                                        </div>
                                    ) : (
                                        <img
                                            src={preview}
                                            alt={
                                                upload
                                                    ? 'Preview gambar QRIS yang diunggah'
                                                    : 'Preview QRIS merchant tersimpan'
                                            }
                                            className="size-full min-h-0 object-contain p-3"
                                        />
                                    )}
                                </div>
                                {upload ? (
                                    <figcaption className="mt-2 break-words text-sm text-on-surface-variant">
                                        {upload.filename}
                                    </figcaption>
                                ) : (
                                    merchant !== null && (
                                        <figcaption className="mt-2 break-words text-sm font-medium text-on-surface">
                                            {merchant}
                                        </figcaption>
                                    )
                                )}
                            </figure>
                            <div className="min-w-0">
                                <label htmlFor="merchant-qris" className="block text-sm font-semibold text-on-surface">
                                    Gambar QRIS statis
                                </label>
                                <p id="merchant-qris-help" className="mt-1 text-sm text-on-surface-variant">
                                    Gunakan QRIS merchant penerima dana langganan. Format PNG, JPG, atau WebP, maksimal
                                    5 MB.
                                </p>
                                <input
                                    id="merchant-qris"
                                    type="file"
                                    accept="image/png,image/jpeg,image/webp"
                                    disabled={busy}
                                    aria-invalid={Boolean(qrisError)}
                                    aria-describedby="merchant-qris-help"
                                    onChange={(event) => {
                                        const file = event.target.files?.[0];
                                        event.target.value = '';
                                        if (file) {
                                            void chooseImage(file);
                                        }
                                    }}
                                    className="mt-3 w-full cursor-pointer rounded-lg border border-outline-variant p-2 text-sm file:mr-2 file:rounded-md file:border-0 file:bg-primary-fixed file:px-3 file:py-1.5 file:font-semibold file:text-primary"
                                />
                                {reading && (
                                    <p role="status" className="mt-2 text-sm text-on-surface-variant">
                                        Membaca gambar QRIS…
                                    </p>
                                )}
                                {qrisError && (
                                    <p role="alert" className="mt-2 text-sm text-error">
                                        {qrisError}
                                    </p>
                                )}
                                {typeof flashedToken === 'string' && flashedToken !== '' && (
                                    <div className="mt-5 border-t border-outline-variant pt-4">
                                        <label htmlFor="billing-listener-token" className="block text-sm font-semibold">
                                            Token listener baru
                                        </label>
                                        <p className="mt-1 text-sm text-on-surface-variant">
                                            Salin sekarang untuk memasangkan listener. Token ditampilkan sekali.
                                        </p>
                                        <input
                                            id="billing-listener-token"
                                            readOnly
                                            value={flashedToken}
                                            onFocus={(event) => event.target.select()}
                                            className="mt-2 w-full rounded-lg border border-outline-variant px-3 py-2 font-mono text-sm"
                                        />
                                    </div>
                                )}
                            </div>
                        </div>
                    </section>
                </div>
                <div className="flex justify-end">
                    <button
                        type="submit"
                        disabled={busy}
                        className="rounded-lg bg-primary px-5 py-2.5 font-semibold text-on-primary hover:opacity-90 disabled:cursor-not-allowed disabled:opacity-60"
                    >
                        {form.processing ? 'Menyimpan…' : 'Simpan pengaturan'}
                    </button>
                </div>
            </form>
        </AdminLayout>
    );
}
