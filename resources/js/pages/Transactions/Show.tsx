import React, { useState } from 'react';
import { Head, Link } from '@inertiajs/react';
import ReceiptModal from '../../components/ReceiptModal';
import { formatRupiah } from '../../lib/currency';
import { formatTanggalIndonesia } from '../../lib/datetime';
import type { TransactionRecord } from '../../types/pos';

interface TransactionShowProps {
  transaction: TransactionRecord;
  store_name?: string;
  cashier_name?: string;
}

export default function TransactionsShow({
  transaction,
  store_name = 'Toko Demokr@sinet',
  cashier_name = 'Kasir',
}: TransactionShowProps) {
  const [showReceipt, setShowReceipt] = useState(false);

  return (
    <>
      <Head title={`Nota ${transaction.invoice_number}`} />
      <div className="min-h-screen bg-slate-100">
        <div className="no-print mx-auto max-w-3xl space-y-6 p-6">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <Link href="/transactions" className="text-xs font-medium text-slate-600 hover:text-slate-900">
                ← Kembali ke Riwayat Transaksi
              </Link>
              <h1 className="mt-1 text-2xl font-semibold text-slate-900">{transaction.invoice_number}</h1>
              <p className="text-xs text-slate-500">{formatTanggalIndonesia(transaction.created_at)}</p>
            </div>
            <button
              type="button"
              onClick={() => setShowReceipt(true)}
              className="rounded-lg bg-slate-900 px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800"
            >
              Cetak Struk
            </button>
          </div>

          <div className="overflow-hidden rounded-xl border border-slate-200 bg-white">
            <table className="min-w-full divide-y divide-slate-200 text-sm">
              <thead className="bg-slate-50 text-xs font-semibold uppercase text-slate-600">
                <tr>
                  <th className="px-4 py-3 text-left">Produk</th>
                  <th className="px-4 py-3 text-right">Harga Satuan</th>
                  <th className="px-4 py-3 text-right">Qty</th>
                  <th className="px-4 py-3 text-right">Subtotal</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {(transaction.items ?? []).map((item) => (
                  <tr key={item.id}>
                    <td className="px-4 py-3 font-medium text-slate-900">{item.product_name}</td>
                    <td className="px-4 py-3 text-right tabular-nums text-slate-600">
                      {formatRupiah(item.unit_price)}
                    </td>
                    <td className="px-4 py-3 text-right tabular-nums text-slate-700">{item.qty}</td>
                    <td className="px-4 py-3 text-right font-semibold tabular-nums text-slate-900">
                      {formatRupiah(item.subtotal)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>

            <div className="border-t border-slate-200 bg-slate-50 p-4">
              <dl className="ml-auto max-w-xs space-y-1 text-sm">
                <div className="flex justify-between text-slate-600">
                  <dt>Subtotal</dt>
                  <dd className="tabular-nums">{formatRupiah(transaction.subtotal)}</dd>
                </div>
                {transaction.discount > 0 && (
                  <div className="flex justify-between text-slate-600">
                    <dt>Diskon</dt>
                    <dd className="tabular-nums">- {formatRupiah(transaction.discount)}</dd>
                  </div>
                )}
                <div className="flex justify-between border-t border-slate-200 pt-1.5 text-base font-bold text-slate-900">
                  <dt>Total</dt>
                  <dd className="tabular-nums">{formatRupiah(transaction.total)}</dd>
                </div>
                <div className="flex justify-between text-slate-600">
                  <dt>Bayar ({transaction.payment_method.toUpperCase()})</dt>
                  <dd className="tabular-nums">{formatRupiah(transaction.paid_amount)}</dd>
                </div>
                <div className="flex justify-between font-semibold text-emerald-700">
                  <dt>Kembalian</dt>
                  <dd className="tabular-nums">{formatRupiah(transaction.change_amount)}</dd>
                </div>
              </dl>
            </div>
          </div>
        </div>
      </div>

      <ReceiptModal
        transaction={showReceipt ? transaction : null}
        storeName={store_name}
        cashierName={cashier_name}
        onClose={() => setShowReceipt(false)}
      />
    </>
  );
}
