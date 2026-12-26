import React, { useState } from 'react';
import { Head, router } from '@inertiajs/react';
import AppNav from '../../components/AppNav';
import { formatRupiah } from '../../lib/currency';
import { formatTanggalIndonesia } from '../../lib/datetime';
import type { AuthUser } from '../../types/auth';
import type { TransactionRecord } from '../../types/pos';

interface PaymentSummary {
  payment_method: string;
  count: number;
  total: number;
}

interface TopProductSummary {
  product_name: string;
  qty_sold: number;
  revenue: number;
}

interface SalesReport {
  period: string;
  period_label: string;
  start_date: string;
  end_date: string;
  total_transactions: number;
  total_subtotal: number;
  total_discount: number;
  total_revenue: number;
  average_ticket: number;
  by_payment_method: PaymentSummary[];
  top_products: TopProductSummary[];
  transactions: TransactionRecord[];
}

interface ReportsIndexProps {
  report: SalesReport;
  store_name?: string;
  auth_user?: AuthUser;
}

const PERIOD_TABS = [
  { value: 'daily', label: 'Harian' },
  { value: 'weekly', label: 'Mingguan' },
  { value: 'monthly', label: 'Bulanan' },
  { value: 'yearly', label: 'Tahunan' },
];

export default function ReportsIndex({
  report,
  store_name = 'Toko Demokr@sinet',
  auth_user,
}: ReportsIndexProps) {
  const [startDate, setStartDate] = useState(report.start_date ?? '');
  const [endDate, setEndDate] = useState(report.end_date ?? '');

  const selectPeriod = (period: string) => {
    router.get('/reports', { period }, { preserveState: false, replace: true });
  };

  const applyCustomRange = (e: React.FormEvent) => {
    e.preventDefault();
    router.get(
      '/reports',
      {
        start_date: startDate || undefined,
        end_date: endDate || undefined,
      },
      { preserveState: false, replace: true }
    );
  };

  return (
    <>
      <Head title={`Laporan Penjualan — ${store_name}`} />
      <div className="min-h-screen bg-slate-100 print:bg-white">
        <AppNav
          active="reports"
          title="Laporan Penjualan"
          subtitle="Ringkasan omzet, metode pembayaran, produk terlaris, dan ekspor PDF."
          storeName={store_name}
          authUser={auth_user}
          extraActions={
            <button
              type="button"
              onClick={() => window.print()}
              className="rounded-lg bg-slate-900 px-3 py-1.5 text-sm font-semibold text-white hover:bg-slate-800"
            >
              Cetak / Simpan PDF
            </button>
          }
        />

        <main className="mx-auto max-w-6xl space-y-6 p-6 print:max-w-none print:p-4">
          {/* Filter Periode (disembunyikan saat cetak PDF) */}
          <div className="no-print flex flex-wrap items-end justify-between gap-4 rounded-xl border border-slate-200 bg-white p-4">
            <div className="flex flex-wrap gap-2">
              {PERIOD_TABS.map((tab) => (
                <button
                  key={tab.value}
                  type="button"
                  onClick={() => selectPeriod(tab.value)}
                  className={`rounded-lg px-3.5 py-2 text-sm font-medium transition ${
                    report.period === tab.value
                      ? 'bg-slate-900 text-white'
                      : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
                  }`}
                >
                  {tab.label}
                </button>
              ))}
            </div>

            <form onSubmit={applyCustomRange} className="flex flex-wrap items-end gap-2">
              <div>
                <label htmlFor="rep-start" className="mb-1 block text-xs font-medium text-slate-600">
                  Dari
                </label>
                <input
                  id="rep-start"
                  type="date"
                  value={startDate}
                  onChange={(e) => setStartDate(e.target.value)}
                  className="rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm focus:border-slate-500 focus:outline-none"
                />
              </div>
              <div>
                <label htmlFor="rep-end" className="mb-1 block text-xs font-medium text-slate-600">
                  Sampai
                </label>
                <input
                  id="rep-end"
                  type="date"
                  value={endDate}
                  onChange={(e) => setEndDate(e.target.value)}
                  className="rounded-lg border border-slate-300 px-2.5 py-1.5 text-sm focus:border-slate-500 focus:outline-none"
                />
              </div>
              <button
                type="submit"
                className="rounded-lg border border-slate-300 bg-white px-3 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-50"
              >
                Terapkan
              </button>
            </form>
          </div>

          {/* Header Laporan untuk Cetak PDF */}
          <div className="rounded-xl border border-slate-200 bg-white p-5 print:border-slate-300">
            <div className="flex flex-wrap items-start justify-between gap-2 border-b border-slate-200 pb-4">
              <div>
                <p className="text-xs font-bold uppercase tracking-wider text-slate-500">{store_name}</p>
                <h2 className="text-xl font-bold text-slate-900">Laporan Penjualan — {report.period_label}</h2>
                <p className="text-xs text-slate-600">
                  Periode: {report.start_date} s/d {report.end_date}
                </p>
              </div>
              <div className="text-right text-xs text-slate-500">
                <p>Dicetak oleh: {auth_user?.name ?? 'Admin'}</p>
                <p>Tanggal cetak: {formatTanggalIndonesia(new Date().toISOString())}</p>
              </div>
            </div>

            {/* 4 Kartu Ringkasan */}
            <div className="mt-4 grid grid-cols-2 gap-4 sm:grid-cols-4">
              <div className="rounded-lg border border-slate-200 bg-slate-50 p-3">
                <p className="text-xs text-slate-500">Total Penjualan</p>
                <p className="mt-1 text-lg font-bold text-slate-900 tabular-nums">
                  {formatRupiah(report.total_revenue)}
                </p>
              </div>
              <div className="rounded-lg border border-slate-200 bg-slate-50 p-3">
                <p className="text-xs text-slate-500">Jumlah Transaksi</p>
                <p className="mt-1 text-lg font-bold text-slate-900 tabular-nums">
                  {report.total_transactions}
                </p>
              </div>
              <div className="rounded-lg border border-slate-200 bg-slate-50 p-3">
                <p className="text-xs text-slate-500">Total Diskon</p>
                <p className="mt-1 text-lg font-bold text-slate-900 tabular-nums">
                  {formatRupiah(report.total_discount)}
                </p>
              </div>
              <div className="rounded-lg border border-slate-200 bg-slate-50 p-3">
                <p className="text-xs text-slate-500">Rata-rata Nota</p>
                <p className="mt-1 text-lg font-bold text-slate-900 tabular-nums">
                  {formatRupiah(report.average_ticket)}
                </p>
              </div>
            </div>

            {/* Breakdown Metode Pembayaran & Produk Terlaris */}
            <div className="mt-6 grid grid-cols-1 gap-6 md:grid-cols-2">
              <div>
                <h3 className="mb-2 text-sm font-semibold text-slate-900">Metode Pembayaran</h3>
                <div className="overflow-hidden rounded-lg border border-slate-200">
                  <table className="min-w-full divide-y divide-slate-200 text-sm">
                    <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-600">
                      <tr>
                        <th className="px-3 py-2 text-left">Metode</th>
                        <th className="px-3 py-2 text-right">Nota</th>
                        <th className="px-3 py-2 text-right">Total</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {report.by_payment_method.length === 0 ? (
                        <tr>
                          <td colSpan={3} className="px-3 py-4 text-center text-xs text-slate-500">
                            Belum ada transaksi pada periode ini.
                          </td>
                        </tr>
                      ) : (
                        report.by_payment_method.map((pm) => (
                          <tr key={pm.payment_method}>
                            <td className="px-3 py-2 font-medium uppercase text-slate-800">{pm.payment_method}</td>
                            <td className="px-3 py-2 text-right tabular-nums text-slate-600">{pm.count}</td>
                            <td className="px-3 py-2 text-right font-semibold tabular-nums text-slate-900">
                              {formatRupiah(pm.total)}
                            </td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </div>

              <div>
                <h3 className="mb-2 text-sm font-semibold text-slate-900">Produk Terlaris</h3>
                <div className="overflow-hidden rounded-lg border border-slate-200">
                  <table className="min-w-full divide-y divide-slate-200 text-sm">
                    <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-600">
                      <tr>
                        <th className="px-3 py-2 text-left">Produk</th>
                        <th className="px-3 py-2 text-right">Qty</th>
                        <th className="px-3 py-2 text-right">Pendapatan</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {report.top_products.length === 0 ? (
                        <tr>
                          <td colSpan={3} className="px-3 py-4 text-center text-xs text-slate-500">
                            Belum ada item terjual pada periode ini.
                          </td>
                        </tr>
                      ) : (
                        report.top_products.map((item) => (
                          <tr key={item.product_name}>
                            <td className="px-3 py-2 font-medium text-slate-800">{item.product_name}</td>
                            <td className="px-3 py-2 text-right tabular-nums text-slate-600">{item.qty_sold}</td>
                            <td className="px-3 py-2 text-right font-semibold tabular-nums text-slate-900">
                              {formatRupiah(item.revenue)}
                            </td>
                          </tr>
                        ))
                      )}
                    </tbody>
                  </table>
                </div>
              </div>
            </div>

            {/* Tabel Rincian Transaksi */}
            <div className="mt-6">
              <h3 className="mb-2 text-sm font-semibold text-slate-900">Rincian Transaksi</h3>
              <div className="overflow-x-auto rounded-lg border border-slate-200">
                <table className="min-w-full divide-y divide-slate-200 text-sm">
                  <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-600">
                    <tr>
                      <th className="px-3 py-2 text-left">Kode Nota</th>
                      <th className="px-3 py-2 text-left">Tanggal</th>
                      <th className="px-3 py-2 text-left">Metode</th>
                      <th className="px-3 py-2 text-right">Subtotal</th>
                      <th className="px-3 py-2 text-right">Diskon</th>
                      <th className="px-3 py-2 text-right">Total</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {report.transactions.length === 0 ? (
                      <tr>
                        <td colSpan={6} className="px-3 py-6 text-center text-xs text-slate-500">
                          Tidak ada transaksi pada periode yang dipilih.
                        </td>
                      </tr>
                    ) : (
                      report.transactions.map((tx) => (
                        <tr key={tx.id}>
                          <td className="px-3 py-2 font-mono text-xs font-semibold text-slate-900">
                            {tx.invoice_number}
                          </td>
                          <td className="px-3 py-2 text-slate-600">{formatTanggalIndonesia(tx.created_at)}</td>
                          <td className="px-3 py-2 uppercase text-slate-700">{tx.payment_method}</td>
                          <td className="px-3 py-2 text-right tabular-nums text-slate-700">
                            {formatRupiah(tx.subtotal)}
                          </td>
                          <td className="px-3 py-2 text-right tabular-nums text-slate-600">
                            {formatRupiah(tx.discount)}
                          </td>
                          <td className="px-3 py-2 text-right font-semibold tabular-nums text-slate-900">
                            {formatRupiah(tx.total)}
                          </td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        </main>
      </div>
    </>
  );
}
