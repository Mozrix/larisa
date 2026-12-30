import { useEffect, useRef, useState } from 'react';
import { router, usePage } from '@inertiajs/react';

import type { PageProps, QRISPaymentConfig } from '@/shared/lib/types';
import { decodeQRISFile, readFileText } from '@/shared/lib/qris';

type Props = {
    initial: QRISPaymentConfig;
};

// firstError returns the first validation message the server flashed, so an
// error outside qris_raw_string is never swallowed by the card.
function firstError(errors: Record<string, string>, fallback: string): string {
    const first = Object.values(errors).find((message) => typeof message === 'string' && message !== '');

    return first ?? fallback;
}

// QrisPaymentCard lets the owner upload their static QRIS sticker, which the
// browser decodes with jsQR before anything is sent, and shows the listener
// token exactly once, at the moment it is minted.
export default function QrisPaymentCard({ initial }: Props) {
    const page = usePage<PageProps>();
    const [payload, setPayload] = useState('');
    const [merchant, setMerchant] = useState<string | null>(initial.merchant_name ?? null);
    const [hasListener, setHasListener] = useState(initial.has_listener);
    const [autoVerify, setAutoVerify] = useState(initial.is_auto_verify_enabled);
    const [token, setToken] = useState<string | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);
    const [reading, setReading] = useState(false);
    const [fileReady, setFileReady] = useState(false);
    const [copied, setCopied] = useState(false);
    const fileInput = useRef<HTMLInputElement>(null);
    const disabled = busy || reading;

    useEffect(() => {
        setAutoVerify(initial.is_auto_verify_enabled);
    }, [initial.is_auto_verify_enabled]);

    // The save redirect re-renders this card with fresh props, so mirror the
    // server's view of the sticker instead of keeping a stale local copy.
    useEffect(() => {
        setMerchant(initial.merchant_name ?? null);
        setHasListener(initial.has_listener);
    }, [initial.merchant_name, initial.has_listener]);

    // The listener token is minted once, so it arrives in the redirect's flash and
    // never in the page props.
    useEffect(() => {
        const flashed = page.flash?.listener_token;

        if (typeof flashed === 'string' && flashed !== '') {
            setToken(flashed);
            setHasListener(true);
        }
    }, [page.flash?.listener_token]);

    // A refusal that stays on the page (such as rotating a token before a sticker
    // is saved) arrives as a flash error, so the card shows it inline.
    useEffect(() => {
        const flashed = page.flash?.error;

        if (typeof flashed === 'string' && flashed !== '') {
            setError(flashed);
        }
    }, [page.flash?.error]);

    async function handleFile(file: File) {
        setError(null);
        setPayload('');
        setFileReady(false);
        setReading(true);

        try {
            const text = file.type.startsWith('image/') ? await decodeQRISFile(file) : await readFileText(file);
            if (text.trim() === '') {
                throw new Error('File QRIS kosong.');
            }
            setPayload(text.trim());
            setFileReady(true);
        } catch (decodeError) {
            if (fileInput.current !== null) {
                fileInput.current.value = '';
            }
            setError(decodeError instanceof Error ? decodeError.message : 'QRIS tidak dapat dibaca.');
        } finally {
            setReading(false);
        }
    }

    function saveQRIS() {
        if (disabled) {
            return;
        }

        setError(null);

        if (payload.trim() === '') {
            setError('Unggah gambar QRIS atau tempel string QRIS terlebih dahulu.');

            return;
        }

        setBusy(true);

        router.post(
            '/pengaturan/qris',
            {
                qris_raw_string: payload.trim(),
                is_auto_verify_enabled: autoVerify,
            },
            {
                preserveScroll: true,
                onSuccess: () => {
                    setPayload('');
                    setFileReady(false);
                    if (fileInput.current !== null) {
                        fileInput.current.value = '';
                    }
                    setError(null);
                },
                onError: (errors: Record<string, string>) => {
                    setError(firstError(errors, 'Gagal menyimpan QRIS.'));
                },
                onFinish: () => setBusy(false),
            },
        );
    }

    // Rotating needs no sticker in the form: it only mints a new token, which
    // retires the one already on the listener phone.
    function rotateListenerToken() {
        if (disabled) {
            return;
        }

        const confirmed = window.confirm(
            'Putar ulang token listener? Token lama langsung tidak berlaku dan aplikasi Android Listener di HP pemilik harus diperbarui dengan token baru.',
        );
        if (!confirmed) {
            return;
        }

        setError(null);
        setBusy(true);

        router.post(
            '/pengaturan/qris/rotate-token',
            {},
            {
                preserveScroll: true,
                onError: (errors: Record<string, string>) => {
                    setError(firstError(errors, 'Gagal memutar ulang token listener.'));
                },
                onFinish: () => setBusy(false),
            },
        );
    }

    // A saved sticker is toggled on the server right away; before the first save
    // the choice is only kept locally and sent along with the sticker.
    function toggleAutoVerify() {
        if (disabled) {
            return;
        }

        const next = !autoVerify;
        const previous = autoVerify;
        setAutoVerify(next);
        setError(null);

        if (!initial.configured) {
            return;
        }

        setBusy(true);

        router.post(
            '/pengaturan/qris/auto-verify',
            { is_auto_verify_enabled: next },
            {
                preserveScroll: true,
                onError: (errors: Record<string, string>) => {
                    setAutoVerify(previous);
                    setError(firstError(errors, 'Gagal mengubah mode verifikasi otomatis.'));
                },
                onFinish: () => setBusy(false),
            },
        );
    }

    async function copyToken() {
        if (token === null) {
            return;
        }

        try {
            await navigator.clipboard.writeText(token);
            setCopied(true);
            window.setTimeout(() => setCopied(false), 2000);
        } catch {
            setError('Clipboard tidak tersedia. Salin token secara manual.');
        }
    }
    return (
        <section className="w-full bg-surface-container-lowest border border-outline-variant rounded-xl p-6 shadow-sm flex flex-col gap-4">
            <div>
                <h2 className="font-headline-sm text-headline-sm text-on-surface">Pembayaran QRIS</h2>
                <p className="font-body-sm text-body-sm text-on-surface-variant mt-1">
                    Gunakan QRIS statis milik toko untuk membuat tagihan QRIS di kasir.
                </p>
            </div>

            {merchant !== null && <p className="break-words text-sm font-medium text-on-surface">{merchant}</p>}

            <div className="min-w-0">
                <label className="block text-sm font-semibold text-on-surface" htmlFor="qris-file">
                    Gambar QRIS statis
                </label>
                <p id="qris-file-help" className="mt-1 text-sm text-on-surface-variant">
                    Pilih foto atau tangkapan layar QRIS. File teks QRIS juga bisa digunakan.
                </p>
                <input
                    accept="image/*,.txt"
                    aria-describedby="qris-file-help"
                    className="mt-3 w-full cursor-pointer rounded-lg border border-outline-variant p-2 text-sm file:mr-2 file:rounded-md file:border-0 file:bg-primary-fixed file:px-3 file:py-1.5 file:font-semibold file:text-primary disabled:cursor-not-allowed disabled:opacity-60"
                    disabled={disabled}
                    id="qris-file"
                    ref={fileInput}
                    type="file"
                    onChange={(event) => {
                        const file = event.target.files?.[0];
                        if (file !== undefined) {
                            void handleFile(file);
                        }
                    }}
                />
                {reading && (
                    <p role="status" className="mt-2 text-sm text-on-surface-variant">
                        Membaca QRIS…
                    </p>
                )}
                {fileReady && (
                    <p role="status" className="mt-2 text-sm text-on-surface-variant">
                        QRIS siap disimpan.
                    </p>
                )}
                <details className="mt-3">
                    <summary className="w-fit cursor-pointer text-sm font-semibold text-primary">
                        Masukkan kode QRIS
                    </summary>
                    <textarea
                        aria-label="Kode QRIS"
                        className="mt-2 min-h-20 w-full rounded-lg border border-outline-variant px-3 py-2 font-mono text-xs text-on-surface focus:border-primary"
                        disabled={disabled}
                        value={payload}
                        onChange={(event) => {
                            if (fileReady && fileInput.current !== null) {
                                fileInput.current.value = '';
                            }
                            setFileReady(false);
                            setError(null);
                            setPayload(event.target.value);
                        }}
                    />
                </details>
            </div>

            {error !== null && (
                <div
                    className="rounded-lg border border-error/40 bg-error-container px-4 py-2.5 font-body-sm text-body-sm text-on-error-container"
                    role="alert"
                >
                    {error}
                </div>
            )}

            <label className="flex items-center gap-3 border-t border-outline-variant pt-4 text-sm text-on-surface">
                <input
                    checked={autoVerify}
                    className="h-4 w-4"
                    disabled={!hasListener || disabled}
                    type="checkbox"
                    onChange={() => toggleAutoVerify()}
                />
                <span>Verifikasi otomatis dari notifikasi Android</span>
            </label>

            <div className="flex flex-wrap gap-2">
                <button
                    className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-primary-container text-on-primary font-label-lg text-label-lg hover:bg-primary transition-colors duration-150 active:scale-[0.98] disabled:opacity-60"
                    disabled={disabled}
                    type="button"
                    onClick={() => saveQRIS()}
                >
                    {busy ? 'Menyimpan...' : 'Simpan QRIS'}
                </button>
                {hasListener && (
                    <button
                        className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg border border-outline-variant text-on-surface font-label-lg text-label-lg hover:bg-surface-container transition-colors duration-150 active:scale-[0.98] disabled:opacity-60"
                        disabled={disabled}
                        type="button"
                        onClick={rotateListenerToken}
                    >
                        Putar Ulang Token Listener
                    </button>
                )}
            </div>

            {token !== null && (
                <div className="rounded-lg border border-secondary/40 bg-secondary-fixed/30 p-4 flex flex-col gap-2">
                    <p className="font-label-lg text-label-lg text-on-secondary-fixed">
                        Token listener (hanya ditampilkan sekali)
                    </p>
                    <p className="font-mono text-xs break-all text-on-surface">{token}</p>
                    <button
                        className="self-start inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-secondary text-secondary font-label-md text-label-md hover:bg-secondary-fixed/40 transition-colors"
                        type="button"
                        onClick={() => void copyToken()}
                    >
                        {copied ? 'Tersalin!' : 'Salin Token'}
                    </button>
                    <p className="font-body-sm text-body-sm text-on-surface-variant">
                        Masukkan token ini ke aplikasi Laravel Listener di HP pemilik. Server hanya menyimpan hash-nya,
                        jadi token tidak bisa ditampilkan lagi.
                    </p>
                </div>
            )}
        </section>
    );
}
