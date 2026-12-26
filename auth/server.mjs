import http from 'node:http';
import { toNodeHandler } from 'better-auth/node';
import { auth, ensureAuthReady } from './auth.mjs';

const port = Number(process.env.BETTER_AUTH_PORT || 8787);
const host = process.env.BETTER_AUTH_HOST || '127.0.0.1';
const authHandler = toNodeHandler(auth);

async function start() {
  await ensureAuthReady();

  const server = http.createServer((req, res) => {
    const url = new URL(req.url || '/', `http://${req.headers.host || 'localhost'}`);
    if (url.pathname === '/health') {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ status: 'ok' }));
      return;
    }
    if (url.pathname.startsWith('/api/auth')) {
      return authHandler(req, res);
    }
    res.writeHead(404, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ error: 'Not Found' }));
  });

  server.listen(port, host, () => {
    console.log(`Better Auth service listening on http://${host}:${port}`);
  });
}

start().catch((err) => {
  console.error('Better Auth gagal dijalankan:', err);
  process.exit(1);
});
