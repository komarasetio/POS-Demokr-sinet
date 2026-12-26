import React, { useState } from 'react';
import { Head, router } from '@inertiajs/react';
import AppNav from '../../components/AppNav';
import ReceiptModal from '../../components/ReceiptModal';
import { formatRupiah } from '../../lib/currency';
import { formatTanggalIndonesia } from '../../lib/datetime';
import type { AuthUser } from '../../types/auth';
import type { TransactionRecord } from '../../types/pos';

interface TransactionFilters {
  search: string;
  start_date: string;
  end_date: string;
  payment_method: string;
}

interface TransactionsIndexProps {
  transactions: TransactionRecord[];
  filters: TransactionFilters;
  store_name?: string;
  cashier_name?: string;
  auth_user?: AuthUser;
}

export default function TransactionsIndex({
  transactions,
  filters,
  store_name = 'Toko Demokr@sinet',
  cashier_name = 'Kasir',
  auth_user,
}: TransactionsIndexProps) {
  const [search, setSearch] = useState(filters?.search ?? '');
  const [startDate, setStartDate] = useState(filters?.start_date ?? '');
  const [endDate, setEndDate] = useState(filters?.end_date ?? '');
  const [paymentMethod, setPaymentMethod] = useState(filters?.payment_method ?? '');

  const [detailTx, setDetailTx] = useState<TransactionRecord | null>(null);
  const [receiptTx, setReceiptTx] = useState<TransactionRecord | null>(null);
  const [loadingId, setLoadingId] = useState<number | null>(null);
  const [errorBanner, setErrorBanner] = useState('');

  const totalOmzet = transactions.reduce((sum, tx) => sum + tx.total, 0);

  const applyFilter = (e?: React.FormEvent) => {
    e?.preventDefault();
    setErrorBanner('');
    router.get(
      '/transactions',
      {
        search: search.trim() || undefined,
        start_date: startDate || undefined,
        end_date: endDate || undefined,
        payment_method: paymentMethod || undefined,
      },
      { preserveState: true, replace: true }
    );
  };

  const resetFilter = () => {
    setSearch('');
    setStartDate('');
    setEndDate('');
    setPaymentMethod('');
    setErrorBanner('');
    router.get('/transactions', {}, { preserveState: true, replace: true });
  };

  const fetchTransactionDetail = async (id: number, target: 'detail' | 'receipt') => {
    setLoadingId(id);
    setErrorBanner('');
    try {
      const response = await fetch(`/transactions/${id}`, {
        headers: {
          Accept: 'application/json',
        },
      });
      const payload = await response.json();
      if (!response.ok || !payload?.transaction) {
        setErrorBanner(payload?.message ?? 'Gagal memuat detail transaksi.');
        return;
      }
      if (target === 'detail') {
        setDetailTx(payload.transaction);
      } else {
        setReceiptTx(payload.transaction);
      }
    } catch {
      setErrorBanner('Tidak dapat terhubung ke server.');
    } finally {
      setLoadingId(null);
    }
  };

  return (
    <>
      <Head title={`Riwayat Transaksi — ${store_name}`} />
      <div className="min-h-screen bg-slate-100">
        <AppNav
          active="transactions"
          title="Riwayat Transaksi"
          subtitle="Daftar nota penjualan, detail item, dan cetak ulang struk thermal."
          storeName={store_name}
          authUser={auth_user}
        />

        <main className="no-print mx-auto max-w-6xl space-y-5 p-6">
          {errorBanner && (
            <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
              {errorBanner}
            </div>
          )}

          {/* Ringkasan */}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div className="rounded-xl border border-slate-200 bg-white p-4">
              <p className="text-xs font-medium text-slate-500">Jumlah Nota</p>
              <p className="mt-1 text-2xl font-bold text-slate-900 tabular-nums">{transactions.length}</p>
            </div>
            <div className="rounded-xl border border-slate-200 bg-white p-4">
              <p className="text-xs font-medium text-slate-500">Total Penjualan (Hasil Filter)</p>
              <p className="mt-1 text-2xl font-bold text-slate-900 tabular-nums">{formatRupiah(totalOmzet)}</p>
            </div>
          </div>

          {/* Filter */}
          <form onSubmit={applyFilter} className="flex flex-wrap items-end gap-3 rounded-xl border border-slate-200 bg-white p-4">
            <div className="min-w-[200px] flex-1">
              <label htmlFor="tx-search" className="mb-1 block text-xs font-medium text-slate-600">
                Cari Kode Nota
              </label>
              <input
                id="tx-search"
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Contoh: INV-2026..."
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
              />
            </div>
            <div className="w-40">
              <label htmlFor="tx-start" className="mb-1 block text-xs font-medium text-slate-600">
                Dari Tanggal
              </label>
              <input
                id="tx-start"
                type="date"
                value={startDate}
                onChange={(e) => setStartDate(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
              />
            </div>
            <div className="w-40">
              <label htmlFor="tx-end" className="mb-1 block text-xs font-medium text-slate-600">
                Sampai Tanggal
              </label>
              <input
                id="tx-end"
                type="date"
                value={endDate}
                onChange={(e) => setEndDate(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
              />
            </div>
            <div className="w-36">
              <label htmlFor="tx-method" className="mb-1 block text-xs font-medium text-slate-600">
                Metode
              </label>
              <select
                id="tx-method"
                value={paymentMethod}
                onChange={(e) => setPaymentMethod(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
              >
                <option value="">Semua</option>
                <option value="cash">Cash</option>
                <option value="qris">QRIS</option>
                <option value="transfer">Transfer</option>
                <option value="card">Card</option>
              </select>
            </div>
            <button
              type="submit"
              className="rounded-lg bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800"
            >
              Cari
            </button>
            <button
              type="button"
              onClick={resetFilter}
              className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Reset
            </button>
          </form>

          {/* Tabel Daftar Nota */}
          <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white">
            <table className="min-w-full divide-y divide-slate-200 text-left text-sm">
              <thead className="bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-600">
                <tr>
                  <th className="px-4 py-3">Kode Nota</th>
                  <th className="px-4 py-3">Tanggal</th>
                  <th className="px-4 py-3">Metode</th>
                  <th className="px-4 py-3 text-right">Total</th>
                  <th className="px-4 py-3 text-right">Bayar</th>
                  <th className="px-4 py-3 text-right">Kembalian</th>
                  <th className="px-4 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {transactions.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="px-4 py-10 text-center text-slate-500">
                      Belum ada transaksi yang sesuai filter.
                    </td>
                  </tr>
                ) : (
                  transactions.map((tx) => (
                    <tr key={tx.id} className="hover:bg-slate-50">
                      <td className="px-4 py-3 font-mono text-xs font-semibold text-slate-900">
                        {tx.invoice_number}
                      </td>
                      <td className="px-4 py-3 text-slate-600">
                        {formatTanggalIndonesia(tx.created_at)}
                      </td>
                      <td className="px-4 py-3">
                        <span className="inline-flex rounded-full bg-slate-100 px-2.5 py-0.5 text-xs font-medium uppercase text-slate-700">
                          {tx.payment_method}
                        </span>
                      </td>
                      <td className="px-4 py-3 text-right font-semibold tabular-nums text-slate-900">
                        {formatRupiah(tx.total)}
                      </td>
                      <td className="px-4 py-3 text-right tabular-nums text-slate-700">
                        {formatRupiah(tx.paid_amount)}
                      </td>
                      <td className="px-4 py-3 text-right tabular-nums text-emerald-700">
                        {formatRupiah(tx.change_amount)}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <div className="inline-flex items-center gap-2">
                          <button
                            type="button"
                            disabled={loadingId === tx.id}
                            onClick={() => fetchTransactionDetail(tx.id, 'detail')}
                            className="rounded-md border border-slate-300 px-3 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100 disabled:opacity-50"
                          >
                            Detail
                          </button>
                          <button
                            type="button"
                            disabled={loadingId === tx.id}
                            onClick={() => fetchTransactionDetail(tx.id, 'receipt')}
                            className="rounded-md bg-slate-900 px-3 py-1 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-50"
                          >
                            Cetak Ulang
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </main>
      </div>

      {/* Modal Detail Item Transaksi */}
      {detailTx && (
        <div
          className="no-print fixed inset-0 z-40 flex items-center justify-center bg-slate-900/50 p-4"
          role="dialog"
          aria-modal="true"
          aria-label="Detail Transaksi"
        >
          <div className="w-full max-w-lg rounded-xl bg-white p-6 shadow-xl">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h2 className="text-lg font-semibold text-slate-900">Detail Transaksi</h2>
                <p className="font-mono text-xs text-slate-500">{detailTx.invoice_number}</p>
              </div>
              <span className="text-xs text-slate-500">
                {formatTanggalIndonesia(detailTx.created_at)}
              </span>
            </div>

            <div className="mt-4 max-h-60 overflow-y-auto rounded-lg border border-slate-200">
              <table className="min-w-full divide-y divide-slate-200 text-sm">
                <thead className="bg-slate-50 text-xs font-semibold text-slate-600">
                  <tr>
                    <th className="px-3 py-2 text-left">Produk</th>
                    <th className="px-3 py-2 text-right">Harga</th>
                    <th className="px-3 py-2 text-right">Qty</th>
                    <th className="px-3 py-2 text-right">Subtotal</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {(detailTx.items ?? []).map((item) => (
                    <tr key={item.id}>
                      <td className="px-3 py-2 font-medium text-slate-900">{item.product_name}</td>
                      <td className="px-3 py-2 text-right tabular-nums text-slate-600">
                        {formatRupiah(item.unit_price)}
                      </td>
                      <td className="px-3 py-2 text-right tabular-nums text-slate-700">{item.qty}</td>
                      <td className="px-3 py-2 text-right font-medium tabular-nums text-slate-900">
                        {formatRupiah(item.subtotal)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <dl className="mt-4 space-y-1 text-sm">
              <div className="flex justify-between text-slate-600">
                <dt>Subtotal</dt>
                <dd className="tabular-nums">{formatRupiah(detailTx.subtotal)}</dd>
              </div>
              {detailTx.discount > 0 && (
                <div className="flex justify-between text-slate-600">
                  <dt>Diskon</dt>
                  <dd className="tabular-nums">- {formatRupiah(detailTx.discount)}</dd>
                </div>
              )}
              <div className="flex justify-between border-t border-slate-200 pt-1.5 text-base font-bold text-slate-900">
                <dt>Total</dt>
                <dd className="tabular-nums">{formatRupiah(detailTx.total)}</dd>
              </div>
              <div className="flex justify-between text-slate-600">
                <dt>Bayar ({detailTx.payment_method.toUpperCase()})</dt>
                <dd className="tabular-nums">{formatRupiah(detailTx.paid_amount)}</dd>
              </div>
              <div className="flex justify-between font-semibold text-emerald-700">
                <dt>Kembalian</dt>
                <dd className="tabular-nums">{formatRupiah(detailTx.change_amount)}</dd>
              </div>
            </dl>

            {detailTx.notes && (
              <p className="mt-3 rounded-lg bg-slate-50 px-3 py-2 text-xs text-slate-600">
                Catatan: {detailTx.notes}
              </p>
            )}

            <div className="mt-5 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setDetailTx(null)}
                className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
              >
                Tutup
              </button>
              <button
                type="button"
                onClick={() => {
                  const current = detailTx;
                  setDetailTx(null);
                  setReceiptTx(current);
                }}
                className="rounded-lg bg-slate-900 px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800"
              >
                Cetak Ulang Struk
              </button>
            </div>
          </div>
        </div>
      )}

      <ReceiptModal
        transaction={receiptTx}
        storeName={store_name}
        cashierName={cashier_name}
        onClose={() => setReceiptTx(null)}
      />
    </>
  );
}
