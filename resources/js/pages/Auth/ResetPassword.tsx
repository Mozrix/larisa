import { useState } from 'react';
import { Link, useForm } from '@inertiajs/react';

type Props = {
    valid: boolean;
    full_name?: string;
};

// ResetPassword is where an owner sets a new password from the self-service
// link mailed to their address. A dead, used, or superseded link renders the
// expired panel instead of the form, so the user learns that before typing.
export default function ResetPassword({ valid, full_name }: Props) {
    const [showPassword, setShowPassword] = useState(false);
    const form = useForm({ password: '', password_confirmation: '' });

    const fieldErrors = form.errors as Record<string, string | undefined>;
    const error = fieldErrors.token ?? form.errors.password ?? form.errors.password_confirmation ?? null;

    function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
        event.preventDefault();

        if (form.processing) {
            return;
        }

        form.post('/reset-password');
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

                {valid ? (
                    <ResetForm
                        fullName={full_name}
                        error={error}
                        processing={form.processing}
                        password={form.data.password}
                        confirmation={form.data.password_confirmation}
                        showPassword={showPassword}
                        onToggleShow={() => setShowPassword((value) => !value)}
                        onPassword={(value) => form.setData('password', value)}
                        onConfirmation={(value) => form.setData('password_confirmation', value)}
                        onSubmit={handleSubmit}
                    />
                ) : (
                    <div className="flex items-start gap-3 rounded-lg border border-error/40 bg-error-container px-3.5 py-3">
                        <span className="material-symbols-outlined text-on-error-container text-[20px] shrink-0">
                            link_off
                        </span>
                        <p className="font-body-sm text-body-sm text-on-error-container">
                            Tautan reset tidak valid, sudah dipakai, atau sudah kedaluwarsa.{' '}
                            <Link className="font-semibold underline" href="/forgot-password">
                                Minta tautan baru
                            </Link>
                            .
                        </p>
                    </div>
                )}

                <div className="mt-6 pt-5 border-t border-outline-variant/60 text-center">
                    <Link className="font-label-lg text-label-lg text-secondary hover:underline" href="/login">
                        Kembali ke halaman masuk
                    </Link>
                </div>
            </main>
        </div>
    );

type ResetFormProps = {
    fullName: string | undefined;
    error: string | null;
    processing: boolean;
    password: string;
    confirmation: string;
    showPassword: boolean;
    onToggleShow: () => void;
    onPassword: (value: string) => void;
    onConfirmation: (value: string) => void;
    onSubmit: (event: React.FormEvent<HTMLFormElement>) => void;
};

function ResetForm({
    fullName,
    error,
    processing,
    password,
    confirmation,
    showPassword,
    onToggleShow,
    onPassword,
    onConfirmation,
    onSubmit,
}: ResetFormProps) {
    return (
        <>
            <div className="mb-6">
                <h1 className="font-headline-md text-headline-md text-on-surface">Buat Kata Sandi Baru</h1>
                <p className="font-body-md text-body-md text-on-surface-variant mt-1.5">
                    {fullName !== undefined && fullName !== ''
                        ? `Halo ${fullName}, pilih kata sandi baru untuk akun usaha Anda.`
                        : 'Pilih kata sandi baru untuk akun usaha Anda.'}
                </p>
            </div>
            <form className="space-y-4" onSubmit={onSubmit}>
                <div className="space-y-1.5">
                    <label className="block font-label-lg text-label-lg text-on-surface" htmlFor="new-password">
                        Kata Sandi Baru
                    </label>
                    <div className="relative">
                        <input
                            autoComplete="new-password"
                            className="w-full h-10 pl-3 pr-10 rounded-lg bg-surface-container-lowest border border-outline-variant text-on-surface placeholder:text-outline font-body-md text-body-md focus:outline-none focus:border-primary-container focus:ring-2 focus:ring-primary-container/15 transition-colors"
                            id="new-password"
                            minLength={8}
                            placeholder="Minimal 8 karakter"
                            required
                            type={showPassword ? 'text' : 'password'}
                            value={password}
                            onChange={(event) => onPassword(event.target.value)}
                        />
                        <button
                            aria-label="Tampilkan kata sandi"
                            className="absolute inset-y-0 right-0 px-3 flex items-center text-on-surface-variant hover:text-on-surface transition-colors"
                            type="button"
                            onClick={onToggleShow}
                        >
                            <span className="material-symbols-outlined text-[18px]">
                                {showPassword ? 'visibility_off' : 'visibility'}
                            </span>
                        </button>
                    </div>
                </div>
                <div className="space-y-1.5">
                    <label
                        className="block font-label-lg text-label-lg text-on-surface"
                        htmlFor="confirm-new-password"
                    >
                        Konfirmasi Kata Sandi Baru
                    </label>
                    <input
                        autoComplete="new-password"
                        className="w-full h-10 px-3 rounded-lg bg-surface-container-lowest border border-outline-variant text-on-surface placeholder:text-outline font-body-md text-body-md focus:outline-none focus:border-primary-container focus:ring-2 focus:ring-primary-container/15 transition-colors"
                        id="confirm-new-password"
                        minLength={8}
                        placeholder="Ulangi kata sandi baru"
                        required
                        type={showPassword ? 'text' : 'password'}
                        value={confirmation}
                        onChange={(event) => onConfirmation(event.target.value)}
                    />
                </div>
                <p className="font-body-sm text-body-sm text-on-surface-variant">
                    Semua sesi aktif pada akun ini akan keluar otomatis setelah kata sandi diganti.
                </p>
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
                    disabled={processing}
                    type="submit"
                >
                    {processing ? 'Menyimpan...' : 'Simpan Kata Sandi Baru'}
                </button>
            </form>
        </>
    );
}

}
