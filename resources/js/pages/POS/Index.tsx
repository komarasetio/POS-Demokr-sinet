import React, { useMemo, useRef, useState } from 'react';
import { Head, router } from '@inertiajs/react';
import AppNav from '../../components/AppNav';
import ReceiptModal from '../../components/ReceiptModal';
import { formatRupiah, parseNonNegativeInt } from '../../lib/currency';
import type { AuthUser } from '../../types/auth';
import type { FieldErrors, Product } from '../../types/catalog';
import type { CartItem, DiscountMode, PaymentMethod, POSPageProps, TransactionRecord } from '../../types/pos';

function generateIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `pos-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

const PAYMENT_OPTIONS: Array<{ value: PaymentMethod; label: string }> = [
  { value: 'cash', label: 'Cash' },
  { value: 'qris', label: 'QRIS' },
  { value: 'transfer', label: 'Transfer' },
  { value: 'card', label: 'Card' },
];

export default function POSIndex({ products, categories, auth_user }: POSPageProps & { auth_user?: AuthUser }) {
  const searchInputRef = useRef<HTMLInputElement>(null);

  const [search, setSearch] = useState('');
  const [selectedCategory, setSelectedCategory] = useState<string>('');
  const [cart, setCart] = useState<CartItem[]>([]);
  const [discountMode, setDiscountMode] = useState<DiscountMode>('amount');
  const [discountInput, setDiscountInput] = useState('');
  const [paymentMethod, setPaymentMethod] = useState<PaymentMethod>('cash');
  const [paidInput, setPaidInput] = useState('');
  const [notes, setNotes] = useState('');
  const [idempotencyKey, setIdempotencyKey] = useState<string>(() => generateIdempotencyKey());

  const [submitting, setSubmitting] = useState(false);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [errorBanner, setErrorBanner] = useState('');
  const [scanNotice, setScanNotice] = useState('');
  const [completedTx, setCompletedTx] = useState<TransactionRecord | null>(null);
  const [receiptTx, setReceiptTx] = useState<TransactionRecord | null>(null);

  const resetAttemptState = () => {
    setIdempotencyKey(generateIdempotencyKey());
    setErrors({});
    setErrorBanner('');
  };

  const filteredProducts = useMemo(() => {
    const q = search.trim().toLowerCase();
    return products.filter((p) => {
      if (selectedCategory && String(p.category_id ?? '') !== selectedCategory) {
        return false;
      }
      if (!q) {
        return true;
      }
      return (
        p.name.toLowerCase().includes(q) ||
        p.sku.toLowerCase().includes(q) ||
        (p.barcode ?? '').toLowerCase().includes(q)
      );
    });
  }, [products, search, selectedCategory]);

  const cartQtyMap = useMemo(() => {
    const map = new Map<number, number>();
    for (const item of cart) {
      map.set(item.product.id, item.qty);
    }
    return map;
  }, [cart]);

  const subtotal = useMemo(
    () => cart.reduce((acc, item) => acc + item.product.price * item.qty, 0),
    [cart]
  );

  const discountAmount = useMemo(() => {
    const raw = discountInput.trim();
    if (!raw) return 0;
    if (discountMode === 'amount') {
      const parsed = parseNonNegativeInt(raw);
      if (parsed === null || Number.isNaN(parsed) || parsed < 0) return 0;
      return parsed;
    }
    const pct = Number(raw);
    if (!Number.isFinite(pct) || pct <= 0) return 0;
    const clampedPct = Math.min(100, pct);
    return Math.min(subtotal, Math.round((subtotal * clampedPct) / 100));
  }, [discountInput, discountMode, subtotal]);

  const total = Math.max(0, subtotal - discountAmount);

  const parsedPaid = useMemo(() => {
    const raw = paidInput.trim();
    if (!raw) return null;
    const val = parseNonNegativeInt(raw);
    if (val === null || Number.isNaN(val)) return null;
    return val;
  }, [paidInput]);

  const changeAmount = parsedPaid !== null ? parsedPaid - total : null;

  const addToCart = (product: Product) => {
    resetAttemptState();
    setCart((prev) => {
      const existing = prev.find((item) => item.product.id === product.id);
      if (existing) {
        return prev.map((item) =>
          item.product.id === product.id ? { ...item, qty: item.qty + 1 } : item
        );
      }
      return [...prev, { product, qty: 1 }];
    });
    setScanNotice(`+1 ${product.name} ditambahkan ke keranjang.`);
  };

  const updateItemQty = (productId: number, nextQty: number) => {
    resetAttemptState();
    if (!Number.isInteger(nextQty) || nextQty <= 0) {
      setCart((prev) => prev.filter((item) => item.product.id !== productId));
      return;
    }
    setCart((prev) =>
      prev.map((item) => (item.product.id === productId ? { ...item, qty: nextQty } : item))
    );
  };

  const removeFromCart = (productId: number) => {
    resetAttemptState();
    setCart((prev) => prev.filter((item) => item.product.id !== productId));
  };

  const clearCart = () => {
    resetAttemptState();
    setCart([]);
    setDiscountInput('');
    setPaidInput('');
    setNotes('');
    setScanNotice('');
    searchInputRef.current?.focus();
  };

  const handleSearchKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key !== 'Enter') return;
    e.preventDefault();
    const q = search.trim().toLowerCase();
    if (!q) return;

    const exactBarcode = products.find((p) => (p.barcode ?? '').toLowerCase() === q);
    const exactSKU = products.find((p) => p.sku.toLowerCase() === q);
    const target = exactBarcode ?? exactSKU ?? (filteredProducts.length === 1 ? filteredProducts[0] : undefined);

    if (target) {
      addToCart(target);
      setSearch('');
      searchInputRef.current?.focus();
    } else {
      setScanNotice(`Produk untuk "${search.trim()}" tidak ditemukan.`);
    }
  };

  const handleCheckout = async () => {
    if (cart.length === 0 || submitting) return;

    setSubmitting(true);
    setErrors({});
    setErrorBanner('');

    const payload: Record<string, unknown> = {
      items: cart.map((item) => ({
        product_id: item.product.id,
        qty: item.qty,
      })),
      payment_method: paymentMethod,
      idempotency_key: idempotencyKey,
      notes: notes.trim(),
    };

    const trimmedDiscount = discountInput.trim();
    if (trimmedDiscount !== '') {
      if (discountMode === 'amount') {
        const parsed = parseNonNegativeInt(trimmedDiscount);
        if (parsed === null || Number.isNaN(parsed)) {
          setErrors({ discount: 'Nominal diskon harus berupa angka bulat Rupiah.' });
          setErrorBanner('Nominal diskon tidak valid.');
          setSubmitting(false);
          return;
        }
        payload.discount = parsed;
      } else {
        const pct = Number(trimmedDiscount);
        if (!Number.isFinite(pct)) {
          setErrors({ discount_percent: 'Persentase diskon tidak valid.' });
          setErrorBanner('Persentase diskon tidak valid.');
          setSubmitting(false);
          return;
        }
        payload.discount_percent = pct;
      }
    }

    const trimmedPaid = paidInput.trim();
    if (trimmedPaid !== '') {
      const parsed = parseNonNegativeInt(trimmedPaid);
      if (parsed === null || Number.isNaN(parsed)) {
        setErrors({ paid_amount: 'Uang diterima harus berupa angka bulat Rupiah.' });
        setErrorBanner('Nominal pembayaran tidak valid.');
        setSubmitting(false);
        return;
      }
      payload.paid_amount = parsed;
    } else {
      // Jika uang diterima dikosongkan pada pembayaran tunai/non-tunai, kirim null -> server anggap uang pas.
      payload.paid_amount = null;
    }

    try {
      const response = await fetch('/pos/checkout', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'application/json',
          'X-Inertia': 'true',
        },
        body: JSON.stringify(payload),
      });

      const body = await response.json();
      if (!response.ok) {
        setErrors(body?.errors ?? {});
        setErrorBanner(body?.message ?? 'Checkout gagal diproses.');
        return;
      }

      setCompletedTx(body?.transaction ?? null);
      setCart([]);
      setDiscountInput('');
      setPaidInput('');
      setNotes('');
      setScanNotice('');
      setIdempotencyKey(generateIdempotencyKey());
      router.reload({ only: ['products', 'categories'] });
    } catch {
      setErrorBanner('Tidak dapat terhubung ke server. Silakan coba lagi.');
    } finally {
      setSubmitting(false);
    }
  };

  const errorEntries = Object.entries(errors).filter(([, msg]) => Boolean(msg));

  return (
    <>
      <Head title="Kasir (POS) — Toko Demokr@sinet" />
      <div className="min-h-screen bg-slate-100">
        <AppNav
          active="pos"
          title="Kasir (POS)"
          subtitle="Pilih produk atau scan barcode lalu proses pembayaran."
          authUser={auth_user}
        />

        <main className="mx-auto grid max-w-7xl grid-cols-1 gap-6 p-6 lg:grid-cols-12">
          {/* Panel Kiri: Pencarian / Scan Barcode & Daftar Produk */}
          <section className="space-y-4 lg:col-span-7 xl:col-span-8">
            <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
              <label htmlFor="pos-search" className="mb-1.5 block text-xs font-medium text-slate-600">
                Cari Produk / Scan Barcode (Tekan Enter untuk langsung tambah)
              </label>
              <div className="flex gap-2">
                <input
                  id="pos-search"
                  ref={searchInputRef}
                  type="text"
                  autoFocus
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  onKeyDown={handleSearchKeyDown}
                  placeholder="Ketik nama, SKU, atau arahkan scanner barcode..."
                  className="flex-1 rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                />
                {search && (
                  <button
                    type="button"
                    onClick={() => {
                      setSearch('');
                      searchInputRef.current?.focus();
                    }}
                    className="rounded-lg border border-slate-300 px-3 py-2 text-sm text-slate-600 hover:bg-slate-50"
                  >
                    Bersihkan
                  </button>
                )}
              </div>
              {scanNotice && (
                <p className="mt-2 text-xs text-slate-600">{scanNotice}</p>
              )}

              <div className="mt-3 flex flex-wrap gap-2">
                <button
                  type="button"
                  onClick={() => setSelectedCategory('')}
                  className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                    selectedCategory === ''
                      ? 'bg-slate-900 text-white'
                      : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
                  }`}
                >
                  Semua
                </button>
                {categories.map((cat) => (
                  <button
                    key={cat.id}
                    type="button"
                    onClick={() => setSelectedCategory(String(cat.id))}
                    className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                      selectedCategory === String(cat.id)
                        ? 'bg-slate-900 text-white'
                        : 'border border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
                    }`}
                  >
                    {cat.name}
                  </button>
                ))}
              </div>
            </div>

            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {filteredProducts.length === 0 ? (
                <div className="col-span-full rounded-xl border border-dashed border-slate-300 bg-white p-10 text-center text-sm text-slate-500">
                  Tidak ada produk aktif yang sesuai pencarian.
                </div>
              ) : (
                filteredProducts.map((product) => {
                  const inCartQty = cartQtyMap.get(product.id) ?? 0;
                  const outOfStock = product.stock <= 0;
                  return (
                    <button
                      key={product.id}
                      type="button"
                      onClick={() => addToCart(product)}
                      className={`group flex flex-col justify-between rounded-xl border bg-white p-4 text-left shadow-sm transition hover:border-slate-400 hover:shadow ${
                        inCartQty > 0 ? 'border-slate-900 ring-1 ring-slate-900' : 'border-slate-200'
                      }`}
                    >
                      <div>
                        <div className="flex items-start justify-between gap-2">
                          <span className="text-xs font-mono text-slate-500">{product.sku}</span>
                          {inCartQty > 0 && (
                            <span className="rounded-full bg-slate-900 px-2 py-0.5 text-[11px] font-semibold text-white">
                              {inCartQty}x
                            </span>
                          )}
                        </div>
                        <h3 className="mt-1 font-medium text-slate-900 group-hover:text-slate-700">
                          {product.name}
                        </h3>
                        {product.category?.name && (
                          <p className="mt-0.5 text-xs text-slate-500">{product.category.name}</p>
                        )}
                      </div>
                      <div className="mt-3 flex items-end justify-between border-t border-slate-100 pt-2">
                        <span className="text-sm font-semibold text-slate-900">
                          {formatRupiah(product.price)}
                        </span>
                        <span
                          className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                            outOfStock
                              ? 'bg-red-100 text-red-700'
                              : product.stock <= 5
                                ? 'bg-amber-100 text-amber-800'
                                : 'bg-emerald-50 text-emerald-700'
                          }`}
                        >
                          {outOfStock ? 'Habis' : `Stok: ${product.stock}`}
                        </span>
                      </div>
                    </button>
                  );
                })
              )}
            </div>
          </section>

          {/* Panel Kanan: Keranjang & Pembayaran */}
          <aside className="lg:col-span-5 xl:col-span-4">
            <div className="sticky top-6 flex flex-col rounded-xl border border-slate-200 bg-white shadow-sm">
              <div className="flex items-center justify-between border-b border-slate-200 px-4 py-3">
                <h2 className="font-semibold text-slate-900">
                  Keranjang ({cart.reduce((sum, item) => sum + item.qty, 0)} item)
                </h2>
                {cart.length > 0 && (
                  <button
                    type="button"
                    onClick={clearCart}
                    className="text-xs font-medium text-red-600 hover:underline"
                  >
                    Kosongkan
                  </button>
                )}
              </div>

              {errorBanner && (
                <div className="mx-4 mt-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">
                  <p className="font-semibold">{errorBanner}</p>
                  {errorEntries.length > 0 && (
                    <ul className="mt-1 list-disc space-y-0.5 pl-4">
                      {errorEntries.map(([field, message]) => (
                        <li key={field}>{message}</li>
                      ))}
                    </ul>
                  )}
                </div>
              )}

              <div className="max-h-72 space-y-2 overflow-y-auto px-4 py-3">
                {cart.length === 0 ? (
                  <p className="py-8 text-center text-sm text-slate-400">
                    Keranjang masih kosong. Klik produk atau scan barcode untuk memulai.
                  </p>
                ) : (
                  cart.map((item, idx) => {
                    const qtyErr = errors[`items.${idx}.qty`] ?? errors[`items.${idx}.product_id`];
                    return (
                      <div
                        key={item.product.id}
                        className={`rounded-lg border p-3 ${qtyErr ? 'border-red-300 bg-red-50/40' : 'border-slate-200'}`}
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div>
                            <p className="text-sm font-medium text-slate-900">{item.product.name}</p>
                            <p className="text-xs text-slate-500">
                              {formatRupiah(item.product.price)} / pcs • Stok: {item.product.stock}
                            </p>
                          </div>
                          <button
                            type="button"
                            onClick={() => removeFromCart(item.product.id)}
                            className="text-xs font-medium text-red-600 hover:text-red-700"
                            aria-label={`Hapus ${item.product.name}`}
                          >
                            Hapus
                          </button>
                        </div>

                        <div className="mt-2 flex items-center justify-between">
                          <div className="flex items-center gap-1">
                            <button
                              type="button"
                              onClick={() => updateItemQty(item.product.id, item.qty - 1)}
                              className="h-7 w-7 rounded border border-slate-300 text-sm font-semibold text-slate-700 hover:bg-slate-100"
                            >
                              -
                            </button>
                            <input
                              type="number"
                              min={1}
                              step={1}
                              value={item.qty}
                              onChange={(e) => {
                                const val = parseInt(e.target.value, 10);
                                if (!Number.isNaN(val)) {
                                  updateItemQty(item.product.id, val);
                                }
                              }}
                              className="h-7 w-14 rounded border border-slate-300 text-center text-sm tabular-nums focus:border-slate-500 focus:outline-none"
                              aria-label={`Qty ${item.product.name}`}
                            />
                            <button
                              type="button"
                              onClick={() => updateItemQty(item.product.id, item.qty + 1)}
                              className="h-7 w-7 rounded border border-slate-300 text-sm font-semibold text-slate-700 hover:bg-slate-100"
                            >
                              +
                            </button>
                          </div>
                          <span className="text-sm font-semibold text-slate-900">
                            {formatRupiah(item.product.price * item.qty)}
                          </span>
                        </div>

                        {qtyErr && <p className="mt-1.5 text-xs text-red-600">{qtyErr}</p>}
                      </div>
                    );
                  })
                )}
              </div>

              <div className="space-y-3 border-t border-slate-200 px-4 py-4">
                {/* Diskon */}
                <div>
                  <div className="mb-1 flex items-center justify-between">
                    <label htmlFor="pos-discount" className="text-xs font-medium text-slate-700">
                      Diskon (opsional)
                    </label>
                    <div className="inline-flex rounded-md border border-slate-300 p-0.5 text-[11px]">
                      <button
                        type="button"
                        onClick={() => {
                          setDiscountMode('amount');
                          setDiscountInput('');
                          resetAttemptState();
                        }}
                        className={`rounded px-2 py-0.5 font-medium ${
                          discountMode === 'amount' ? 'bg-slate-900 text-white' : 'text-slate-600'
                        }`}
                      >
                        Rp
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setDiscountMode('percent');
                          setDiscountInput('');
                          resetAttemptState();
                        }}
                        className={`rounded px-2 py-0.5 font-medium ${
                          discountMode === 'percent' ? 'bg-slate-900 text-white' : 'text-slate-600'
                        }`}
                      >
                        %
                      </button>
                    </div>
                  </div>
                  <input
                    id="pos-discount"
                    type="number"
                    min={0}
                    step={discountMode === 'amount' ? 1 : 0.1}
                    max={discountMode === 'percent' ? 100 : undefined}
                    value={discountInput}
                    onChange={(e) => {
                      setDiscountInput(e.target.value);
                      resetAttemptState();
                    }}
                    placeholder={discountMode === 'amount' ? 'Contoh: 5000' : 'Contoh: 10'}
                    className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm tabular-nums focus:border-slate-500 focus:outline-none"
                  />
                  {(errors.discount || errors.discount_percent) && (
                    <p className="mt-1 text-xs text-red-600">{errors.discount || errors.discount_percent}</p>
                  )}
                </div>

                {/* Metode Pembayaran */}
                <div>
                  <span className="mb-1 block text-xs font-medium text-slate-700">Metode Pembayaran</span>
                  <div className="grid grid-cols-4 gap-1.5">
                    {PAYMENT_OPTIONS.map((opt) => (
                      <button
                        key={opt.value}
                        type="button"
                        onClick={() => {
                          setPaymentMethod(opt.value);
                          resetAttemptState();
                        }}
                        className={`rounded-lg border py-1.5 text-xs font-medium transition ${
                          paymentMethod === opt.value
                            ? 'border-slate-900 bg-slate-900 text-white'
                            : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
                        }`}
                      >
                        {opt.label}
                      </button>
                    ))}
                  </div>
                </div>

                {/* Ringkasan Nominal */}
                <div className="space-y-1.5 rounded-lg bg-slate-50 p-3 text-sm">
                  <div className="flex justify-between text-slate-600">
                    <span>Subtotal</span>
                    <span className="tabular-nums">{formatRupiah(subtotal)}</span>
                  </div>
                  <div className="flex justify-between text-slate-600">
                    <span>Diskon</span>
                    <span className="tabular-nums">- {formatRupiah(discountAmount)}</span>
                  </div>
                  <div className="flex justify-between border-t border-slate-200 pt-1.5 text-base font-bold text-slate-900">
                    <span>Total</span>
                    <span className="tabular-nums">{formatRupiah(total)}</span>
                  </div>
                </div>

                {/* Uang Diterima & Kembalian */}
                <div>
                  <label htmlFor="pos-paid" className="mb-1 block text-xs font-medium text-slate-700">
                    Uang Diterima (Rupiah)
                  </label>
                  <input
                    id="pos-paid"
                    type="number"
                    min={0}
                    step={1}
                    value={paidInput}
                    onChange={(e) => {
                      setPaidInput(e.target.value);
                      resetAttemptState();
                    }}
                    placeholder={total > 0 ? String(total) : '0'}
                    className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm tabular-nums focus:border-slate-500 focus:outline-none"
                  />
                  <div className="mt-1.5 flex flex-wrap gap-1.5">
                    <button
                      type="button"
                      onClick={() => {
                        setPaidInput(String(total));
                        resetAttemptState();
                      }}
                      className="rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
                    >
                      Uang Pas
                    </button>
                    {[20000, 50000, 100000].map((preset) => (
                      <button
                        key={preset}
                        type="button"
                        onClick={() => {
                          setPaidInput(String(preset));
                          resetAttemptState();
                        }}
                        className="rounded border border-slate-300 bg-white px-2 py-0.5 text-[11px] font-medium text-slate-700 hover:bg-slate-50"
                      >
                        {formatRupiah(preset)}
                      </button>
                    ))}
                  </div>
                  {changeAmount !== null && (
                    <div
                      className={`mt-2 flex justify-between rounded-lg px-3 py-1.5 text-sm font-semibold ${
                        changeAmount >= 0
                          ? 'bg-emerald-50 text-emerald-800'
                          : 'bg-red-50 text-red-700'
                      }`}
                    >
                      <span>{changeAmount >= 0 ? 'Kembalian' : 'Kurang Bayar'}</span>
                      <span className="tabular-nums">{formatRupiah(Math.abs(changeAmount))}</span>
                    </div>
                  )}
                  {errors.paid_amount && (
                    <p className="mt-1 text-xs text-red-600">{errors.paid_amount}</p>
                  )}
                </div>

                <div>
                  <label htmlFor="pos-notes" className="mb-1 block text-xs font-medium text-slate-700">
                    Catatan (opsional)
                  </label>
                  <input
                    id="pos-notes"
                    type="text"
                    value={notes}
                    onChange={(e) => setNotes(e.target.value)}
                    placeholder="Contoh: Tanpa es / bungkus terpisah"
                    className="w-full rounded-lg border border-slate-300 px-3 py-1.5 text-sm focus:border-slate-500 focus:outline-none"
                  />
                </div>

                <button
                  type="button"
                  onClick={handleCheckout}
                  disabled={cart.length === 0 || submitting}
                  className="w-full rounded-lg bg-slate-900 py-2.5 text-sm font-semibold text-white transition hover:bg-slate-800 disabled:cursor-not-allowed disabled:opacity-50"
                >
                  {submitting ? 'Memproses...' : `Proses Bayar • ${formatRupiah(total)}`}
                </button>
              </div>
            </div>
          </aside>
        </main>
      </div>

      {/* Modal Sukses Checkout */}
      {completedTx && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4" role="dialog" aria-modal="true">
          <div className="w-full max-w-md rounded-xl bg-white p-6 shadow-xl">
            <div className="flex items-center justify-between">
              <h2 className="text-lg font-semibold text-emerald-700">Transaksi Berhasil</h2>
              <span className="rounded bg-slate-100 px-2 py-0.5 font-mono text-xs text-slate-700">
                {completedTx.invoice_number}
              </span>
            </div>

            <div className="mt-4 max-h-48 space-y-1.5 overflow-y-auto border-y border-slate-200 py-3 text-sm">
              {(completedTx.items ?? []).map((item) => (
                <div key={item.id} className="flex justify-between gap-2">
                  <span className="text-slate-700">
                    {item.product_name} × {item.qty}
                  </span>
                  <span className="tabular-nums font-medium text-slate-900">
                    {formatRupiah(item.subtotal)}
                  </span>
                </div>
              ))}
            </div>

            <dl className="mt-3 space-y-1 text-sm">
              <div className="flex justify-between text-slate-600">
                <dt>Subtotal</dt>
                <dd className="tabular-nums">{formatRupiah(completedTx.subtotal)}</dd>
              </div>
              <div className="flex justify-between text-slate-600">
                <dt>Diskon</dt>
                <dd className="tabular-nums">- {formatRupiah(completedTx.discount)}</dd>
              </div>
              <div className="flex justify-between text-base font-bold text-slate-900">
                <dt>Total</dt>
                <dd className="tabular-nums">{formatRupiah(completedTx.total)}</dd>
              </div>
              <div className="flex justify-between text-slate-600">
                <dt>Dibayar ({completedTx.payment_method.toUpperCase()})</dt>
                <dd className="tabular-nums">{formatRupiah(completedTx.paid_amount)}</dd>
              </div>
              <div className="flex justify-between font-semibold text-emerald-700">
                <dt>Kembalian</dt>
                <dd className="tabular-nums">{formatRupiah(completedTx.change_amount)}</dd>
              </div>
            </dl>

            <div className="mt-5 flex gap-2">
              <button
                type="button"
                onClick={() => {
                  const tx = completedTx;
                  setCompletedTx(null);
                  setReceiptTx(tx);
                }}
                className="flex-1 rounded-lg border border-slate-300 bg-white py-2.5 text-sm font-semibold text-slate-700 hover:bg-slate-50"
              >
                Cetak Struk
              </button>
              <button
                type="button"
                onClick={() => {
                  setCompletedTx(null);
                  searchInputRef.current?.focus();
                }}
                className="flex-1 rounded-lg bg-slate-900 py-2.5 text-sm font-semibold text-white hover:bg-slate-800"
              >
                Transaksi Baru
              </button>
            </div>
          </div>
        </div>
      )}

      <ReceiptModal
        transaction={receiptTx}
        storeName="Toko Demokr@sinet"
        cashierName={auth_user?.name ?? 'Kasir'}
        onClose={() => {
          setReceiptTx(null);
          searchInputRef.current?.focus();
        }}
      />
    </>
  );
}
