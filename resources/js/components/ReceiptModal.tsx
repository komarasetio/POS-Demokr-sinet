import React, { useState } from 'react';
import { formatRupiah } from '../lib/currency';
import { formatTanggalIndonesia } from '../lib/datetime';
import type { TransactionRecord } from '../types/pos';

export type ReceiptPaperWidth = '58mm' | '80mm';

interface ReceiptPrintProps {
  transaction: TransactionRecord;
  storeName?: string;
  cashierName?: string;
  paperWidth: ReceiptPaperWidth;
}

export function ReceiptPrint({
  transaction,
  storeName = 'Toko Demokr@sinet',
  cashierName = 'Kasir',
  paperWidth,
}: ReceiptPrintProps) {
  const widthClass = paperWidth === '80mm' ? 'thermal-receipt--80mm' : 'thermal-receipt--58mm';

  return (
    <div
      id="thermal-receipt-print"
      className={`thermal-receipt ${widthClass} rounded border border-slate-200 shadow-sm`}
    >
      <div className="text-center">
        <p className="text-sm font-bold uppercase tracking-wide">{storeName}</p>
        <p className="text-[10px]">Struk Pembayaran</p>
      </div>

      <div className="thermal-receipt__divider" />

      <div className="space-y-0.5 text-[11px]">
        <div className="thermal-receipt__row">
          <span>Nota</span>
          <span className="font-semibold">{transaction.invoice_number}</span>
        </div>
        <div className="thermal-receipt__row">
          <span>Tanggal</span>
          <span>{formatTanggalIndonesia(transaction.created_at)}</span>
        </div>
        <div className="thermal-receipt__row">
          <span>Kasir</span>
          <span>{cashierName}</span>
        </div>
      </div>

      <div className="thermal-receipt__divider" />

      <div className="space-y-1.5">
        {(transaction.items ?? []).map((item) => (
          <div key={item.id}>
            <div className="thermal-receipt__item-name">{item.product_name}</div>
            <div className="thermal-receipt__row">
              <span>
                {item.qty} x {formatRupiah(item.unit_price)}
              </span>
              <span className="tabular-nums">{formatRupiah(item.subtotal)}</span>
            </div>
          </div>
        ))}
      </div>

      <div className="thermal-receipt__divider" />

      <div className="space-y-0.5">
        <div className="thermal-receipt__row">
          <span>Subtotal</span>
          <span className="tabular-nums">{formatRupiah(transaction.subtotal)}</span>
        </div>
        {transaction.discount > 0 && (
          <div className="thermal-receipt__row">
            <span>Diskon</span>
            <span className="tabular-nums">- {formatRupiah(transaction.discount)}</span>
          </div>
        )}
        <div className="thermal-receipt__row font-bold">
          <span>TOTAL</span>
          <span className="tabular-nums">{formatRupiah(transaction.total)}</span>
        </div>
      </div>

      <div className="thermal-receipt__divider" />

      <div className="space-y-0.5">
        <div className="thermal-receipt__row">
          <span>Bayar ({transaction.payment_method.toUpperCase()})</span>
          <span className="tabular-nums">{formatRupiah(transaction.paid_amount)}</span>
        </div>
        <div className="thermal-receipt__row font-semibold">
          <span>Kembalian</span>
          <span className="tabular-nums">{formatRupiah(transaction.change_amount)}</span>
        </div>
      </div>

      {transaction.notes && (
        <>
          <div className="thermal-receipt__divider" />
          <p className="text-[10px] break-words">Catatan: {transaction.notes}</p>
        </>
      )}

      <div className="thermal-receipt__divider" />
      <p className="text-center text-[10px]">Terima kasih atas kunjungan Anda!</p>
    </div>
  );
}

interface ReceiptModalProps {
  transaction: TransactionRecord | null;
  storeName?: string;
  cashierName?: string;
  onClose: () => void;
}

export default function ReceiptModal({
  transaction,
  storeName = 'Toko Demokr@sinet',
  cashierName = 'Kasir',
  onClose,
}: ReceiptModalProps) {
  const [paperWidth, setPaperWidth] = useState<ReceiptPaperWidth>('58mm');

  if (!transaction) return null;

  const handlePrint = () => {
    window.print();
  };

  return (
    <>
      <style>{`@media print { @page { size: ${paperWidth} auto; margin: 0; } }`}</style>
      <div
        className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/60 p-4"
        role="dialog"
        aria-modal="true"
        aria-label="Preview Struk Thermal"
      >
        <div className="flex max-h-[90vh] w-full max-w-md flex-col rounded-xl bg-white shadow-xl">
          <div className="no-print flex items-center justify-between border-b border-slate-200 px-5 py-3">
            <div>
              <h2 className="text-base font-semibold text-slate-900">Cetak Struk Thermal</h2>
              <p className="text-xs text-slate-500">Pilih ukuran kertas printer sebelum mencetak.</p>
            </div>
            <div className="inline-flex rounded-lg border border-slate-300 p-0.5 text-xs">
              {(['58mm', '80mm'] as ReceiptPaperWidth[]).map((size) => (
                <button
                  key={size}
                  type="button"
                  onClick={() => setPaperWidth(size)}
                  className={`rounded-md px-2.5 py-1 font-medium transition ${
                    paperWidth === size ? 'bg-slate-900 text-white' : 'text-slate-600 hover:text-slate-900'
                  }`}
                >
                  {size}
                </button>
              ))}
            </div>
          </div>

          <div className="flex-1 overflow-y-auto bg-slate-100 p-5">
            <ReceiptPrint
              transaction={transaction}
              storeName={storeName}
              cashierName={cashierName}
              paperWidth={paperWidth}
            />
          </div>

          <div className="no-print flex items-center justify-end gap-2 border-t border-slate-200 px-5 py-3">
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Tutup
            </button>
            <button
              type="button"
              onClick={handlePrint}
              className="rounded-lg bg-slate-900 px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800"
            >
              Cetak Struk ({paperWidth})
            </button>
          </div>
        </div>
      </div>
    </>
  );
}
