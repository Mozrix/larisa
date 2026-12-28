import { Link } from '@inertiajs/react';

export default function AuthNav({ current }: { current: 'login' | 'register' }) {
    return (
        <nav aria-label="Akses akun" className="auth-nav grid grid-cols-2 text-center font-label-lg text-label-lg">
            <Link href="/login" aria-current={current === 'login' ? 'page' : undefined}>
                Masuk
            </Link>
            <Link href="/register" aria-current={current === 'register' ? 'page' : undefined}>
                Daftar
            </Link>
        </nav>
    );
}
