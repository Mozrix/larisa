import { useState } from 'react';
import type { FormEvent } from 'react';
import { router } from '@inertiajs/react';

import OwnerLayout from '@/app/layouts/OwnerLayout';
import { channelLabel, formatDecimalRupiah, toNumber } from '@/shared/lib/format';
import type { FinanceDaily, FinanceReport } from '@/shared/lib/types';

type Props = {
    daily: FinanceDaily[];
    filters: {
        from: string;
        to: string;
    };
    // Older payloads sent the whole report; read it too so a stale prop never crashes the page.
    finance?: FinanceReport;
};

const columns = ['Tanggal', 'Omzet', 'Selisih', 'Penerimaan bersih', 'HPP', 'PPh final', 'Laba bersih'];
const rupiah = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 });
function dailyAmounts(day: FinanceDaily) {
    const gross = toNumber(day.gross_sales);
    const payout = toNumber(day.net_payout);
    const cost = toNumber(day.cogs);
    const profit = toNumber(day.net_profit);
    // The daily report deducts HPP and final income tax from the payout.
    return [gross, gross - payout, payout, cost, payout - cost - profit, profit].map((value) =>
        Math.round(value * 100),
    );
}
function exportCsv(days: FinanceDaily[]) {
    const data = days.map((day) => [day.date, ...dailyAmounts(day).map((value) => value / 100)]);
    const csv = [columns, ...data].map((row) => row.join(',')).join('\r\n');
    const url = URL.createObjectURL(new Blob(['\uFEFF', csv], { type: 'text/csv;charset=utf-8' }));
    const link = document.createElement('a');
    link.href = url;
    link.download = 'keuangan-' + days[days.length - 1].date + '_' + days[0].date + '.csv';
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
}
function Amounts({ values }: { values: number[] }) {
    return (
        <>
            {values.map((value, i) => (
                <td
                    key={columns[i + 1]}
                    className={`px-3 py-4 text-right ${i === values.length - 1 ? (value < 0 ? 'font-bold text-error' : 'font-bold text-primary-container') : ''}`}
                >
                    {rupiah.format(value / 100)}
                </td>
            ))}
        </>
    );
}
export default function Lapkeu({ daily, filters, finance }: Props) {
    const [from, setFrom] = useState(filters.from);
    const [to, setTo] = useState(filters.to);

    const rows = daily ?? finance?.daily ?? [];
    const entries = rows.map((day) => ({ date: day.date, amounts: dailyAmounts(day) }));
    const totals = columns.slice(1).map((_, i) => entries.reduce((sum, row) => sum + row.amounts[i], 0));
    const summary = finance?.summary;
    const channels = finance?.channels ?? [];
    const maxChannelGross = Math.max(...channels.map((channel) => toNumber(channel.gross_sales)), 1);

    function applyRange(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();

        router.get('/keuangan', { from, to }, { preserveState: true, preserveScroll: true });
    }

    return (
        <OwnerLayout active="lapkeu" section="Lapkeu" title="Keuangan">
            <div className="flex flex-col xl:flex-row xl:items-end justify-between gap-4">
                <div>
                    <h1 className="font-headline-lg text-headline-lg text-on-surface">Omzet &amp; laba bersih</h1>
                    <p className="font-body-md text-body-md text-on-surface-variant mt-1">
                        {filters.from || filters.to
                            ? `Rentang ${filters.from || 'awal'} s/d ${filters.to || 'hari ini'} • `
                            : 'Semua riwayat • '}
                        {rows.length} hari tercatat
                    </p>
                </div>
                <form className="flex flex-wrap items-end gap-3" onSubmit={applyRange}>
                    <div>
                        <label
                            className="block font-label-md text-label-md text-on-surface-variant mb-1"
                            htmlFor="from"
                        >
                            Dari
                        </label>
                        <input
                            className="h-10 px-3 rounded-lg bg-surface-container-lowest border border-outline-variant font-body-md text-body-md text-on-surface tabular-nums focus:outline-none focus:border-primary-container focus:ring-2 focus:ring-primary-container/15"
                            id="from"
                            type="date"
                            value={from}
                            onChange={(event) => setFrom(event.target.value)}
                        />
                    </div>
                    <div>
                        <label className="block font-label-md text-label-md text-on-surface-variant mb-1" htmlFor="to">
                            Sampai
                        </label>
                        <input
                            className="h-10 px-3 rounded-lg bg-surface-container-lowest border border-outline-variant font-body-md text-body-md text-on-surface tabular-nums focus:outline-none focus:border-primary-container focus:ring-2 focus:ring-primary-container/15"
                            id="to"
                            type="date"
                            value={to}
                            onChange={(event) => setTo(event.target.value)}
                        />
                    </div>
                    <button
                        className="inline-flex items-center gap-2 px-4 py-2.5 rounded-lg bg-primary-container text-on-primary hover:bg-primary font-label-lg text-label-lg transition-colors duration-150 active:scale-[0.98]"
                        type="submit"
                    >
                        <span className="material-symbols-outlined text-[18px]">filter_alt</span>
                        <span>Terapkan</span>
                    </button>
                    <button
                        type="button"
                        disabled={!rows.length}
                        onClick={() => exportCsv(rows)}
                        className="inline-flex h-10 items-center gap-2 rounded-lg border border-primary-container bg-surface-container-lowest px-4 text-sm font-semibold text-primary-container hover:bg-primary-fixed disabled:opacity-50 disabled:cursor-not-allowed"
                    >
                        <span aria-hidden="true" className="material-symbols-outlined">
                            download
                        </span>
                        Ekspor CSV
                    </button>
                </form>
            </div>
            {summary && (
                <section className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-5">
                    <div className="bg-primary-container text-on-primary rounded-card p-5 border border-primary shadow-sm">
                        <p className="font-label-md text-label-md text-primary-fixed-dim">Laba bersih</p>
                        <p className="my-2 font-headline-lg text-headline-lg tabular-nums">
                            {formatDecimalRupiah(summary.net_profit)}
                        </p>
                        <p className="font-body-sm text-body-sm text-on-primary-container">
                            Setelah komisi, HPP, dan PPh
                        </p>
                    </div>
                    <div className="bg-surface-container-lowest rounded-card p-5 border border-outline-variant shadow-sm">
                        <p className="font-label-md text-label-md text-on-surface-variant">Omzet Kotor</p>
                        <p className="my-2 font-headline-lg text-headline-lg text-on-surface tabular-nums">
                            {formatDecimalRupiah(summary.gross_sales)}
                        </p>
                    </div>
                    <div className="bg-surface-container-lowest rounded-card p-5 border border-outline-variant shadow-sm">
                        <p className="font-label-md text-label-md text-on-surface-variant">Penerimaan bersih</p>
                        <p className="my-2 font-headline-lg text-headline-lg text-on-surface tabular-nums">
                            {formatDecimalRupiah(summary.net_payout)}
                        </p>
                    </div>
                    <div className="bg-surface-container-lowest rounded-card p-5 border border-outline-variant shadow-sm">
                        <p className="font-label-md text-label-md text-on-surface-variant">HPP + PPh Final</p>
                        <p className="my-2 font-headline-lg text-headline-lg text-on-surface tabular-nums">
                            {formatDecimalRupiah(toNumber(summary.cogs) + toNumber(summary.pph_final))}
                        </p>
                    </div>
                </section>
            )}
            <section className="flex min-w-0 flex-col gap-6">
                {summary && (
                    <div className="bg-surface-container-lowest rounded-card p-5 border border-outline-variant shadow-sm overflow-x-auto">
                        <h2 className="font-headline-sm text-headline-sm text-on-surface mb-4">Rincian per Kanal</h2>
                        <table className="w-full min-w-[520px] text-left">
                            <thead>
                                <tr className="border-b border-outline-variant/60">
                                    <th className="py-2 font-label-sm text-label-sm text-on-surface-variant uppercase">
                                        Kanal
                                    </th>
                                    <th className="py-2 font-label-sm text-label-sm text-on-surface-variant uppercase text-right">
                                        Pesanan
                                    </th>
                                    <th className="py-2 font-label-sm text-label-sm text-on-surface-variant uppercase text-right">
                                        Omzet
                                    </th>
                                    <th className="py-2 font-label-sm text-label-sm text-on-surface-variant uppercase text-right">
                                        Laba
                                    </th>
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-outline-variant/50">
                                {channels.map((channel) => (
                                    <tr key={channel.channel}>
                                        <td className="py-3 font-body-md text-body-md text-on-surface">
                                            <div className="flex items-center gap-2">
                                                <span className="font-medium">{channelLabel(channel.channel)}</span>
                                                <span className="text-on-surface-variant">
                                                    {Math.round(
                                                        (toNumber(channel.gross_sales) / maxChannelGross) * 100,
                                                    )}
                                                    %
                                                </span>
                                            </div>
                                        </td>
                                        <td className="py-3 text-right font-body-md text-body-md text-on-surface-variant tabular-nums">
                                            {channel.orders}
                                        </td>
                                        <td className="py-3 text-right font-body-md text-body-md text-on-surface-variant tabular-nums">
                                            {formatDecimalRupiah(channel.gross_sales)}
                                        </td>
                                        <td className="py-3 text-right font-body-md text-body-md font-semibold text-primary-container tabular-nums">
                                            {formatDecimalRupiah(channel.net_profit)}
                                        </td>
                                    </tr>
                                ))}
                                {channels.length === 0 && (
                                    <tr>
                                        <td
                                            className="py-6 text-center font-body-sm text-body-sm text-on-surface-variant"
                                            colSpan={4}
                                        >
                                            Belum ada transaksi selesai pada periode ini.
                                        </td>
                                    </tr>
                                )}
                            </tbody>
                        </table>
                    </div>
                )}
                <div className="min-w-0 w-full overflow-hidden rounded-card border border-outline-variant bg-surface-container-lowest shadow-sm">
                    <div className="flex items-center justify-between gap-3 p-5">
                        <h2 className="font-headline-sm text-headline-sm text-on-surface">Rincian harian</h2>
                        <span className="text-xs text-on-surface-variant">Dalam rupiah (Rp)</span>
                    </div>
                    <div className="overflow-x-auto">
                        <table
                            className="w-full whitespace-nowrap text-sm text-on-surface tabular-nums"
                            aria-label="Rincian keuangan harian dalam rupiah"
                        >
                            <thead className="bg-primary-fixed text-primary">
                                <tr>
                                    {columns.map((name, i) => (
                                        <th
                                            key={name}
                                            scope="col"
                                            className={`px-3 py-3 font-semibold ${i === 0 ? 'text-left pl-5' : 'text-right'}`}
                                        >
                                            {name}
                                        </th>
                                    ))}
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-outline-variant/60">
                                {entries.map(({ date, amounts }) => (
                                    <tr className="hover:bg-surface-container-low" key={date}>
                                        <th scope="row" className="text-left font-medium pl-5 pr-3">
                                            {date}
                                        </th>
                                        <Amounts values={amounts} />
                                    </tr>
                                ))}
                                {!entries.length && (
                                    <tr>
                                        <td
                                            className="py-10 text-center text-on-surface-variant"
                                            colSpan={columns.length}
                                        >
                                            Belum ada transaksi pada periode ini.
                                        </td>
                                    </tr>
                                )}
                            </tbody>
                            {entries.length > 0 && (
                                <tfoot className="bg-surface-container-low font-semibold border-t border-outline-variant">
                                    <tr>
                                        <th scope="row" className="pl-5 text-left">
                                            Total
                                        </th>
                                        <Amounts values={totals} />
                                    </tr>
                                </tfoot>
                            )}
                        </table>
                    </div>
                    <p className="px-5 py-4 border-t border-outline-variant/60 text-xs text-on-surface-variant">
                        Selisih = omzet − penerimaan bersih. Laba bersih = penerimaan bersih − HPP − PPh final.
                    </p>
                </div>
            </section>
        </OwnerLayout>
    );
}
