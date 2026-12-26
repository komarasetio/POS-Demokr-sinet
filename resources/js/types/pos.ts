import type { Category, Product } from './catalog';

export interface POSFilters {
  search: string;
  category_id: string;
}

export interface CartItem {
  product: Product;
  qty: number;
}

export type DiscountMode = 'amount' | 'percent';
export type PaymentMethod = 'cash' | 'qris' | 'transfer' | 'card';

export interface TransactionItemRecord {
  id: number;
  transaction_id: number;
  product_id: number;
  product_name: string;
  unit_price: number;
  qty: number;
  subtotal: number;
}

export interface TransactionRecord {
  id: number;
  invoice_number: string;
  idempotency_key?: string;
  subtotal: number;
  discount: number;
  total: number;
  paid_amount: number;
  change_amount: number;
  payment_method: string;
  status: string;
  notes?: string;
  items?: TransactionItemRecord[];
  created_at: string;
}

export interface POSPageProps {
  products: Product[];
  categories: Category[];
  filters: POSFilters;
}
