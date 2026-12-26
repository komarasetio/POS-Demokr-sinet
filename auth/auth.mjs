import fs from 'node:fs';
import path from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { betterAuth } from 'better-auth';
import { getMigrations } from 'better-auth/db/migration';

const dbPath = process.env.DATABASE_PATH || path.join(process.cwd(), 'storage', 'pos.sqlite');
fs.mkdirSync(path.dirname(dbPath), { recursive: true });

const db = new DatabaseSync(dbPath);
db.exec('PRAGMA journal_mode = WAL; PRAGMA busy_timeout = 5000; PRAGMA foreign_keys = ON;');

const baseURL = process.env.BETTER_AUTH_URL || 'http://localhost:8080';
const secret =
  process.env.BETTER_AUTH_SECRET ||
  'dev-pos-better-auth-secret-change-in-production-32chars';

export const ALLOWED_ROLES = ['admin', 'input_barang', 'kasir'];

export const auth = betterAuth({
  database: db,
  baseURL,
  secret,
  trustedOrigins: [baseURL],
  emailAndPassword: {
    enabled: true,
    autoSignIn: true,
  },
  user: {
    additionalFields: {
      role: {
        type: 'string',
        required: false,
        defaultValue: 'kasir',
        input: true,
      },
    },
  },
});

const DEMO_ACCOUNTS = [
  { name: 'Admin Toko', email: 'admin@pos.local', password: 'admin12345', role: 'admin' },
  { name: 'Tukang Input Barang', email: 'barang@pos.local', password: 'barang12345', role: 'input_barang' },
  { name: 'Petugas Kasir', email: 'kasir@pos.local', password: 'kasir12345', role: 'kasir' },
];

export async function ensureAuthReady() {
  const { runMigrations } = await getMigrations(auth.options);
  await runMigrations();

  for (const acc of DEMO_ACCOUNTS) {
    const existing = db.prepare('SELECT id, role FROM user WHERE email = ?').get(acc.email);
    if (!existing) {
      await auth.api.signUpEmail({
        body: {
          name: acc.name,
          email: acc.email,
          password: acc.password,
          role: acc.role,
        },
      });
      console.log(`Better Auth: akun demo ${acc.email} (${acc.role}) dibuat.`);
    } else if (!existing.role) {
      db.prepare('UPDATE user SET role = ? WHERE id = ?').run(acc.role, existing.id);
    }
  }
}
