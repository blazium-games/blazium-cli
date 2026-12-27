// Plays each export in Chromium with stand-ins for the portals. No portal is contacted.
import { chromium } from 'playwright'; import http from 'node:http'; import fs from 'node:fs'; import path from 'node:path'; import zlib from 'node:zlib'; import { createDecipheriv } from 'node:crypto';
const TYPES = { '.html': 'text/html', '.js': 'text/javascript', '.wasm': 'application/wasm' };
let root = '';
const server = http.createServer((q, r) => { const f = path.join(root, decodeURIComponent(q.url.split('?')[0])); if (!fs.existsSync(f) || fs.statSync(f).isDirectory()) { r.writeHead(404); return r.end(); } r.writeHead(200, { 'content-type': TYPES[path.extname(f)] || 'application/octet-stream', 'content-length': fs.statSync(f).size }); fs.createReadStream(f).pipe(r); }).listen(8088);
const browser = await chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
const KEY = Buffer.from('AAECAwQFBgcICQoLDA0ODw==', 'base64');
let bad = 0;
const POKI = `window.sdk=[];const n=(c,v)=>(...a)=>{sdk.push(c);return v===undefined?undefined:Promise.resolve(v)};window.PokiSDK={init:n('init',true),setDebug:n('setDebug'),gameLoadingFinished:n('gameLoadingFinished'),gameplayStart:n('gameplayStart'),gameplayStop:n('gameplayStop'),commercialBreak:n('commercialBreak',null),rewardedBreak:n('rewardedBreak',REWARD),shareableURL:n('shareableURL','https://poki.com/x')};`;
const CRAZY = `window.sdk=[];const c=(x)=>()=>{sdk.push(x)};window.CrazyGames={SDK:{environment:'local',init:async()=>{sdk.push('init')},game:{gameplayStart:c('gameplayStart'),gameplayStop:c('gameplayStop'),loadingStart:c('loadingStart'),loadingStop:c('loadingStop')},ad:{requestAd:(k,b)=>{sdk.push('ad '+k);setTimeout(()=>{ if(k==='midgame') return b.adError({code:'unfilled',message:'No ad'}); b.adStarted(); setTimeout(b.adFinished,100); },50)}}}};`;
const AG = `window.ArmorGames=class{constructor(o){this.o=o;parent.sdk.push('new '+[o.user_id,o.auth_token,o.game_id].join())}async authenticateUser(){parent.sdk.push('authenticateUser');return{uid:'9',username:'Tess'}}async submitQuest(id,p){parent.sdk.push('submitQuest '+id+' '+p);return{state:'In Progress'}}};`;
async function run(name, dir, { query = '', reward = 'true', frame = false, expect, forbid = [], size = [1280, 720] }) {
  root = dir; const page = await browser.newPage({ viewport: { width: size[0], height: size[1] } }); const out = [], ng = [], saves = {}, outside = []; let bytes = 0;
  page.on('console', (m) => { const t = m.text(); if (t.startsWith('GAME')) out.push(t); else if (m.type() === 'error') out.push('CONSOLE ' + t.slice(0, 200)); });
  page.on('pageerror', (e) => out.push('PAGEERROR ' + String(e).slice(0, 200)));
  await page.route((u) => u.host !== '127.0.0.1:8088', async (route) => {
    const u = route.request().url(); outside.push(u.split('?')[0]);
    if (u.includes('poki-sdk')) return route.fulfill({ contentType: 'text/javascript', body: POKI.replace('REWARD', reward) });
    if (u.includes('crazygames-sdk')) return route.fulfill({ contentType: 'text/javascript', body: CRAZY });
    const cors = { 'access-control-allow-origin': '*' };
    if (u.startsWith('https://saves.example/')) return route.fulfill({ headers: cors, body: saves[u.split('/').pop()] });
    if (u.includes('gateway_v3.php')) {
      if (route.request().method() === 'OPTIONS') return route.fulfill({ headers: { ...cors, 'access-control-allow-headers': 'content-type' }, status: 204 });
      const raw = route.request().postData() || ''; const r = JSON.parse(raw.startsWith('{') ? raw : new URLSearchParams(raw).get('request')); let e = r.execute, sec = false, d;
      const reply = (o) => route.fulfill({ headers: cors, contentType: 'application/json', body: JSON.stringify(o) });
      if (!e) { ng.push('refused: no execute object'); return reply({ success: false, error: { message: 'no execute object' } }); }
      if (e.secure) { try { const b = Buffer.from(e.secure, 'base64'), c = createDecipheriv('aes-128-cbc', KEY, b.subarray(0, 16)); e = JSON.parse(Buffer.concat([c.update(b.subarray(16)), c.final()])); sec = true; } catch { ng.push('refused: cannot decrypt'); return reply({ success: false, error: { message: 'cannot decrypt' } }); } }
      ng.push((sec ? 'secure ' : '') + e.component + ' ' + JSON.stringify(e.parameters));
      if (e.component === 'App.checkSession') d = { success: true, session: { id: 'S1', expired: false, user: { id: 7, name: 'Tess' } } };
      else if (e.component === 'App.startSession') d = { success: true, session: { id: 'S2', expired: false, passport_url: 'https://www.newgrounds.io/passport?s=S2' } };
      else if (e.component === 'CloudSave.setData') { saves[e.parameters.id] = e.parameters.data; d = { success: true, slot: { id: 1 } }; }
      else if (e.component === 'CloudSave.loadSlot') d = { success: true, slot: { id: 1, url: 'https://saves.example/1' } };
      else d = { success: true };
      return reply({ success: true, result: { component: e.component, data: d } });
    }
    return route.abort();
  });
  page.on('response', async (r) => { if (r.url().includes('127.0.0.1')) bytes += Number(r.headers()['content-length'] || 0); });
  const t0 = Date.now();
  if (frame) { await page.route('**/host.html', (r) => r.fulfill({ contentType: 'text/html', body: `<body style="margin:0"><script>sdk=[];agi={};apiAuth={user_id:'9',auth_token:'T',game_id:'G'}</script><iframe src="/index.html" style="border:0;width:100%;height:100vh"></iframe>` })); await page.goto('http://127.0.0.1:8088/host.html'); }
  else await page.goto('http://127.0.0.1:8088/index.html' + query);
  let started = 0; for (let i = 0; i < 240 && !out.some((l) => l === 'GAME end'); i++) { if (!started && out.some((l) => l.startsWith('GAME start'))) started = Date.now() - t0; await page.waitForTimeout(250); }
  const sdk = await page.evaluate(() => window.sdk || []); await page.screenshot({ path: `shots/${name}.png` });
  const canvas = await page.frames().at(-1).evaluate(() => { const c = document.querySelector('canvas').getBoundingClientRect(); return [c.width, c.height].map(Math.round).join('x'); });
  const all = [...sdk.map((s) => 'SDK ' + s), ...ng.map((s) => 'NG ' + s), ...out]; const miss = [...expect, 'GAME end'].filter((e) => !all.some((l) => l.includes(e))), extra = forbid.filter((e) => all.some((l) => l.includes(e)));
  console.log(`\n--- ${name}: loaded in ${started} ms, ${(bytes / 1e6).toFixed(1)} MB until then, canvas ${canvas} in ${size.join('x')}, outside: ${[...new Set(outside)].join(' ') || 'none'}`); all.forEach((l) => console.log('  ' + l));
  if (canvas !== size.join('x')) miss.push('canvas size'); const ok = !miss.length && !extra.length; if (!ok) bad++; console.log(`RESULT ${name} ${ok ? 'ok' : 'FAILED missing: ' + miss.join(' | ') + ' unwanted: ' + extra.join(' | ')}`); await page.close();
}
const poki = ['SDK init', 'SDK gameLoadingFinished', 'SDK gameplayStart', 'SDK gameplayStop', 'SDK commercialBreak', 'GAME Poki paused', 'GAME Poki resumed'];
await run('poki-earned', 'out/Poki', { expect: [...poki, '"rewarded":true'] });
await run('poki-not-earned', 'out/Poki', { reward: 'false', expect: [...poki, '"rewarded":false'], forbid: ['"rewarded":true'] });
const ngs = ['NG secure Medal.unlock {"id":11}', 'NG secure ScoreBoard.postScore {"id":22,"value":500}', 'NG CloudSave.setData', '"key":"1","value":"level 3"'];
await run('newgrounds-with-session', 'out/Newgrounds', { query: '?ngio_session_id=S1', expect: ngs, forbid: ['NG refused'] });
await run('newgrounds-sign-in', 'out/Newgrounds', { expect: ['NG App.startSession', '"method":"logIn","payload":{"name":"Tess"}', ...ngs], forbid: ['NG refused'] });
await browser.close(); server.close(); process.exit(bad ? 1 : 0);
