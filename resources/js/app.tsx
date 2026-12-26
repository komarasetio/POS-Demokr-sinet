import '../css/app.css';
import React from 'react';
import { createRoot } from 'react-dom/client';
import { createInertiaApp } from '@inertiajs/react';

const pages = import.meta.glob('./pages/**/*.tsx');

createInertiaApp({
  title: (title) => (title ? `${title} — POS` : 'POS'),
  resolve: async (name) => {
    const importer = pages[`./pages/${name}.tsx`];
    if (!importer) {
      throw new Error(`Halaman Inertia tidak ditemukan: ${name}`);
    }
    const module = (await importer()) as { default: React.ComponentType<any> };
    return module.default;
  },
  setup({ el, App, props }) {
    createRoot(el).render(<App {...props} />);
  },
});
