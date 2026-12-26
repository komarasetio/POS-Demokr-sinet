const rupiahFormatter = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  minimumFractionDigits: 0,
  maximumFractionDigits: 0,
});

/**
 * Memformat nominal integer (Rupiah bulat) untuk tampilan UI.
 * Contoh: 15000 -> "Rp 15.000"
 */
export function formatRupiah(amount: number): string {
  if (!Number.isFinite(amount)) {
    return rupiahFormatter.format(0);
  }
  return rupiahFormatter.format(Math.trunc(amount));
}

/**
 * Mengurai string input angka bulat menjadi integer non-negatif atau null bila kosong.
 */
export function parseNonNegativeInt(raw: string): number | null {
  const cleaned = raw.trim();
  if (cleaned === '') {
    return null;
  }
  const parsed = Number(cleaned);
  if (!Number.isInteger(parsed)) {
    return Number.NaN;
  }
  return parsed;
}
