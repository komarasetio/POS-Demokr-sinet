import React from 'react';
import { Head, Link } from '@inertiajs/react';
import LogoutButton from '../../components/LogoutButton';
import { getRoleLabel, type AuthUser } from '../../types/auth';

interface ForbiddenProps {
  store_name?: string;
  home_path?: string;
  required_roles?: string[];
  auth_user?: AuthUser;
}

export default function Forbidden({
  store_name = 'Toko Demokr@sinet',
  home_path = '/pos',
  required_roles = [],
  auth_user,
}: ForbiddenProps) {
  return (
    <>
      <Head title="Akses Ditolak" />
      <div className="flex min-h-screen items-center justify-center bg-slate-100 p-4">
        <div className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-8 text-center shadow-sm">
          <p className="text-xs font-bold uppercase tracking-wider text-slate-500">{store_name}</p>
          <p className="mt-3 text-4xl font-bold text-red-600">403</p>
          <h1 className="mt-2 text-xl font-semibold text-slate-900">Akses Halaman Ditolak</h1>
          <p className="mt-2 text-sm text-slate-600">
            Role Anda saat ini (<span className="font-semibold text-slate-900">{auth_user?.role_label ?? getRoleLabel(auth_user?.role)}</span>) tidak memiliki hak akses ke halaman ini.
          </p>
          {required_roles.length > 0 && (
            <p className="mt-2 rounded-lg bg-slate-50 px-3 py-2 text-xs text-slate-600">
              Hak akses yang diizinkan: <span className="font-semibold">{required_roles.join(', ')}</span>
            </p>
          )}
          <div className="mt-6 flex items-center justify-center gap-3">
            <Link
              href={home_path}
              className="rounded-lg bg-slate-900 px-4 py-2 text-sm font-semibold text-white hover:bg-slate-800"
            >
              Kembali ke Beranda
            </Link>
            <LogoutButton />
          </div>
        </div>
      </div>
    </>
  );
}
