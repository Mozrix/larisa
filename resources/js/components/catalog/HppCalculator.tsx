import { useState } from 'react';
import { formatRupiah } from '@/shared/lib/format';
import type { RawMaterial } from '@/shared/lib/types';

type Props = { materials: RawMaterial[]; onCreate?: (cost: number, price: number) => void };
const input =
    'mt-2 block rounded-lg border border-outline-variant bg-surface-container-lowest p-3 w-full min-w-0 text-on-surface';
const empty = { name: '', amount: '' };

export default function HppCalculator({ materials, onCreate }: Props) {
    const [rows, setRows] = useState([empty]);
    const [portions, setPortions] = useState('1');
    const [margin, setMargin] = useState(40);
    const total = rows.reduce((sum, row) => sum + Number(row.amount), 0);
    const count = Number(portions);
    const valid = Number.isInteger(count) && count > 0 && count <= 99999;
    const cost = valid ? Math.ceil(total / count) : 0;
    const price = Math.ceil((cost * 100) / (100 - margin));
    function update(index: number, patch: Partial<typeof empty>) {
        setRows(rows.map((row, i) => (i === index ? { ...row, ...patch } : row)));
    }
    return (
        <div className="grid gap-5 xl:grid-cols-[1.5fr_1fr] text-sm items-start">
            <section className="rounded-2xl bg-surface-container-lowest p-5 sm:p-6 border border-outline-variant">
                <h2 className="font-headline-sm text-headline-sm">Biaya satu resep</h2>
                <p className="mt-1 mb-5 text-on-surface-variant">
                    Masukkan biaya bahan yang dipakai, termasuk kemasan.
                </p>
                <datalist id="bahan-hpp">
                    {materials.map((m) => (
                        <option key={m.id} value={m.name} />
                    ))}
                </datalist>
                {rows.map((row, i) => (
                    <div key={i} className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] gap-2 mb-3 items-end">
                        <label>
                            Bahan
                            <input
                                list="bahan-hpp"
                                className={input}
                                value={row.name}
                                placeholder="Susu"
                                onChange={(e) => update(i, { name: e.target.value })}
                            />
                        </label>
                        <label>
                            Biaya (Rp)
                            <input
                                className={input}
                                inputMode="numeric"
                                value={row.amount ? Number(row.amount).toLocaleString('id-ID') : ''}
                                placeholder="0"
                                onChange={(e) => update(i, { amount: e.target.value.replace(/\D/g, '').slice(0, 10) })}
                            />
                        </label>
                        <button
                            className="p-2 h-11 text-error hover:bg-error-container rounded-lg"
                            type="button"
                            aria-label={'Hapus bahan ' + (i + 1)}
                            onClick={() => setRows(rows.length === 1 ? [empty] : rows.filter((_, n) => n !== i))}
                        >
                            <span className="material-symbols-outlined">delete</span>
                        </button>
                    </div>
                ))}
                <button
                    className="text-primary font-semibold py-2"
                    type="button"
                    onClick={() => setRows([...rows, empty])}
                >
                    + Tambah bahan
                </button>
                <div className="border-t border-outline-variant pt-5 mt-4 grid sm:grid-cols-2 gap-5">
                    <label>
                        Jumlah porsi
                        <input
                            className={input}
                            value={portions}
                            type="number"
                            min="1"
                            max="99999"
                            onChange={(e) => setPortions(e.target.value)}
                        />
                        {!valid && <span className="text-error">Isi 1–99.999 porsi utuh.</span>}
                    </label>
                    <label>
                        Margin laba <strong>{margin}%</strong>
                        <input
                            type="range"
                            min="0"
                            max="90"
                            value={margin}
                            className="w-full mt-5 accent-primary-container"
                            onChange={(e) => setMargin(Number(e.target.value))}
                        />
                    </label>
                </div>
            </section>
            <section className="bg-primary-container text-on-primary rounded-2xl p-6 space-y-4">
                <div aria-live="polite">
                    <div className="flex justify-between gap-2">
                        Total biaya <strong>{formatRupiah(total)}</strong>
                    </div>
                    <div className="mt-5 border-t border-white/20 pt-5">HPP per porsi</div>
                    <p className="text-3xl font-bold mt-1 text-primary-fixed">{cost ? formatRupiah(cost) : '—'}</p>
                    <p className="mt-5">Harga jual sebelum pajak</p>
                    <p className="text-xl font-semibold">{cost ? formatRupiah(price) : '—'}</p>
                </div>
                {onCreate && (
                    <button
                        type="button"
                        className="rounded-lg bg-primary-fixed text-on-primary-fixed p-3 font-semibold w-full disabled:opacity-50"
                        disabled={!cost}
                        onClick={() => onCreate(cost, price)}
                    >
                        Gunakan untuk produk baru
                    </button>
                )}
            </section>
        </div>
    );
}
