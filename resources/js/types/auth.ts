export type UserRole = 'admin' | 'input_barang' | 'kasir';

export interface AuthUser {
  id: string;
  name: string;
  email: string;
  role: UserRole;
  role_label?: string;
}

export function getRoleLabel(role?: string): string {
  switch (role) {
    case 'admin':
      return 'Admin';
    case 'input_barang':
      return 'Tukang Input Barang';
    default:
      return 'Petugas Kasir';
  }
}

export function getDefaultHomePath(role?: string): string {
  return role === 'input_barang' ? '/products' : '/pos';
}
