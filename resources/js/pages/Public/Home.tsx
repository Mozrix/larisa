import { useState } from 'react';
import { Link } from '@inertiajs/react';
import '@/../css/landing.css';

function Icon({ name }: { name: string }) {
    return (
        <span aria-hidden="true" className="material-symbols-outlined">
            {name}
        </span>
    );
}
const proFeatures = [
    'Kasir POS Dine-in & Takeaway',
    'Gudang Bahan Baku & Potong Stok Resep',
    'Kelola menu, Kalkulator HPP & Pajak',
    'Cetak Struk Thermal 58mm/80mm',
    'Laporan Keuangan Internal',
];

const premiumFeatures = [
    'Semua Fitur Lengkap Paket Pro',
    'Tarik Pesanan GoFood, GrabFood, & ShopeeFood Real-Time',
    'Gabung Riwayat Pesanan Offline & Online',
    'Pemisahan Otomatis Komisi & Subsidi Promo',
    'Peringatan Stok Kritis & Rekap Tutup Toko',
];

const links = [
    ['kenapa-larisa', 'Cerita Kami'],
    ['cara-kerja', 'Solusi'],
    ['harga-paket', 'Paket'],
    ['bantuan-setup', 'Kerja Sama'],
];
const solutions = [
    [
        'point_of_sale',
        'Catat pesanan di satu kasir',
        'Pilih menu untuk makan di tempat atau dibawa pulang, terima pembayaran, lalu cetak struk.',
    ],
    [
        'inventory_2',
        'Pantau stok sesuai resep',
        'Setiap gelas kopi yang terjual otomatis mengurangi stok biji kopi dan susu sesuai takaran resep.',
    ],
    [
        'monitoring',
        'Lihat laba setiap hari',
        'Cek hasil penjualan setelah biaya bahan, pajak, dan komisi aplikasi pengantaran diperhitungkan.',
    ],
];
const format = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 });
function Logo() {
    return (
        <a className="lr-logo" href="#beranda">
            <svg width="39" height="39" viewBox="0 0 40 40" aria-hidden="true">
                <rect width="40" height="40" rx="8" fill="#087755" />
                <path
                    d="M10 29h20M10 23l7-8 5 5 8-10m-7 0h7v7"
                    fill="none"
                    stroke="white"
                    strokeWidth="3"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                />
            </svg>
            Larisa
        </a>
    );
}
function Calculator() {
    const [cost, setCost] = useState('15000');
    const [tax, setTax] = useState('10');
    const [margin, setMargin] = useState(40);
    const base = Number(cost) / (1 - margin / 100);
    const valid = Number(cost) > 0 && tax !== '' && Number(tax) >= 0 && Number(tax) <= 100;
    return (
        <div className="lr-paper" id="demo-kasir">
            <svg
                className="lr-rays"
                viewBox="0 0 70 70"
                fill="none"
                stroke="#ffb91f"
                strokeWidth="7"
                strokeLinecap="round"
                aria-hidden="true"
            >
                <path d="M8 35L18 7M27 44L53 18M36 61L64 54" />
            </svg>
            <div className="lr-row">
                <h2>
                    <Icon name="calculate" />
                    Kalkulator harga jual
                </h2>
                <button
                    type="button"
                    aria-label="Atur ulang kalkulator"
                    title="Atur ulang"
                    onClick={() => {
                        setCost('15000');
                        setTax('10');
                        setMargin(40);
                    }}
                >
                    <Icon name="restart_alt" />
                </button>
            </div>
            <div className="lr-fields">
                <label>
                    HPP per porsi
                    <span>
                        Rp
                        <input
                            inputMode="numeric"
                            value={cost ? format.format(Number(cost)) : ''}
                            placeholder="0"
                            onChange={(e) => setCost(e.target.value.replace(/\D/g, '').slice(0, 10))}
                        />
                    </span>
                </label>
                <label>
                    Pajak
                    <span>
                        <input
                            type="number"
                            min="0"
                            max="100"
                            step="any"
                            value={tax}
                            onChange={(e) => setTax(e.target.value)}
                        />
                        %
                    </span>
                </label>
            </div>
            <label className="lr-margin">
                <span className="lr-row">
                    Target margin laba<strong>{margin}%</strong>
                </span>
                <input
                    type="range"
                    min="0"
                    max="90"
                    value={margin}
                    onChange={(e) => setMargin(Number(e.target.value))}
                    style={{ background: 'linear-gradient(to right,#087755 ' + margin / 0.9 + '%,#dbe9e3 0)' }}
                />
            </label>
            <div className="lr-total" aria-live="polite">
                <span>Harga jual termasuk pajak</span>
                <strong>{valid ? 'Rp ' + format.format(base * (1 + Number(tax) / 100)) : '—'}</strong>
                <small>
                    {valid
                        ? 'Laba kotor per porsi Rp ' + format.format(base - Number(cost))
                        : Number(cost) > 0
                          ? 'Isi pajak antara 0 dan 100%.'
                          : 'Isi HPP lebih dari Rp 0.'}
                </small>
            </div>
            <details>
                <summary>Cara hitung harga jual</summary>HPP (harga pokok produksi) dibagi (1 − margin), lalu ditambah
                pajak dari harga sebelum pajak. Simulasi ini belum termasuk komisi aplikasi.
            </details>
        </div>
    );
}
function Partnership() {
    return (
        <form
            className="lr-form"
            onSubmit={(event) => {
                event.preventDefault();
                const data = new FormData(event.currentTarget);
                const field = (key: string) => {
                    const value = data.get(key);
                    return typeof value === 'string' ? value.trim() : '';
                };
                const message =
                    'Halo Larisa, saya ' +
                    field('nama') +
                    ' dari ' +
                    field('usaha') +
                    '. Saya ingin membahas kerja sama.\n' +
                    field('pesan');
                window.open(
                    'https://wa.me/6281234567890?text=' + encodeURIComponent(message),
                    '_blank',
                    'noopener,noreferrer',
                );
            }}
        >
            <label>
                Nama lengkap
                <input required pattern=".*\S.*" maxLength={80} name="nama" autoComplete="name" />
            </label>
            <label>
                Nama usaha
                <input required pattern=".*\S.*" maxLength={100} name="usaha" autoComplete="organization" />
            </label>
            <label>
                Pesan
                <textarea
                    required
                    maxLength={600}
                    name="pesan"
                    rows={3}
                    placeholder="Ceritakan rencana kerja sama Anda"
                />
            </label>
            <button className="lr-btn">
                Lanjut ke WhatsApp <Icon name="open_in_new" />
            </button>
        </form>
    );
}
export default function Home() {
    const [open, setOpen] = useState(false);
    return (
        <div id="beranda" className="lr">
            <header>
                <div className="lr-wrap lr-row">
                    <Logo />
                    <nav className={open ? 'is-open' : ''}>
                        {links.map(([id, name]) => (
                            <a key={id} href={'#' + id} onClick={() => setOpen(false)}>
                                {name}
                            </a>
                        ))}
                    </nav>
                    <div className="lr-actions">
                        <Link href="/login">Masuk</Link>
                        <Link className="lr-btn" href="/register">
                            Coba Gratis
                        </Link>
                        <button aria-label="Menu navigasi" aria-expanded={open} onClick={() => setOpen(!open)}>
                            <Icon name={open ? 'close' : 'menu'} />
                        </button>
                    </div>
                </div>
            </header>
            <main>
                <section className="lr-hero">
                    <div className="lr-wrap lr-split">
                        <div>
                            <span className="lr-tag">
                                <Icon name="local_offer" />
                                Gratis 14 hari + bantuan setup menu
                            </span>
                            <h1>
                                Jualan ramai,
                                <br />
                                untungnya
                                <br />
                                <span>berapa?</span>
                            </h1>
                            <p>
                                Hitung harga jual dari modal, margin, dan pajak. Larisa bantu kelola kasir, stok bahan,
                                sampai laba harian usaha kuliner Anda.
                            </p>
                            <div className="lr-actions">
                                <Link className="lr-btn" href="/register">
                                    Coba Gratis 14 Hari <Icon name="arrow_forward" />
                                </Link>
                                <a href="#harga-paket">Lihat Paket</a>
                            </div>
                        </div>
                        <Calculator />
                    </div>
                </section>
                <section id="kenapa-larisa" className="lr-wrap lr-space">
                    <h2>Cerita di balik Larisa</h2>
                    <div className="lr-story">
                        <article>
                            <img
                                src="/kedai-larisa.svg"
                                width="550"
                                height="350"
                                alt="Kedai kopi Larisa sebelum buka"
                            />
                            <div>
                                <strong>07.00 · Buka kedai</strong>
                                <h3>Berapa modal segelas kopi?</h3>
                                <p>
                                    Pagi ini harga susu naik. Harga di papan menu masih sama. Sebelum pelanggan pertama
                                    datang, pemilik kedai perlu tahu apakah segelas kopi susu masih memberi cukup
                                    untung.
                                </p>
                            </div>
                        </article>
                        <article>
                            <div className="lr-scene">
                                <div className="lr-slip">
                                    <Icon name="receipt_long" />
                                    <b>Pesanan #042</b>
                                    <span>
                                        2 kopi susu <strong>Rp 50.000</strong>
                                    </span>
                                    <span>
                                        Biaya bahan <strong>Rp 30.000</strong>
                                    </span>
                                    <span>
                                        Laba kotor <strong>Rp 20.000</strong>
                                    </span>
                                </div>
                            </div>
                            <div>
                                <strong>12.30 · Jam makan siang</strong>
                                <h3>Antrean panjang, nota menumpuk</h3>
                                <p>
                                    Dua kopi susu untuk meja empat. Tiga lagi untuk dibawa pulang. Di tengah ramai
                                    pesanan, siapa yang sempat mencatat setiap takaran susu dan biji kopi yang terpakai?
                                </p>
                            </div>
                        </article>
                        <article>
                            <div className="lr-scene">
                                <div className="lr-slip">
                                    <Icon name="local_cafe" />
                                    <b>100 gelas terjual</b>
                                    <span>
                                        Penjualan <strong>Rp 2.500.000</strong>
                                    </span>
                                    <span>
                                        Biaya bahan <strong>Rp 1.500.000</strong>
                                    </span>
                                    <span>
                                        Laba kotor <strong>Rp 1.000.000</strong>
                                    </span>
                                </div>
                            </div>
                            <div>
                                <strong>21.00 · Tutup kedai</strong>
                                <h3>Seratus gelas terjual. Berapa yang tersisa?</h3>
                                <p>
                                    Itulah pertanyaan yang mengawali Larisa. Dengan menghubungkan resep dan transaksi
                                    kasir, Larisa membantu pemilik kedai melihat biaya bahan dan laba kotor tanpa
                                    menghitung ulang tumpukan nota.
                                </p>
                            </div>
                        </article>
                    </div>
                </section>
                <section className="lr-tint" id="cara-kerja">
                    <div className="lr-wrap lr-space">
                        <h2>Pakai Larisa, dari buka sampai tutup kedai</h2>
                        <div className="lr-demo">
                            {solutions.map(([icon, title, desc], i) => (
                                <article key={title}>
                                    <div>
                                        <Icon name={icon} />
                                        <h3>{title}</h3>
                                        <p>{desc}</p>
                                    </div>
                                    <div className="lr-sample">
                                        <strong>{['Pesanan meja 4', 'Susu segar', 'Laba kotor'][i]}</strong>
                                        <b>{['2 kopi susu', '4.600 ml', 'Rp 20.000'][i]}</b>
                                        <div aria-hidden="true">
                                            <i />
                                        </div>
                                        <span>
                                            {
                                                [
                                                    'Rp 50.000 dibayar di kasir',
                                                    '5 liter dikurangi 400 ml untuk dua gelas',
                                                    'Rp 50.000 penjualan − Rp 30.000 bahan',
                                                ][i]
                                            }
                                        </span>
                                    </div>
                                </article>
                            ))}
                        </div>
                    </div>
                </section>
                <section className="lr-wrap lr-space" id="harga-paket">
                    <h2>Pilih paket untuk usaha Anda</h2>
                    <div className="lr-plans">
                        {[proFeatures, premiumFeatures].map((items, i) => (
                            <article key={items[0]}>
                                <h3>Larisa {i ? 'Premium' : 'Pro'}</h3>
                                <p>
                                    <b>Rp {i ? '80' : '30'}.000</b> / bulan
                                </p>
                                <ul>
                                    {items.map((item) => (
                                        <li key={item}>
                                            <Icon name="check_circle" />
                                            {item}
                                        </li>
                                    ))}
                                </ul>
                                <Link className="lr-btn" href="/register">
                                    Coba Gratis 14 Hari
                                </Link>
                            </article>
                        ))}
                    </div>
                </section>
                <section className="lr-partner" id="bantuan-setup">
                    <div className="lr-wrap lr-space lr-split">
                        <div>
                            <span className="lr-tag">
                                <Icon name="handshake" />
                                Kemitraan Larisa
                            </span>
                            <h2>Mari bekerja sama</h2>
                            <p>
                                Dari kelas kecil untuk pelaku UMKM sampai persiapan buka cabang, ceritakan apa yang Anda
                                rencanakan.
                            </p>
                            <ul>
                                <li>
                                    <Icon name="groups" />
                                    Workshop untuk komunitas kuliner
                                </li>
                                <li>
                                    <Icon name="storefront" />
                                    Pendampingan kasir untuk beberapa gerai
                                </li>
                                <li>
                                    <Icon name="menu_book" />
                                    Bantuan menyiapkan menu dan resep
                                </li>
                            </ul>
                        </div>
                        <Partnership />
                    </div>
                </section>
            </main>
            <footer className="lr-wrap">
                <div className="lr-columns">
                    <div>
                        <Logo />
                        <p>Kasir, stok, dan laporan laba untuk usaha kuliner Indonesia.</p>
                    </div>
                    <div>
                        <strong>Jelajahi</strong>
                        {links.map(([id, name]) => (
                            <a key={id} href={'#' + id}>
                                {name}
                            </a>
                        ))}
                    </div>
                    <div>
                        <strong>Hubungi kami</strong>
                        <a href="mailto:halo@larisa.example">halo@larisa.example</a>
                        <a href="tel:+6281234567890">+62 812 3456 7890</a>
                        <span>Senin–Jumat, 09.00–17.00 WIB</span>
                    </div>
                    <div>
                        <strong>CV Larisa Karya Nusantara</strong>
                        <address>
                            Jl. Kedai Kopi No. 12
                            <br />
                            Tanjung Karang Pusat
                            <br />
                            Bandar Lampung, Lampung 35111
                        </address>
                    </div>
                </div>
                <div className="lr-row">
                    <span>© {new Date().getFullYear()} CV Larisa Karya Nusantara</span>
                    <a href="#beranda">Kembali ke atas ↑</a>
                </div>
            </footer>
        </div>
    );
}
