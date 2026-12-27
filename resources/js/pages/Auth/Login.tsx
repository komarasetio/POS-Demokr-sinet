import React, { useState } from 'react';
import { Head } from '@inertiajs/react';
import { getDefaultHomePath, type UserRole } from '../../types/auth';
import type { FieldErrors } from '../../types/catalog';

interface LoginPageProps {
  store_name?: string;
}

const ROLE_CARDS: Array<{
  role: UserRole;
  label: string;
  email: string;
  password: string;
  access: string;
}> = [
  {
    role: 'admin',
    label: 'Admin',
    email: 'admin@pos.local',
    password: 'admin12345',
    access: 'Akses penuh: Kasir, Produk, Kategori, Riwayat, Laporan',
  },
  {
    role: 'input_barang',
    label: 'Tukang Input Barang',
    email: 'barang@pos.local',
    password: 'barang12345',
    access: 'Katalog saja: Produk & Kategori',
  },
  {
    role: 'kasir',
    label: 'Petugas Kasir',
    email: 'kasir@pos.local',
    password: 'kasir12345',
    access: 'Transaksi saja: Kasir (POS), Riwayat & Laporan',
  },
];

export default function Login({ store_name = 'Toko Demokr@sinet' }: LoginPageProps) {
  const [mode, setMode] = useState<'login' | 'register'>('login');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<UserRole>('kasir');
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErrorMsg('');
    setFieldErrors({});
    setLoading(true);

    const endpoint = mode === 'login' ? '/login' : '/register';
    const body =
      mode === 'login'
        ? { email: email.trim(), password }
        : { name: name.trim(), email: email.trim(), password, role };

    try {
      const response = await fetch(endpoint, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          Accept: 'application/json',
        },
        body: JSON.stringify(body),
      });

      const payload = await response.json();
      if (!response.ok) {
        setFieldErrors(payload?.errors ?? {});
        setErrorMsg(payload?.message ?? 'Autentikasi gagal.');
        return;
      }

      const targetPath = payload?.redirect_to || getDefaultHomePath(payload?.user?.role);
      window.location.href = targetPath;
    } catch {
      setErrorMsg('Tidak dapat terhubung ke server.');
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Head title={mode === 'login' ? `Masuk — ${store_name}` : `Daftar — ${store_name}`} />
      <div className="flex min-h-screen items-center justify-center bg-slate-100 p-4">
        <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-8 shadow-sm">
          <div className="text-center">
            <p className="text-xs font-bold uppercase tracking-wider text-slate-500">{store_name}</p>
            <h1 className="mt-1 text-2xl font-bold text-slate-900">
              {mode === 'login' ? 'Masuk ke Sistem Kasir' : 'Buat Akun Baru'}
            </h1>
            <p className="mt-1 text-sm text-slate-500">
              Autentikasi &amp; hak akses terintegrasi
            </p>
          </div>

          <div className="mt-6 grid grid-cols-2 rounded-lg bg-slate-100 p-1 text-sm">
            <button
              type="button"
              onClick={() => {
                setMode('login');
                setErrorMsg('');
                setFieldErrors({});
              }}
              className={`rounded-md py-1.5 font-medium transition ${
                mode === 'login' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900'
              }`}
            >
              Masuk
            </button>
            <button
              type="button"
              onClick={() => {
                setMode('register');
                setErrorMsg('');
                setFieldErrors({});
              }}
              className={`rounded-md py-1.5 font-medium transition ${
                mode === 'register' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-600 hover:text-slate-900'
              }`}
            >
              Daftar
            </button>
          </div>

          {errorMsg && (
            <div className="mt-4 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800">
              {errorMsg}
            </div>
          )}

          <form onSubmit={handleSubmit} className="mt-5 space-y-4">
            {mode === 'register' && (
              <>
                <div>
                  <label htmlFor="auth-name" className="mb-1 block text-xs font-medium text-slate-700">
                    Nama Lengkap
                  </label>
                  <input
                    id="auth-name"
                    type="text"
                    required
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="Contoh: Budi Santoso"
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                  />
                  {fieldErrors.name && <p className="mt-1 text-xs text-red-600">{fieldErrors.name}</p>}
                </div>

                <div>
                  <label htmlFor="auth-role" className="mb-1 block text-xs font-medium text-slate-700">
                    Role / Hak Akses
                  </label>
                  <select
                    id="auth-role"
                    value={role}
                    onChange={(e) => setRole(e.target.value as UserRole)}
                    className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
                  >
                    <option value="kasir">Petugas Kasir (Kasir, Riwayat &amp; Laporan)</option>
                    <option value="input_barang">Tukang Input Barang (Produk &amp; Kategori)</option>
                    <option value="admin">Admin (Akses Penuh)</option>
                  </select>
                  {fieldErrors.role && <p className="mt-1 text-xs text-red-600">{fieldErrors.role}</p>}
                </div>
              </>
            )}

            <div>
              <label htmlFor="auth-email" className="mb-1 block text-xs font-medium text-slate-700">
                Email
              </label>
              <input
                id="auth-email"
                type="email"
                required
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="kasir@pos.local"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
              />
              {fieldErrors.email && <p className="mt-1 text-xs text-red-600">{fieldErrors.email}</p>}
            </div>

            <div>
              <label htmlFor="auth-password" className="mb-1 block text-xs font-medium text-slate-700">
                Kata Sandi
              </label>
              <input
                id="auth-password"
                type="password"
                required
                minLength={8}
                autoComplete={mode === 'login' ? 'current-password' : 'new-password'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Minimal 8 karakter"
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-slate-500 focus:outline-none"
              />
              {fieldErrors.password && <p className="mt-1 text-xs text-red-600">{fieldErrors.password}</p>}
            </div>

            <button
              type="submit"
              disabled={loading}
              className="w-full rounded-lg bg-slate-900 py-2.5 text-sm font-semibold text-white transition hover:bg-slate-800 disabled:opacity-50"
            >
              {loading
                ? 'Memproses...'
                : mode === 'login'
                  ? 'Masuk'
                  : 'Daftar & Masuk'}
            </button>
          </form>

          {mode === 'login' && (
            <div className="mt-5 space-y-2 rounded-xl border border-slate-200 bg-slate-50 p-3 text-xs">
              <p className="font-semibold text-slate-700">Akun Demo &amp; Hak Akses (klik untuk isi):</p>
              <div className="space-y-1.5">
                {ROLE_CARDS.map((card) => (
                  <button
                    key={card.role}
                    type="button"
                    onClick={() => {
                      setEmail(card.email);
                      setPassword(card.password);
                      setErrorMsg('');
                      setFieldErrors({});
                    }}
                    className="w-full rounded-lg border border-slate-200 bg-white px-3 py-2 text-left transition hover:border-slate-400"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-semibold text-slate-900">{card.label}</span>
                      <span className="font-mono text-[11px] text-slate-500">
                        {card.email} / {card.password}
                      </span>
                    </div>
                    <p className="mt-0.5 text-[11px] text-slate-500">{card.access}</p>
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>
    </>
  );
}
