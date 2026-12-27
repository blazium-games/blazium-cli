import { gzipSync } from 'node:zlib';
// Plays each export in Chromium with stand-ins for the portals. No portal is contacted.
import { chromium } from 'playwright'; import http from 'node:http'; import fs from 'node:fs'; import path from 'node:path'; import zlib from 'node:zlib'; import { createDecipheriv } from 'node:crypto';
const TYPES = { '.html': 'text/html', '.js': 'text/javascript', '.wasm': 'application/wasm' };
let root = '', policy = '', extra = {};
const server = http.createServer((q, r) => { const f = path.join(root, decodeURIComponent(q.url.split('?')[0])); if (!fs.existsSync(f) || fs.statSync(f).isDirectory()) { r.writeHead(404); return r.end(); } r.writeHead(200, { 'content-type': TYPES[path.extname(f)] || 'application/octet-stream', 'content-length': fs.statSync(f).size, ...(policy ? { 'content-security-policy': policy } : {}) }); fs.createReadStream(f).pipe(r); }).listen(8088);
const browser = await chromium.launch({ args: ['--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
const KEY = Buffer.from('AAECAwQFBgcICQoLDA0ODw==', 'base64');
let bad = 0;
const YT = `window.sdk=[];const cb={};window.fire=()=>{cb.pause();cb.resume();cb.audio&&cb.audio(false)};window.ytgame={IN_PLAYABLES_ENV:true,ads:ADS,SDK_VERSION:'1',game:{firstFrameReady(){sdk.push('firstFrameReady')},gameReady(){sdk.push('gameReady')},loadData:async()=>{if(FAIL)throw new Error('load failed');return 'old'},saveData:async(d)=>{sdk.push('saveData '+d);if(FAIL)throw new Error('save failed')}},engagement:{sendScore:async(s)=>{sdk.push('sendScore '+s.value)}},system:{getLanguage:async()=>'de-DE',isAudioEnabled:()=>true,onPause(f){cb.pause=f},onResume(f){cb.resume=f},onAudioEnabledChange(f){cb.audio=f}}};`;
const TG = `window.sdk=[];const ev={};window.fire=()=>{for(const n of ['deactivated','activated'])ev[n]&&ev[n]()};const V=FAIL?7:8;window.Telegram={WebApp:{initData:'signed',themeParams:{bg_color:'#fff'},viewportHeight:700,viewportStableHeight:690,safeAreaInset:{top:20,bottom:5,left:0,right:0},contentSafeAreaInset:{top:46,bottom:0,left:0,right:0},isVersionAtLeast:(v)=>V>=parseFloat(v),ready(){sdk.push('ready')},expand(){sdk.push('expand')},disableVerticalSwipes(){sdk.push('disableVerticalSwipes')},onEvent(n,f){ev[n]=f},requestFullscreen(){if(V<8)throw new Error('WebAppMethodUnsupported');sdk.push('requestFullscreen')},sendData(d){if(!d)throw new Error('WebAppDataInvalid');sdk.push('sendData '+d)}}};`;
const FB = `window.sdk=[];let last=0,begun=false;const cb={};window.fire=()=>{cb.p&&cb.p();cb.r&&cb.r()};window.FBInstant={initializeAsync:async()=>{sdk.push('initializeAsync')},setLoadingProgress(p){last=p},startGameAsync:async()=>{sdk.push('startGameAsync after '+last+' percent');begun=true},getLocale:()=>'en_US',getEntryPointData:()=>({a:1}),onPause(f){cb.p=f},onResume(f){cb.r=f},player:{getID:()=>'77'},context:{getID:()=>begun?'C9':null}};`;
// The Discord app around the game. It answers only calls that its documentation allows.
const DISCORD = `sdk=[];addEventListener('message',(e)=>{const [op,b]=e.data;const say=(m)=>e.source.postMessage([1,m],'*');if(op===0){sdk.push('handshake '+b.client_id+' '+b.frame_id);return say({cmd:'DISPATCH',evt:'READY',data:{v:1}})}if(op!==1)return;sdk.push(b.cmd+' '+JSON.stringify(b.args));if(b.cmd==='AUTHENTICATE'){if(b.args.access_token!=='TOKEN')return say({cmd:b.cmd,evt:'ERROR',nonce:b.nonce,data:{code:4009,message:'Invalid token'}});return say({cmd:b.cmd,evt:null,nonce:b.nonce,data:{access_token:'TOKEN',user:{id:'5551',username:'Tess'}}})}if(b.cmd==='SET_ACTIVITY'&&REFUSE)return say({cmd:b.cmd,evt:'ERROR',nonce:b.nonce,data:{message:'Missing scope'}});say({cmd:b.cmd,evt:null,nonce:b.nonce,data:{}})});`;
const SDK = `export class DiscordSDK{constructor(){this.commands={authenticate:async(a)=>{parent.sdk.push('authenticate '+Object.keys(a).join());if(!a.access_token)throw new Error('no token')},setActivity:async()=>{}}}ready(){return Promise.resolve()}}`;
const ONLY = process.env.ONLY;
// YouTube around an ad: it pauses the game while the ad runs.
const AD = (reward) => `{requestInterstitialAd:async()=>{sdk.push('interstitial');cb.pause();await new Promise((r)=>setTimeout(r,100));cb.resume()},requestRewardedAd:async(id)=>{sdk.push('rewarded '+id);${reward}}}`;
let adsNow = 'undefined';
async function run(name, dir, o) {
  if (ONLY && !name.startsWith(ONLY)) return;
  let late; const end = new Promise((_, no) => { late = setTimeout(() => no(new Error('no end after 150 seconds')), 150000); });
  try { await Promise.race([play(name, dir, o), end]); } catch (e) { bad++; console.log(`RESULT ${name} FAILED ${e}`); } clearTimeout(late);
}
async function play(name, dir, { query = '', fail = false, dead = false, discord = false, csp = false, sdkAllowed = false, blocked = false, expect, forbid = [], size = [1280, 720] }) {
  root = dir; const page = await browser.newPage({ viewport: { width: size[0], height: size[1] } }); const out = [], ng = [], saves = {}, outside = []; let bytes = 0;
  page.on('console', (m) => { const t = m.text(); if (t.startsWith('GAME')) out.push(t); else if (m.type() === 'error') out.push('CONSOLE ' + t.slice(0, 200)); });
  page.on('pageerror', (e) => out.push('PAGEERROR ' + String(e).slice(0, 200)));
  await page.route((u) => u.host !== '127.0.0.1:8088', async (route) => {
    const u = route.request().url(); outside.push(u.split('?')[0]);
    const js = (body) => route.fulfill({ contentType: 'text/javascript', headers: { 'access-control-allow-origin': '*' }, body: body.replaceAll('FAIL', String(fail)) });
    if (blocked) return route.abort();
    if (u.includes('youtube.com/game_api')) return js(YT.replace('ADS', adsNow));
    if (u.includes('telegram-web-app')) return js(TG);
    if (u.includes('fbinstant')) return js(FB);
    if (u.includes('jsdelivr') && sdkAllowed) return js(SDK);
    for (const [host, body] of Object.entries(extra)) if (u.includes(host)) return js(body);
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
      else if (e.component === 'CloudSave.setData') { saves[e.parameters.id] = e.parameters.data; d = { success: true, slot: { id: 1 } }; }
      else if (e.component === 'CloudSave.loadSlot') d = { success: true, slot: { id: 1, url: 'https://saves.example/1' } };
      else d = { success: true };
      return reply({ success: true, result: { component: e.component, data: d } });
    }
    return route.abort();
  });
  page.on('response', async (r) => { if (r.url().includes('127.0.0.1')) bytes += Number(r.headers()['content-length'] || 0); });
  const t0 = Date.now();
  policy = csp ? "script-src 'self' 'unsafe-inline' 'unsafe-eval' blob:; connect-src 'self' blob: data:" : '';
  if (discord) { await page.route('**/host.html', (r) => r.fulfill({ contentType: 'text/html', body: `<body style="margin:0"><script>${DISCORD.replace('REFUSE', String(fail))}</script><iframe src="/index.html?frame_id=F1&instance_id=I1" style="border:0;width:100%;height:100vh"></iframe>` })); await page.goto('http://127.0.0.1:8088/host.html'); }
  else await page.goto('http://127.0.0.1:8088/index.html' + query);
  let started = 0; let fired = false; for (let i = 0; i < (dead ? 80 : 240) && !out.some((l) => l === 'GAME end'); i++) { if (!started && out.some((l) => l.startsWith('GAME start'))) started = Date.now() - t0; if (!fired && out.includes('GAME events')) { fired = true; await page.evaluate(() => window.fire && window.fire()); } await page.waitForTimeout(250); }
  const sdk = await page.evaluate(() => window.sdk || []); await page.screenshot({ path: `shots/${name}.png` });
  const canvas = await page.frames().at(-1).evaluate(() => { const c = document.querySelector('canvas').getBoundingClientRect(); return [c.width, c.height].map(Math.round).join('x'); });
  const all = [...sdk.map((s) => 'SDK ' + s), ...ng.map((s) => 'NG ' + s), ...out]; const miss = [...expect, ...(dead ? [] : ['GAME end'])].filter((e) => !all.some((l) => l.includes(e))), unwanted = [...forbid, ...(dead ? ['GAME start'] : [])].filter((e) => all.some((l) => l.includes(e)));
  console.log(`\n--- ${name}: loaded in ${started} ms, ${(bytes / 1e6).toFixed(1)} MB until then, canvas ${canvas} in ${size.join('x')}, outside: ${[...new Set(outside)].join(' ') || 'none'}`); all.forEach((l) => console.log('  ' + l));
  if (!dead && canvas !== size.join('x')) miss.push('canvas size'); const ok = !miss.length && !unwanted.length; if (!ok) bad++; console.log(`RESULT ${name} ${ok ? 'ok' : 'FAILED missing: ' + miss.join(' | ') + ' unwanted: ' + unwanted.join(' | ')}`); await page.close();
}
for (const n of ['YouTube']) { const fl = fs.readdirSync('out/' + n, { recursive: true }).map((f) => path.join('out/' + n, f)).filter((f) => fs.statSync(f).isFile()); const sum = (fn) => (fl.reduce((s, f) => s + fn(fs.readFileSync(f)), 0) / 1e6).toFixed(1); console.log(`SIZE ${n}: ${fl.length} files, ${sum((b) => b.length)} MB, ${sum((b) => zlib.gzipSync(b).length)} MB gzip, ${sum((b) => zlib.brotliCompressSync(b, { params: { [zlib.constants.BROTLI_PARAM_QUALITY]: 6 } }).length)} MB brotli | ${fl.map((f) => path.basename(f)).join(' ')}`); if (/Content-Security-Policy/i.test(fs.readFileSync(`out/${n}/index.html`, 'utf8'))) console.log('  has a CSP meta tag'); }

const ngs = { query: '?ngio_session_id=S1', expect: ['NG secure Medal.unlock {"id":11}', 'NG secure ScoreBoard.postScore {"id":22,"value":500}', 'NG CloudSave.setData', '"key":"1","value":"level 3"'], forbid: ['NG refused'] };
await run('newgrounds-merged-after-style-changes', 'out/Newgrounds', ngs);
await run('youtube-merged', 'out/YouTube', { expect: ['SDK firstFrameReady', 'SDK gameReady', 'GAME language [de-DE] audio true', '"payload":"old"', 'SDK saveData level 3', 'SDK sendScore 7', 'GAME audio false', 'GAME YouTube paused', 'GAME YouTube resumed'] });
await run('youtube-merged-failed-load', 'out/YouTube', { fail: true, expect: ['"loadData","payload":{"error":"load failed"}', '"saveData","payload":{"error":"save failed"}'], forbid: ['"payload":""'] });
const none = '"requestInterstitialAd","payload":{"error":"Ads are not available"}';
await run('youtube-without-ads', 'out/YouTube', { expect: [none, '"requestRewardedAd","payload":{"error":"Ads are not available"}'] });
adsNow = AD('return true'); await run('youtube-reward-earned', 'out/YouTube', { expect: ['SDK interstitial', 'SDK rewarded extra-life', '"requestInterstitialAd","payload":{}', '"requestRewardedAd","payload":{"rewarded":true}', '"requestRewardedAd","payload":{"error":"The reward needs an ID"}', 'GAME YouTube paused', 'GAME YouTube resumed'] });
adsNow = AD('return false'); await run('youtube-reward-not-earned', 'out/YouTube', { expect: ['"requestRewardedAd","payload":{"rewarded":false}'], forbid: ['"rewarded":true'] });
adsNow = `{requestInterstitialAd:()=>Promise.reject(),requestRewardedAd:()=>{throw new Error('Too many requests')}}`; await run('youtube-ads-refused', 'out/YouTube', { expect: ['"requestInterstitialAd","payload":{"error":"The request for an ad failed"}', '"requestRewardedAd","payload":{"error":"Too many requests"}'], forbid: ['PAGEERROR', '"rewarded":true'] });
adsNow = 'undefined';
await run('telegram-merged', 'out/Telegram', { expect: ['"width": 1280', '"top": 66', 'SDK requestFullscreen', 'SDK sendData score 5', 'WebAppDataInvalid', 'SDK disableVerticalSwipes', 'GAME Telegram paused', 'GAME Telegram resumed'] });
await run('telegram-merged-old-app', 'out/Telegram', { fail: true, expect: ['SDK expand', 'SDK sendData score 5'], forbid: ['WebAppMethodUnsupported'] });
await run('telegram-merged-script-blocked', 'out/Telegram', { blocked: true, expect: ['telegram=false'] });
await run('meta-merged', 'out/Meta', { expect: ['SDK startGameAsync after 100 percent', 'GAME at start: id 77 locale en_US', 'context C9', 'GAME Meta paused', 'GAME Meta resumed'] });
await run('discord-merged', 'out/Discord', { discord: true, csp: true, expect: ['SDK handshake 123 F1', 'SDK SET_ACTIVITY', 'GAME before sign-in []', 'GAME after sign-in [Tess] 5551'], forbid: ['PAGEERROR'] });
await run('discord-merged-activity-refused', 'out/Discord', { discord: true, csp: true, fail: true, expect: ['"setActivity","payload":{"error":"Missing scope"}'] });
await run('discord-merged-outside-discord', 'out/Discord', { expect: ['discord=false'] });
const GD = `window.sdk=[];window.gdsdk={showAd(t){sdk.push('showAd '+t);const e=(n)=>GD_OPTIONS.onEvent({name:n});return new Promise((r)=>setTimeout(()=>{e('SDK_GAME_PAUSE');setTimeout(()=>{e('SDK_REWARDED_WATCH_COMPLETE');e('SDK_GAME_START');r()},200)},200))}};`;
extra = { 'gamedistribution.com': GD };
await run('gamedistribution', 'out/GameDistribution', { expect: ['SDK showAd rewarded', 'GAME GameDistribution paused', 'GAME GameDistribution resumed', '"method":"rewarded","payload":"rewarded"', '"payload":"closed"'] });
await run('gamedistribution-blocked', 'out/GameDistribution', { blocked: true, expect: ['"method":"rewarded","payload":"failed"'] });
await browser.close(); server.close(); process.exit(bad ? 1 : 0);
