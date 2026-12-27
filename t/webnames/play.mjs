import { chromium } from 'playwright'; import http from 'node:http'; import fs from 'node:fs'; import path from 'node:path';
const T = { '.html': 'text/html', '.js': 'text/javascript', '.wasm': 'application/wasm' };
const s = http.createServer((q, r) => { const f = path.join('out', q.url === '/' ? 'index.html' : q.url.split('?')[0]); if (!fs.existsSync(f)) { r.writeHead(404); return r.end(); } r.writeHead(200, { 'content-type': T[path.extname(f)] || 'application/octet-stream' }); fs.createReadStream(f).pipe(r); }).listen(8088);
const b = await chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] }); const p = await b.newPage(); let end = false;
p.on('console', (m) => { console.log(m.text().trim()); if (m.text().startsWith('GAME other end')) end = true; }); p.on('pageerror', (e) => console.log('PAGE', String(e)));
// The page answers like blazium-sdk.js: always a little later.
await p.goto('http://127.0.0.1:8088/', { waitUntil: 'commit' }); await p.waitForFunction(() => typeof window.Blazium !== 'undefined');
await p.evaluate(() => { Object.assign(window.Blazium, { version: '1.0.0', godotCall: (m, a, f) => { console.log('ASKED ' + m); Promise.resolve().then(() => f({ ok: true, state: 'signed_in', data: { state: 'signed_in' } })); } }); });
for (let i = 0; i < 180 && !end; i++) await p.waitForTimeout(500); await b.close(); s.close();
