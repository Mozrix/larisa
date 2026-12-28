import { useState } from 'react';
import { Link, useForm, usePage } from '@inertiajs/react';

import type { PageProps } from '@/shared/lib/types';

// ForgotPassword asks for the owner's email and always shows the same generic
// notice, whether or not the address belongs to an account.
export default function ForgotPassword() {
    const form = useForm({ email: '' });
    const { flash } = usePage<PageProps>();
    const status = typeof flash?.status === 'string' ? flash.status : null;
    const error = form.errors.email ?? null;

    function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
        event.preventDefault();

        if (form.processing) {
            return;
        }

        form.post('/forgot-password');
    }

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
                    <h1 className="font-headline-md text-headline-md text-on-surface">Lupa Kata Sandi</h1>
                    <p className="font-body-md text-body-md text-on-surface-variant mt-1.5">
                        Masukkan email akun usaha Anda. Kami kirimkan tautan untuk membuat kata sandi baru.
                    </p>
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
                    <div className="space-y-1.5">
                        <label className="block font-label-lg text-label-lg text-on-surface" htmlFor="email">
                            Email Usaha
                        </label>
                        <input
                            autoComplete="email"
                            className="w-full h-10 px-3 rounded-lg bg-surface-container-lowest border border-outline-variant text-on-surface placeholder:text-outline font-body-md text-body-md focus:outline-none focus:border-primary-container focus:ring-2 focus:ring-primary-container/15 transition-colors"
                            id="email"
                            name="email"
                            placeholder="nama@usahakamu.id"
                            required
                            type="email"
                            value={form.data.email}
                            onChange={(event) => form.setData('email', event.target.value)}
                        />
                    </div>
                    {error !== null && (
                        <div
                            className="rounded-lg border border-error/40 bg-error-container px-3 py-2 font-body-sm text-body-sm text-on-error-container"
                            role="alert"
                        >
                            {error}
                        </div>
                    )}
                    <button
                        className="w-full h-11 rounded-lg bg-primary-container hover:bg-primary text-on-primary font-label-lg text-label-lg font-semibold transition-colors duration-150 flex items-center justify-center gap-2 disabled:opacity-70"
                        disabled={form.processing}
                        type="submit"
                    >
                        {form.processing ? 'Mengirim...' : 'Kirim Tautan Reset'}
                    </button>
                </form>

                <div className="mt-6 pt-5 border-t border-outline-variant/60 text-center">
                    <Link className="font-label-lg text-label-lg text-secondary hover:underline" href="/login">
                        Kembali ke halaman masuk
                    </Link>
                </div>
            </main>
        </div>
    );
}
