export interface Category {
  id: number;
  name: string;
  slug: string;
  description?: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface Product {
  id: number;
  category_id?: number | null;
  sku: string;
  barcode?: string;
  name: string;
  price: number;
  stock: number;
  is_active: boolean;
  category?: Pick<Category, 'id' | 'name' | 'slug'> | null;
  created_at: string;
  updated_at: string;
}

export interface CategoryFilters {
  search: string;
  is_active: string;
}

export interface ProductFilters {
  search: string;
  category_id: string;
  is_active: string;
}

export type FieldErrors = Record<string, string | undefined>;
