import React, { useState } from 'react';
import { Head, router } from '@inertiajs/react';
import AppNav from '../../components/AppNav';
import { formatRupiah, parseNonNegativeInt } from '../../lib/currency';
import type { AuthUser } from '../../types/auth';
import type { Category, FieldErrors, Product, ProductFilters } from '../../types/catalog';

interface ProductsPageProps {
  products: Product[];
  categories: Category[];
  filters: ProductFilters;
  auth_user?: AuthUser;
}

interface ProductFormState {
  name: string;
  category_id: string;
  sku: string;
  barcode: string;
  price: string;
  stock: string;
  is_active: boolean;
}

const emptyForm: ProductFormState = {
  name: '',
  category_id: '',
  sku: '',
  barcode: '',
  price: '',
  stock: '0',
  is_active: true,
};

export default function ProductsIndex({ products, categories, filters, auth_user }: ProductsPageProps) {
  const [search, setSearch] = useState(filters?.search ?? '');
  const [categoryFilter, setCategoryFilter] = useState(filters?.category_id ?? '');
  const [statusFilter, setStatusFilter] = useState(filters?.is_active ?? '');
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [editing, setEditing] = useState<Product | null>(null);
  const [form, setForm] = useState<ProductFormState>(emptyForm);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [bannerError, setBannerError] = useState('');
  const [bannerSuccess, setBannerSuccess] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Product | null>(null);
  const [deleting, setDeleting] = useState(false);

  const previewPrice = parseNonNegativeInt(form.price);

  const applyFilter = (e?: React.FormEvent) => {
    e?.preventDefault();
    router.get(
      '/products',
      {
        search: search.trim() || undefined,
        category_id: categoryFilter || undefined,
        is_active: statusFilter || undefined,
      },
      { preserveState: true, replace: true }
    );
  };

  const resetFilter = () => {
    setSearch('');
    setCategoryFilter('');
    setStatusFilter('');
    router.get('/products', {}, { preserveState: true, replace: true });
  };

  const openCreateModal = () => {
    setEditing(null);
    setForm(emptyForm);
    setErrors({});
    setBannerError('');
    setIsModalOpen(true);
  };

  const openEditModal = (product: Product) => {
    setEditing(product);
    setForm({
      name: product.name,
      category_id: product.category_id ? String(product.category_id) : '',
      sku: product.sku,
      barcode: product.barcode ?? '',
      price: String(product.price),
      stock: String(product.stock),
      is_active: product.is_active,
    });
    setErrors({});
    setBannerError('');
    setIsModalOpen(true);
  };

  const closeModal = () => {
    if (submitting) return;
    setIsModalOpen(false);
    setEditing(null);
    setErrors({});
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErrors({});
    setBannerError('');
    setBannerSuccess('');

    const parsedPrice = parseNonNegativeInt(form.price);
    const parsedStock = parseNonNegativeInt(form.stock);
    const clientErrors: FieldErrors = {};

    if (!form.name.trim()) {
      clientErrors.name = 'Nama produk wajib diisi.';
    }
    if (!form.sku.trim()) {
      clientErrors.sku = 'SKU produk wajib diisi.';
    }
    if (parsedPrice === null || Number.isNaN(parsedPrice)) {
      clientErrors.price = 'Harga jual wajib berupa angka bulat Rupiah.';
    } else if (parsedPrice < 0) {
      clientErrors.price = 'Harga jual tidak boleh negatif.';
    }
    if (parsedStock === null || Number.isNaN(parsedStock)) {
      clientErrors.stock = 'Stok wajib berupa angka bulat.';
    } else if (parsedStock < 0) {
      clientErrors.stock = 'Stok tidak boleh negatif.';
    }

    if (Object.keys(clientErrors).length > 0) {
      setErrors(clientErrors);
      return;
    }

    setSubmitting(true);
    const url = editing ? `/products/${editing.id}` : '/products';
    const method = editing ? 'PUT' : 'POST';

    try {
      const response = await fetch(url, {
        method,
        headers: {
          'Content-Type': 'application/json',
          Accept: 'application/json',
          'X-Inertia': 'true',
        },
        body: JSON.stringify({
          name: form.name,
          category_id: form.category_id ? Number(form.category_id) : null,
          sku: form.sku,
          barcode: form.barcode,
          price: parsedPrice,
          stock: parsedStock,
          is_active: form.is_active,
        }),
      });

      const payload = await response.json();
      if (!response.ok) {
        setErrors(payload?.errors ?? {});
        setBannerError(payload?.message ?? 'Gagal menyimpan produk.');
        return;
      }

      setIsModalOpen(false);
      setEditing(null);
      setBannerSuccess(payload?.message ?? 'Produk berhasil disimpan.');
      router.reload({ only: ['products', 'categories', 'filters'] });
    } catch {
      setBannerError('Tidak dapat terhubung ke server. Silakan coba lagi.');
    } finally {
      setSubmitting(false);
    }
  };

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    setBannerError('');
    setBannerSuccess('');

    try {
      const response = await fetch(`/products/${deleteTarget.id}`, {
        method: 'DELETE',
        headers: {
          Accept: 'application/json',
          'X-Inertia': 'true',
        },
      });
      const payload = await response.json();
      if (!response.ok) {
        setBannerError(payload?.errors?.product ?? payload?.message ?? 'Produk gagal dihapus.');
        setDeleteTarget(null);
        return;
      }

      setDeleteTarget(null);
      setBannerSuccess(payload?.message ?? 'Produk berhasil dihapus.');
      router.reload({ only: ['products', 'filters'] });
    } catch {
      setBannerError('Tidak dapat terhubung ke server. Silakan coba lagi.');
      setDeleteTarget(null);
    } finally {
      setDeleting(false);
    }
  };

  return (
    <>
      <Head title="Manajemen Produk — Toko Demokr@sinet" />
      <div className="min-h-screen bg-slate-100">
        <AppNav
          active="products"
          title="Manajemen Produk"
          subtitle="Kelola SKU, barcode, harga jual Rupiah, kategori, dan stok produk."
          authUser={auth_user}
          extraActions={
            <button
              type="button"
              onClick={openCreateModal}
              className="rounded-lg bg-slate-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-slate-800"
            >
              + Tambah Produk
            </button>
          }
        />
        <div className="mx-auto max-w-6xl space-y-6 p-6">

        {bannerSuccess && (
          <div className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">
            {bannerSuccess}
          </div>
        )}
        {bannerError && !isModalOpen && (
          <div className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800">
            {bannerError}
          </div>
        )}

        <form onSubmit={applyFilter} className="flex flex-wrap items-end gap-3 rounded-xl border border-slate-200 bg-white p-4">
          <div className="min-w-[220px] flex-1">
            <label htmlFor="product-search" className="mb-1 block text-xs font-medium text-slate-600">
              Cari Nama / SKU / Barcode
            </label>
            <input
              id="product-search"
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Contoh: Kopi, MNM-001, 8991001..."
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
            />
          </div>
          <div className="w-48">
            <label htmlFor="product-category-filter" className="mb-1 block text-xs font-medium text-slate-600">
              Kategori
            </label>
            <select
              id="product-category-filter"
              value={categoryFilter}
              onChange={(e) => setCategoryFilter(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
            >
              <option value="">Semua Kategori</option>
              {categories.map((cat) => (
                <option key={cat.id} value={String(cat.id)}>
                  {cat.name}
                </option>
              ))}
            </select>
          </div>
          <div className="w-40">
            <label htmlFor="product-status-filter" className="mb-1 block text-xs font-medium text-slate-600">
              Status
            </label>
            <select
              id="product-status-filter"
              value={statusFilter}
              onChange={(e) => setStatusFilter(e.target.value)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
            >
              <option value="">Semua Status</option>
              <option value="true">Aktif</option>
              <option value="false">Nonaktif</option>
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

        <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white">
          <table className="min-w-full divide-y divide-slate-200 text-left text-sm">
            <thead className="bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-600">
              <tr>
                <th className="px-4 py-3">SKU</th>
                <th className="px-4 py-3">Produk</th>
                <th className="px-4 py-3">Kategori</th>
                <th className="px-4 py-3">Barcode</th>
                <th className="px-4 py-3 text-right">Harga Jual</th>
                <th className="px-4 py-3 text-right">Stok</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {products.length === 0 ? (
                <tr>
                  <td colSpan={8} className="px-4 py-10 text-center text-slate-500">
                    Belum ada data produk yang sesuai.
                  </td>
                </tr>
              ) : (
                products.map((product) => (
                  <tr key={product.id} className="hover:bg-slate-50">
                    <td className="px-4 py-3 font-mono text-xs text-slate-700">{product.sku}</td>
                    <td className="px-4 py-3 font-medium text-slate-900">{product.name}</td>
                    <td className="px-4 py-3 text-slate-600">{product.category?.name || '-'}</td>
                    <td className="px-4 py-3 font-mono text-xs text-slate-500">{product.barcode || '-'}</td>
                    <td className="px-4 py-3 text-right font-medium text-slate-900">
                      {formatRupiah(product.price)}
                    </td>
                    <td className="px-4 py-3 text-right tabular-nums text-slate-700">{product.stock}</td>
                    <td className="px-4 py-3">
                      <span
                        className={`inline-flex rounded-full px-2.5 py-0.5 text-xs font-medium ${
                          product.is_active ? 'bg-emerald-100 text-emerald-800' : 'bg-slate-200 text-slate-700'
                        }`}
                      >
                        {product.is_active ? 'Aktif' : 'Nonaktif'}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex items-center gap-2">
                        <button
                          type="button"
                          onClick={() => openEditModal(product)}
                          className="rounded-md border border-slate-300 px-3 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100"
                        >
                          Edit
                        </button>
                        <button
                          type="button"
                          onClick={() => setDeleteTarget(product)}
                          className="rounded-md border border-red-200 px-3 py-1 text-xs font-medium text-red-700 hover:bg-red-50"
                        >
                          Hapus
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        </div>
      </div>

      {isModalOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4" role="dialog" aria-modal="true">
          <div className="w-full max-w-lg rounded-xl bg-white p-6 shadow-xl">
            <h2 className="text-lg font-semibold text-slate-900">
              {editing ? 'Edit Produk' : 'Tambah Produk'}
            </h2>
            {bannerError && (
              <div className="mt-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">
                {bannerError}
              </div>
            )}
            <form onSubmit={handleSubmit} className="mt-4 space-y-4">
              <div>
                <label htmlFor="prod-name" className="mb-1 block text-xs font-medium text-slate-700">
                  Nama Produk <span className="text-red-600">*</span>
                </label>
                <input
                  id="prod-name"
                  type="text"
                  required
                  value={form.name}
                  onChange={(e) => setForm({ ...form, name: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                />
                {errors.name && <p className="mt-1 text-xs text-red-600">{errors.name}</p>}
              </div>

              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div>
                  <label htmlFor="prod-sku" className="mb-1 block text-xs font-medium text-slate-700">
                    SKU <span className="text-red-600">*</span>
                  </label>
                  <input
                    id="prod-sku"
                    type="text"
                    required
                    value={form.sku}
                    onChange={(e) => setForm({ ...form, sku: e.target.value })}
                    placeholder="MNM-001"
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-sm focus:border-slate-500 focus:outline-none"
                  />
                  {errors.sku && <p className="mt-1 text-xs text-red-600">{errors.sku}</p>}
                </div>

                <div>
                  <label htmlFor="prod-barcode" className="mb-1 block text-xs font-medium text-slate-700">
                    Barcode (opsional)
                  </label>
                  <input
                    id="prod-barcode"
                    type="text"
                    value={form.barcode}
                    onChange={(e) => setForm({ ...form, barcode: e.target.value })}
                    placeholder="8991001000011"
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-sm focus:border-slate-500 focus:outline-none"
                  />
                  {errors.barcode && <p className="mt-1 text-xs text-red-600">{errors.barcode}</p>}
                </div>
              </div>

              <div>
                <label htmlFor="prod-category" className="mb-1 block text-xs font-medium text-slate-700">
                  Kategori
                </label>
                <select
                  id="prod-category"
                  value={form.category_id}
                  onChange={(e) => setForm({ ...form, category_id: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                >
                  <option value="">-- Tanpa Kategori --</option>
                  {categories.map((cat) => (
                    <option key={cat.id} value={String(cat.id)}>
                      {cat.name}
                    </option>
                  ))}
                </select>
                {errors.category_id && <p className="mt-1 text-xs text-red-600">{errors.category_id}</p>}
              </div>

              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <div>
                  <label htmlFor="prod-price" className="mb-1 block text-xs font-medium text-slate-700">
                    Harga Jual (Rupiah) <span className="text-red-600">*</span>
                  </label>
                  <input
                    id="prod-price"
                    type="number"
                    min={0}
                    step={1}
                    required
                    value={form.price}
                    onChange={(e) => setForm({ ...form, price: e.target.value })}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm tabular-nums focus:border-slate-500 focus:outline-none"
                  />
                  {previewPrice !== null && !Number.isNaN(previewPrice) && previewPrice >= 0 && (
                    <p className="mt-1 text-xs text-slate-500">Tampilan: {formatRupiah(previewPrice)}</p>
                  )}
                  {errors.price && <p className="mt-1 text-xs text-red-600">{errors.price}</p>}
                </div>

                <div>
                  <label htmlFor="prod-stock" className="mb-1 block text-xs font-medium text-slate-700">
                    Stok <span className="text-red-600">*</span>
                  </label>
                  <input
                    id="prod-stock"
                    type="number"
                    min={0}
                    step={1}
                    required
                    value={form.stock}
                    onChange={(e) => setForm({ ...form, stock: e.target.value })}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm tabular-nums focus:border-slate-500 focus:outline-none"
                  />
                  {errors.stock && <p className="mt-1 text-xs text-red-600">{errors.stock}</p>}
                </div>
              </div>

              <label className="flex items-center gap-2 text-sm text-slate-700">
                <input
                  type="checkbox"
                  checked={form.is_active}
                  onChange={(e) => setForm({ ...form, is_active: e.target.checked })}
                  className="rounded border-slate-300"
                />
                Produk aktif
              </label>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={closeModal}
                  disabled={submitting}
                  className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50"
                >
                  Batal
                </button>
                <button
                  type="submit"
                  disabled={submitting}
                  className="rounded-lg bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-50"
                >
                  {submitting ? 'Menyimpan...' : 'Simpan'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {deleteTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4" role="dialog" aria-modal="true">
          <div className="w-full max-w-sm rounded-xl bg-white p-6 shadow-xl">
            <h2 className="text-lg font-semibold text-slate-900">Hapus Produk?</h2>
            <p className="mt-2 text-sm text-slate-600">
              Produk <span className="font-medium text-slate-900">{deleteTarget.name}</span> ({deleteTarget.sku}) akan dihapus.
              Produk yang sudah tercatat di transaksi tidak dapat dihapus.
            </p>
            <div className="mt-5 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setDeleteTarget(null)}
                disabled={deleting}
                className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50"
              >
                Batal
              </button>
              <button
                type="button"
                onClick={confirmDelete}
                disabled={deleting}
                className="rounded-lg bg-red-600 px-4 py-2 text-sm font-medium text-white hover:bg-red-700 disabled:opacity-50"
              >
                {deleting ? 'Menghapus...' : 'Ya, Hapus'}
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
