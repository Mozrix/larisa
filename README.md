<div align="center">
  <img src="public/kedai-larisa.svg" alt="Ilustrasi kedai kopi Larisa" width="360">
  <h1>Larisa</h1>
  <p><strong>Laba Riil Usaha</strong></p>
  <p>Kasir, stok bahan, dan laporan laba untuk usaha kuliner Indonesia.</p>
  <p>
    <a href="#satu-pesanan-di-larisa">Contoh transaksi</a> ·
    <a href="#jalankan-secara-lokal">Instalasi</a> ·
    <a href="#coba-alur-kasir">Demo kasir</a> ·
    <a href="docs/API_CONTRACT.md">API terminal</a> ·
    <a href="#struktur-proyek">Struktur proyek</a>
  </p>
</div>

---

## Satu pesanan di Larisa

**Dua gelas kopi susu aren terjual. Berapa yang tersisa untuk kedai?**

Di [kedai demo](database/seeders/seeders.go), satu gelas Kopsuren dijual seharga Rp18.000 dengan harga pokok penjualan (HPP) Rp6.500. Saat kasir menyelesaikan pesanan, resep menentukan berapa banyak bahan yang keluar dari gudang.

| Catatan kedai | Per gelas | Dua gelas |
| --- | ---: | ---: |
| Omzet | Rp18.000 | Rp36.000 |
| HPP | Rp6.500 | Rp13.000 |
| **Laba kotor** | **Rp11.500** | **Rp23.000** |
| Espresso | 150 ml | 300 ml |
| Susu UHT | 100 ml | 200 ml |
| Gula aren cair | 30 ml | 60 ml |

Rp23.000 adalah laba kotor sebelum potongan lain. Untuk melihat laba bersih dalam [laporan Larisa](services/finance.go), gunakan penerimaan bersih setelah potongan kanal, lalu kurangi HPP dan PPh final. Biaya operasional seperti sewa dan gaji belum masuk dalam rumus ini.

## Siapa yang memakai Larisa?

| Pengguna | Pintu masuk | Yang bisa dilakukan |
| --- | --- | --- |
| Calon pemilik | `/` | Simulasikan harga jual dari HPP, target margin, dan pajak. |
| Pemilik toko | `/dashboard` | Kelola menu, hitung HPP, pantau stok, atur akses kasir, dan ekspor laporan keuangan. |
| Kasir | `/pos/terminal` | Masuk ke shift dengan PIN, pilih meja atau pesanan bawa pulang, terima pembayaran, dan cetak struk. |
| Super Admin | `/admin/dashboard` | Pantau pertumbuhan toko, kelola langganan, tinjau sesi pengguna, dan baca log keamanan. |

Setiap toko memiliki data operasional sendiri. Fitur yang tersedia mengikuti peran pengguna dan paket toko. Daftar halaman dan aturan aksesnya ada di [rute web](routes/web.go).

## Jalankan secara lokal

Larisa memakai **Laravel for Go**, **PostgreSQL**, **Inertia**, **React**, **TypeScript**, dan **Tailwind CSS**. Jalankan perintah berikut dari direktori utama proyek.

### 1. Siapkan lingkungan

| Kebutuhan | Versi atau konfigurasi |
| --- | --- |
| Go | 1.27 sesuai [go.mod](go.mod) |
| Node.js dan npm | Disarankan Node.js 24.11+ pada seri 24. Lihat [package.json](package.json) untuk rentang versi lengkap. |
| PostgreSQL | Server aktif, database lokal kosong, dan pengguna yang berhak membuat tabel. |

```sh
go mod download
npm ci
```

Untuk instalasi baru, jalankan perintah berikut agar Laravel membuat `.env` dari [contoh konfigurasi](.env.example) dan mengisi `APP_KEY`. Lewati langkah ini jika kunci aplikasi sudah tersedia.

```sh
go run . key:generate
```

### 2. Hubungkan database

Buat database lokal bernama `larisa` lewat klien PostgreSQL atau perintah berikut jika utilitas `createdb` tersedia.

```sh
createdb larisa
```

Sesuaikan baris berikut di `.env`. Ganti `USER` dan `PASSWORD` dengan kredensial PostgreSQL lokal. Pertahankan `APP_KEY` yang sudah dibuat.

```dotenv
APP_NAME=Larisa
APP_ENV=local
APP_URL=http://localhost:8000
DATABASE_URL=postgres://USER:PASSWORD@127.0.0.1:5432/larisa
MAIL_MAILER=log
```

> [!IMPORTANT]
> Pastikan `DATABASE_URL` menunjuk ke database pengembangan sebelum menjalankan migrasi atau mengisi data demo. Simpan kredensial dan kunci aplikasi di `.env` lokal.

### 3. Buat tabel dan jalankan aplikasi

```sh
go run . migrate
```

Untuk mencoba kedai contoh, isi database **lokal** dengan data demo. Langkah ini opsional.

```sh
go run . db:seed
```

Mulai server pengembangan.

```sh
npm run dev
```

