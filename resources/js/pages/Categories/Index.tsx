import React, { useState } from 'react';
import { Head, router } from '@inertiajs/react';
import AppNav from '../../components/AppNav';
import type { AuthUser } from '../../types/auth';
import type { Category, CategoryFilters, FieldErrors } from '../../types/catalog';

interface CategoriesPageProps {
  categories: Category[];
  filters: CategoryFilters;
  auth_user?: AuthUser;
}

interface CategoryFormState {
  name: string;
  slug: string;
  description: string;
  is_active: boolean;
}

const emptyForm: CategoryFormState = {
  name: '',
  slug: '',
  description: '',
  is_active: true,
};

export default function CategoriesIndex({ categories, filters, auth_user }: CategoriesPageProps) {
  const [search, setSearch] = useState(filters?.search ?? '');
  const [statusFilter, setStatusFilter] = useState(filters?.is_active ?? '');
  const [isModalOpen, setIsModalOpen] = useState(false);
  const [editing, setEditing] = useState<Category | null>(null);
  const [form, setForm] = useState<CategoryFormState>(emptyForm);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [bannerError, setBannerError] = useState<string>('');
  const [bannerSuccess, setBannerSuccess] = useState<string>('');
  const [submitting, setSubmitting] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<Category | null>(null);
  const [deleting, setDeleting] = useState(false);

  const applyFilter = (e?: React.FormEvent) => {
    e?.preventDefault();
    router.get(
      '/categories',
      {
        search: search.trim() || undefined,
        is_active: statusFilter || undefined,
      },
      { preserveState: true, replace: true }
    );
  };

  const resetFilter = () => {
    setSearch('');
    setStatusFilter('');
    router.get('/categories', {}, { preserveState: true, replace: true });
  };

  const openCreateModal = () => {
    setEditing(null);
    setForm(emptyForm);
    setErrors({});
    setBannerError('');
    setIsModalOpen(true);
  };

  const openEditModal = (category: Category) => {
    setEditing(category);
    setForm({
      name: category.name,
      slug: category.slug,
      description: category.description ?? '',
      is_active: category.is_active,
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
    setSubmitting(true);
    setErrors({});
    setBannerError('');
    setBannerSuccess('');

    const url = editing ? `/categories/${editing.id}` : '/categories';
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
          slug: form.slug,
          description: form.description,
          is_active: form.is_active,
        }),
      });

      const payload = await response.json();
      if (!response.ok) {
        setErrors(payload?.errors ?? {});
        setBannerError(payload?.message ?? 'Gagal menyimpan kategori.');
        return;
      }

      setIsModalOpen(false);
      setEditing(null);
      setBannerSuccess(payload?.message ?? 'Kategori berhasil disimpan.');
      router.reload({ only: ['categories', 'filters'] });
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
      const response = await fetch(`/categories/${deleteTarget.id}`, {
        method: 'DELETE',
        headers: {
          Accept: 'application/json',
          'X-Inertia': 'true',
        },
      });
      const payload = await response.json();
      if (!response.ok) {
        setBannerError(payload?.errors?.category ?? payload?.message ?? 'Kategori gagal dihapus.');
        setDeleteTarget(null);
        return;
      }

      setDeleteTarget(null);
      setBannerSuccess(payload?.message ?? 'Kategori berhasil dihapus.');
      router.reload({ only: ['categories', 'filters'] });
    } catch {
      setBannerError('Tidak dapat terhubung ke server. Silakan coba lagi.');
      setDeleteTarget(null);
    } finally {
      setDeleting(false);
    }
  };

  return (
    <>
      <Head title="Manajemen Kategori — Toko Demokr@sinet" />
      <div className="min-h-screen bg-slate-100">
        <AppNav
          active="categories"
          title="Manajemen Kategori"
          subtitle="Kelola kategori untuk pengelompokan produk di katalog POS."
          authUser={auth_user}
          extraActions={
            <button
              type="button"
              onClick={openCreateModal}
              className="rounded-lg bg-slate-900 px-3 py-1.5 text-sm font-medium text-white hover:bg-slate-800"
            >
              + Tambah Kategori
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
            <label htmlFor="category-search" className="mb-1 block text-xs font-medium text-slate-600">
              Cari Nama / Slug
            </label>
            <input
              id="category-search"
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Contoh: Minuman, Snack..."
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
            />
          </div>
          <div className="w-44">
            <label htmlFor="category-status" className="mb-1 block text-xs font-medium text-slate-600">
              Status
            </label>
            <select
              id="category-status"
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
                <th className="px-4 py-3">Nama</th>
                <th className="px-4 py-3">Slug</th>
                <th className="px-4 py-3">Deskripsi</th>
                <th className="px-4 py-3">Status</th>
                <th className="px-4 py-3 text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {categories.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-4 py-10 text-center text-slate-500">
                    Belum ada data kategori yang sesuai.
                  </td>
                </tr>
              ) : (
                categories.map((category) => (
                  <tr key={category.id} className="hover:bg-slate-50">
                    <td className="px-4 py-3 font-medium text-slate-900">{category.name}</td>
                    <td className="px-4 py-3 font-mono text-xs text-slate-600">{category.slug}</td>
                    <td className="px-4 py-3 text-slate-600">{category.description || '-'}</td>
                    <td className="px-4 py-3">
                      <span
                        className={`inline-flex rounded-full px-2.5 py-0.5 text-xs font-medium ${
                          category.is_active ? 'bg-emerald-100 text-emerald-800' : 'bg-slate-200 text-slate-700'
                        }`}
                      >
                        {category.is_active ? 'Aktif' : 'Nonaktif'}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex items-center gap-2">
                        <button
                          type="button"
                          onClick={() => openEditModal(category)}
                          className="rounded-md border border-slate-300 px-3 py-1 text-xs font-medium text-slate-700 hover:bg-slate-100"
                        >
                          Edit
                        </button>
                        <button
                          type="button"
                          onClick={() => setDeleteTarget(category)}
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
          <div className="w-full max-w-md rounded-xl bg-white p-6 shadow-xl">
            <h2 className="text-lg font-semibold text-slate-900">
              {editing ? 'Edit Kategori' : 'Tambah Kategori'}
            </h2>
            {bannerError && (
              <div className="mt-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">
                {bannerError}
              </div>
            )}
            <form onSubmit={handleSubmit} className="mt-4 space-y-4">
              <div>
                <label htmlFor="cat-name" className="mb-1 block text-xs font-medium text-slate-700">
                  Nama Kategori <span className="text-red-600">*</span>
                </label>
                <input
                  id="cat-name"
                  type="text"
                  required
                  value={form.name}
                  onChange={(e) => setForm({ ...form, name: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                />
                {errors.name && <p className="mt-1 text-xs text-red-600">{errors.name}</p>}
              </div>

              <div>
                <label htmlFor="cat-slug" className="mb-1 block text-xs font-medium text-slate-700">
                  Slug (opsional, otomatis dari nama)
                </label>
                <input
                  id="cat-slug"
                  type="text"
                  value={form.slug}
                  onChange={(e) => setForm({ ...form, slug: e.target.value })}
                  placeholder="minuman-dingin"
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 font-mono text-sm focus:border-slate-500 focus:outline-none"
                />
                {errors.slug && <p className="mt-1 text-xs text-red-600">{errors.slug}</p>}
              </div>

              <div>
                <label htmlFor="cat-desc" className="mb-1 block text-xs font-medium text-slate-700">
                  Deskripsi
                </label>
                <textarea
                  id="cat-desc"
                  rows={2}
                  value={form.description}
                  onChange={(e) => setForm({ ...form, description: e.target.value })}
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                />
              </div>

              <label className="flex items-center gap-2 text-sm text-slate-700">
                <input
                  type="checkbox"
                  checked={form.is_active}
                  onChange={(e) => setForm({ ...form, is_active: e.target.checked })}
                  className="rounded border-slate-300"
                />
                Kategori aktif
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
            <h2 className="text-lg font-semibold text-slate-900">Hapus Kategori?</h2>
            <p className="mt-2 text-sm text-slate-600">
              Kategori <span className="font-medium text-slate-900">{deleteTarget.name}</span> akan dihapus.
              Kategori yang masih digunakan produk tidak dapat dihapus.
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
