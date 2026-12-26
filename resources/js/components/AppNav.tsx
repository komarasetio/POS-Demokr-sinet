import React from 'react';
import { Link } from '@inertiajs/react';
import LogoutButton from './LogoutButton';
import { getRoleLabel, type AuthUser, type UserRole } from '../types/auth';

type NavKey = 'pos' | 'products' | 'categories' | 'transactions' | 'reports';

interface NavItem {
  key: NavKey;
  href: string;
  label: string;
  roles: UserRole[];
}

const NAV_ITEMS: NavItem[] = [
  { key: 'pos', href: '/pos', label: 'Kasir', roles: ['admin', 'kasir'] },
  { key: 'products', href: '/products', label: 'Produk', roles: ['admin', 'input_barang'] },
  { key: 'categories', href: '/categories', label: 'Kategori', roles: ['admin', 'input_barang'] },
  { key: 'transactions', href: '/transactions', label: 'Riwayat', roles: ['admin', 'kasir'] },
  { key: 'reports', href: '/reports', label: 'Laporan', roles: ['admin', 'kasir'] },
];

function roleBadgeClass(role?: UserRole): string {
  switch (role) {
    case 'admin':
      return 'bg-purple-100 text-purple-800 border-purple-200';
    case 'input_barang':
      return 'bg-amber-100 text-amber-800 border-amber-200';
    default:
      return 'bg-emerald-100 text-emerald-800 border-emerald-200';
  }
}

interface AppNavProps {
  active: NavKey;
  title: string;
  subtitle?: string;
  storeName?: string;
  authUser?: AuthUser;
  extraActions?: React.ReactNode;
}

export default function AppNav({
  active,
  title,
  subtitle,
  storeName = 'Toko Demokr@sinet',
  authUser,
  extraActions,
}: AppNavProps) {
  const currentRole: UserRole = authUser?.role ?? 'admin';
  const visibleItems = NAV_ITEMS.filter((item) => item.roles.includes(currentRole));

  return (
    <header className="no-print border-b border-slate-200 bg-white">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-6 py-3">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs font-bold uppercase tracking-wider text-slate-500">
              {storeName}
            </span>
            {authUser && (
              <span
                className={`inline-flex items-center rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${roleBadgeClass(currentRole)}`}
              >
                {authUser.name} • {authUser.role_label ?? getRoleLabel(currentRole)}
              </span>
            )}
          </div>
          <h1 className="text-lg font-semibold text-slate-900">{title}</h1>
          {subtitle && <p className="text-xs text-slate-500">{subtitle}</p>}
        </div>

        <nav className="flex flex-wrap items-center gap-2 text-sm">
          {visibleItems.map((item) => (
            <Link
              key={item.key}
              href={item.href}
              className={
                active === item.key
                  ? 'rounded-lg bg-slate-900 px-3 py-1.5 font-medium text-white'
                  : 'rounded-lg border border-slate-300 bg-white px-3 py-1.5 font-medium text-slate-700 hover:bg-slate-50'
              }
            >
              {item.label}
            </Link>
          ))}
          {extraActions}
          <LogoutButton />
        </nav>
      </div>
    </header>
  );
}