Perintah ini menjalankan server Go, pekerja antrean, dan Vite. Buka [Larisa](http://localhost:8000) atau periksa [status server](http://localhost:8000/up).

### 4. Pilih cara masuk

- **Toko baru** — Buka [pendaftaran](http://localhost:8000/register) dan ikuti verifikasi email. Dengan `MAIL_MAILER=log`, cari pesan verifikasi di log aplikasi lokal.
- **Kedai demo** — Setelah menjalankan seeder, buka [halaman masuk](http://localhost:8000/login) dengan akun pemilik `owner@larisa.test`. Kata sandi bawaan [factory pengguna](database/factories/user.go) adalah `password`. Gunakan akun ini hanya di lingkungan lokal yang terisolasi.

## Coba alur kasir

1. Buka [Produk](http://localhost:8000/produk) sebagai pemilik. Jika memakai data demo, pastikan Kopsuren muncul di daftar menu.
2. Buka [Akses kasir](http://localhost:8000/kasir), buat akun kasir dengan PIN, lalu buat token terminal untuk toko.
3. Buka [Terminal POS](http://localhost:8000/pos/terminal) di profil browser terpisah agar sesi pemilik tetap tersedia. Hubungkan terminal dengan token toko, lalu masuk menggunakan PIN kasir.
4. Pilih **Makan di tempat**, tentukan nomor meja, dan tambahkan dua gelas Kopsuren. Selesaikan transaksi tunai di lingkungan demo.
5. Kembali ke akun pemilik. Periksa [riwayat pesanan](http://localhost:8000/riwayat), [stok bahan](http://localhost:8000/gudang), dan [laporan keuangan](http://localhost:8000/keuangan). Bandingkan perubahan stok dengan tabel contoh di atas.

> [!TIP]
> Untuk mencoba kalkulator tanpa akun, buka [halaman utama](http://localhost:8000). HPP Rp15.000 dan margin 40% menghasilkan harga sebelum pajak Rp25.000. Dengan pajak 10%, harga jual menjadi **Rp27.500**.

## Perintah pengembangan

[Pengujian fitur](tests/tests.go) memakai `RefreshDatabase`. Laravel membuat salinan database bernomor seperti `larisa_test_1`, sehingga pengguna PostgreSQL untuk pengujian perlu izin membuat database. Gunakan `.env.testing` jika konfigurasi pengujian berbeda dari lingkungan lokal.

| Perintah | Kegunaan |
| --- | --- |
| `go run . route:list` | Periksa rute yang terdaftar. |
| `go test ./...` | Jalankan seluruh pengujian Go. |
| `go test ./tests/feature` | Jalankan pengujian fitur aplikasi. |
| `go vet ./...` | Periksa kode Go secara statis. |
| `npm run types:check` | Periksa tipe TypeScript. |
| `npm run check` | Periksa format dan lint frontend. |
| `npm run build` | Bangun aset frontend untuk produksi. |
| `npm run build:ssr` | Bangun aset browser dan server untuk SSR. |
| `go run . schedule:run` | Jalankan tugas yang jatuh tempo pada menit ini. |

### Email, antrean, dan QRIS

- **Email** — Gunakan SMTP di luar lingkungan lokal. Lihat variabel `SMTP_*` di [.env.example](.env.example). Super admin wajib memakai OTP saat masuk di produksi. `OTP_LOGIN_ENABLED=true` juga mewajibkan OTP untuk pemilik toko.
- **Antrean** — Jika menjalankan server tanpa `npm run dev`, jalankan pekerja antrean secara terpisah dengan `go run . queue:work`.
- **QRIS** — Atur QRIS toko di [Pengaturan](http://localhost:8000/pengaturan). Untuk pemrosesan otomatis tagihan kedaluwarsa, jalankan `schedule:run` setiap menit melalui penjadwal sistem. Lihat [daftar tugas](commands/schedule.go).

Jika reverse proxy berjalan di host Docker yang sama, publikasikan port
aplikasi ke loopback, misalnya `127.0.0.1:3000:8000`. Arahkan trafik publik
melalui reverse proxy dan isi `TRUSTED_PROXIES` hanya dengan alamat proxy
yang digunakan.

## Struktur proyek

| Lokasi | Tanggung jawab |
| --- | --- |
| [bootstrap/app.go](bootstrap/app.go) | Konfigurasi aplikasi, middleware, database, dan layanan. |
| [routes/](routes/) | Rute [web](routes/web.go) dan [API](routes/api.go). |
| [handlers/](handlers/) | Permintaan HTTP, respons JSON, dan halaman Inertia. |
| [actions/](actions/) | Operasi yang mengubah data, termasuk [pemrosesan pesanan](actions/orders.go). |
| [services/](services/) | Kueri, perhitungan, dan data laporan lintas halaman. |
| [models/](models/) dan [database/](database/) | Model, migrasi, factory, dan seeder. |
| [resources/js/pages/](resources/js/pages/) | Halaman publik, autentikasi, pemilik, kasir, dan admin. |
| [resources/js/components/](resources/js/components/) | Komponen antarmuka per fitur. |
| [tests/feature/](tests/feature/) | Pengujian perilaku aplikasi. |

Untuk integrasi terminal dan pengelolaan akun kasir, baca [kontrak API Larisa](docs/API_CONTRACT.md). Endpoint terminal dan akun kasir menggunakan awalan `/api/v1`.

## Lisensi

Lihat [lisensi MIT](LICENSE.md) yang disertakan dalam repositori ini.
