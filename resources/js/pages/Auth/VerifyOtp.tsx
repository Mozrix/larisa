import { useEffect, useRef, useState } from 'react';
import { Link, router, useForm, usePage } from '@inertiajs/react';

import type { PageProps } from '@/shared/lib/types';

type Props = {
    email: string;
    purpose: string;
    resend_cooldown: number;
};

const CODE_LENGTH = 6;

// VerifyOtp is where a pending account proves its email with the six-digit code
// mailed to it. The digits advance on their own, and the resend button stays
// locked for the server's cooldown so one visitor cannot flood an inbox.
export default function VerifyOtp({ email, purpose, resend_cooldown }: Props) {
    const [digits, setDigits] = useState<string[]>(() => Array.from({ length: CODE_LENGTH }, () => ''));
    const [cooldown, setCooldown] = useState(resend_cooldown);
    const [resending, setResending] = useState(false);
    const inputs = useRef<Array<HTMLInputElement | null>>([]);
    const form = useForm({ code: '' });
    const { flash } = usePage<PageProps>();
    const status = typeof flash?.status === 'string' ? flash.status : null;
    const flashError = typeof flash?.error === 'string' ? flash.error : null;
    const error = form.errors.code ?? null;

    useEffect(() => {
        if (cooldown <= 0) {
            return;
        }

        const timer = window.setTimeout(() => setCooldown((seconds) => seconds - 1), 1000);

        return () => window.clearTimeout(timer);
    }, [cooldown]);

    function setDigit(index: number, raw: string) {
        const value = raw.replace(/\D/g, '').slice(-1);
        const next = [...digits];
        next[index] = value;
        setDigits(next);
        form.setData('code', next.join(''));
        form.clearErrors('code');

        if (value !== '' && index < CODE_LENGTH - 1) {
            inputs.current[index + 1]?.focus();
        }
    }

    function handleKeyDown(index: number, event: React.KeyboardEvent<HTMLInputElement>) {
        if (event.key !== 'Backspace' || digits[index] !== '' || index === 0) {
            return;
        }

        const next = [...digits];
        next[index - 1] = '';
        setDigits(next);
        form.setData('code', next.join(''));
        inputs.current[index - 1]?.focus();
    }

    function handlePaste(event: React.ClipboardEvent<HTMLInputElement>) {
        const pasted = event.clipboardData.getData('text').replace(/\D/g, '').slice(0, CODE_LENGTH);
        if (pasted === '') {
            return;
        }

        event.preventDefault();
        const next = Array.from({ length: CODE_LENGTH }, (_, index) => pasted[index] ?? '');
        setDigits(next);
        form.setData('code', next.join(''));
        inputs.current[Math.min(pasted.length, CODE_LENGTH - 1)]?.focus();
    }

    function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
        event.preventDefault();

        if (form.processing) {
            return;
        }

        form.post('/verify-otp', { preserveScroll: true });
    }

    function handleResend() {
        if (cooldown > 0 || resending) {
            return;
        }

        setResending(true);
        router.post(
            '/resend-otp',
            {},
            {
                preserveScroll: true,
                onSuccess: () => setCooldown(60),
                onFinish: () => setResending(false),
            },
        );
    }

    const description =
        purpose === 'LOGIN'
            ? 'Masukkan kode 6 digit yang kami kirim ke email Anda untuk menyelesaikan proses masuk.'
            : 'Masukkan kode 6 digit yang kami kirim ke email Anda untuk mengaktifkan akun Larisa.';

    return (
        <div className="bg-surface-container-low text-on-surface antialiased min-h-screen flex items-center justify-center p-4 sm:p-6">
            <main className="w-full max-w-[440px] bg-surface-container-lowest rounded-xl border border-outline-variant p-7 sm:p-8 shadow-sm">
                <div className="flex items-center gap-2.5 mb-6">
                    <div className="w-9 h-9 rounded-lg bg-primary-container text-on-primary flex items-center justify-center">
                        <span className="material-symbols-outlined text-[20px]">eco</span>
                    </div>
                    <span className="font-headline-md text-headline-md font-bold tracking-tight text-on-surface">
                        Larisa
                    </span>
                </div>

                <div className="mb-6">
                    <h1 className="font-headline-md text-headline-md text-on-surface">Verifikasi Email</h1>
                    <p className="font-body-md text-body-md text-on-surface-variant mt-1.5">{description}</p>
                    <p className="font-label-lg text-label-lg text-on-surface mt-2 break-all">{email}</p>
                </div>

                {status !== null && (
                    <div
                        className="mb-4 rounded-lg border border-primary-fixed-dim bg-primary-fixed/40 px-3.5 py-3 font-body-sm text-body-sm text-on-primary-fixed-variant"
                        role="status"
                    >
                        {status}
                    </div>
                )}

                <form className="space-y-4" onSubmit={handleSubmit}>
                    <div className="flex items-center justify-between gap-2">
                        {digits.map((digit, index) => (
                            <input
                                key={index}
                                ref={(element) => {
                                    inputs.current[index] = element;
                                }}
                                aria-label={`Digit ${index + 1}`}
                                autoComplete={index === 0 ? 'one-time-code' : 'off'}
                                className="w-12 h-12 text-center rounded-lg bg-surface-container-lowest border border-outline-variant text-on-surface font-headline-sm text-headline-sm tabular-nums focus:outline-none focus:border-primary-container focus:ring-2 focus:ring-primary-container/15 transition-colors"
                                id={`otp-${index}`}
                                inputMode="numeric"
                                maxLength={1}
                                name={`otp-${index}`}
                                type="text"
                                value={digit}
                                onChange={(event) => setDigit(index, event.target.value)}
                                onKeyDown={(event) => handleKeyDown(index, event)}
                                onPaste={handlePaste}
                            />
                        ))}
                    </div>

                    {(error !== null || flashError !== null) && (
                        <div
                            className="rounded-lg border border-error/40 bg-error-container px-3 py-2 font-body-sm text-body-sm text-on-error-container"
                            role="alert"
                        >
                            {error ?? flashError}
                        </div>
                    )}

                    <button
                        className="w-full h-11 rounded-lg bg-primary-container hover:bg-primary text-on-primary font-label-lg text-label-lg font-semibold transition-colors duration-150 flex items-center justify-center gap-2 disabled:opacity-70"
                        disabled={form.processing || form.data.code.length !== CODE_LENGTH}
                        type="submit"
                    >
                        {form.processing ? 'Memverifikasi...' : 'Verifikasi Email'}
                    </button>
                </form>

                <div className="mt-4 flex flex-col items-center gap-2">
                    <button
                        className="font-label-lg text-label-lg text-secondary hover:underline disabled:text-on-surface-variant disabled:no-underline disabled:cursor-not-allowed"
                        disabled={cooldown > 0 || resending}
                        type="button"
                        onClick={handleResend}
                    >
                        {cooldown > 0 ? `Kirim ulang kode dalam ${cooldown} detik` : 'Kirim ulang kode OTP'}
                    </button>
                </div>

                <div className="mt-6 pt-5 border-t border-outline-variant/60 text-center">
                    <Link className="font-label-lg text-label-lg text-secondary hover:underline" href="/login">
                        Kembali ke halaman masuk
                    </Link>
                </div>
            </main>
        </div>
    );
}

