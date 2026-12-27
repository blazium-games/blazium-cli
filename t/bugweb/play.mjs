import { chromium } from 'playwright'; import http from 'node:http'; import fs from 'node:fs'; import path from 'node:path';
const T = { '.html': 'text/html', '.js': 'text/javascript', '.wasm': 'application/wasm' }, SESSION = '0123456789abcdef0123456789abcdef';
const s = http.createServer((q, r) => { const f = path.join('out', q.url === '/' ? 'index.html' : q.url.split('?')[0]); if (!fs.existsSync(f)) { r.writeHead(404); return r.end(); } r.writeHead(200, { 'content-type': T[path.extname(f)] || 'application/octet-stream' }); fs.createReadStream(f).pipe(r); }).listen(8088);
const b = await chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] }); const p = await b.newPage(); const log = [], asked = []; let end = false;
await p.route((u) => u.host !== '127.0.0.1:8088', (r) => r.abort()); // nothing leaves the computer
p.on('console', (m) => { const t = m.text().trim(); if (t.startsWith('ASKED bugs.report ')) asked.push(JSON.parse(t.slice(18))); log.push(t); console.log(t.slice(0, 400)); if (t.startsWith('GAME end')) end = true; }); p.on('pageerror', (e) => console.log('PAGE', String(e)));
await p.goto('http://127.0.0.1:8088/', { waitUntil: 'commit' }); await p.waitForFunction(() => typeof window.Blazium !== 'undefined');
await p.evaluate((session) => { let n = 0; Object.assign(window.Blazium, { version: '1.4.0', getSessionId: () => session, godotCall: (m, a, f) => { console.log('ASKED ' + m + ' ' + a); const lost = m === 'bugs.report' && n++ === 0;
  setTimeout(() => f(JSON.stringify(lost ? { ok: false, error: { code: 'NETWORK', message: 'lost', retryable: true } } : { ok: true, data: { signed_in: false, guest: true, game_uid: 'g1' } })), 50); } }); }, SESSION);
for (let i = 0; i < 240 && !end; i++) await p.waitForTimeout(500); await b.close(); s.close();
if (!end) { console.log('VERDICT ERROR the game did not run to its end'); process.exit(2); }
const said = (w, k) => { const l = log.find((x) => x.startsWith(`GAME ${w} ${k} `) || (w === 'busy' && x.startsWith('GAME busy '))); return l ? JSON.parse(l.slice(l.indexOf('{'))) : {}; };
const good = (w, ok, more = '') => console.log(`VERDICT ${ok ? 'PASS' : 'FAIL'} ${w}${ok ? '' : ' ' + more}`);
const kinds = ['lost', 'again', 'new', 'other', 'yes', 'no'];
good('report_bug returns ok and pending at once, busy during a report, and the signal brings the answer of the page', kinds.every((k) => said('returned', k).ok === true && said('returned', k).pending === true) && said('busy').code === 'busy' && said('finished', 'lost').ok === false && kinds.slice(1).every((k) => said('finished', k).ok === true), JSON.stringify([said('returned', 'lost'), said('busy').code, said('finished', 'again')]));
const id = asked.map((a) => a.report_id);
good('a report that did not arrive keeps its id, every other one gets a new id', asked.length === 6 && /^[0-9a-f]{32}$/.test(id[0]) && id[0] === id[1] && new Set(id.slice(1)).size === 5, `ids ${id.map((i) => String(i).slice(0, 6))}`);
good('the play session is named only after a yes to usage events', asked.length === 6 && asked.map((a) => a.session_id || '').join() === ['', '', '', '', SESSION, ''].join(), `sessions ${asked.map((a) => String(a.session_id || '-').slice(0, 6))}`);
