from pathlib import Path
from aiohttp import web
from playwright.async_api import async_playwright
from websockets.asyncio.server import serve
import asyncio as a,json,os,subprocess as sp,time,sys,shutil
import adapter as api
from adapter import fixture as f

mode,n=sys.argv[1],int(sys.argv[2])
browser=mode=='web'
out=Path('evidence').resolve()
out.mkdir(exist_ok=True)
dist=Path('dist').resolve()
dist.mkdir(exist_ok=True)
ip='127.0.0.1'
base='http://127.0.0.1:8911'
queue=a.Queue()
streams=[]
gate=a.Event()
gate.set()
game=Path('game')
def prepare():
    p=game/'project.godot'
    p.write_text(p.read_text().replace('GlobalLobbyClient="*res://lobby_client.tscn"','GlobalLobbyClient="*res://lobby_client.tscn"\nMonitor="*res://monitor.gd"'))
    shutil.copy('offline/monitor.gd',game)
    template=next(Path('.').glob('web_nothreads_release.zip'),Path('web_release.zip')) if browser else Path('linux_release.x86_64')
    platform='Web' if browser else 'Linux'
    (game/'export_presets.cfg').write_text(f'''[preset.0]
name="Network"
platform="{platform}"
runnable=true
export_filter="all_resources"
include_filter=""
exclude_filter=""
export_path=""
[preset.0.options]
custom_template/release="{template.resolve()}"
variant/thread_support=false
html/export_icon=false
binary_format/architecture="x86_64"
''')
    print(sp.check_output(['./editor','--version'],text=True))
    for args in [['--import'],['--export-release','Network',str(dist/('index.html' if browser else 'demo.x86_64'))]]:
        r=sp.run(['./editor','--headless','--path','game',*args],stdout=sp.PIPE,stderr=sp.STDOUT,timeout=160,text=True)
        (out/(args[0]+'.log')).write_text(r.stdout)
        print('\n'.join(l for l in r.stdout.splitlines() if 'ERROR' in l or 'SCRIPT' in l)[-2000:])
        if r.returncode: print(r.stdout[-1800:]);r.check_returncode()

async def control(sock):
    await queue.put(sock)
    await sock.wait_closed()
async def forward(rd,wr):
    upstream,back=await a.open_connection(ip,8081)
    state={'block':False}
    streams.append(state)
    async def copy(src,dst):
        while True:
            data=await src.read(65536)
            if state['block']:await gate.wait()
            if not data:break
            dst.write(data)
            await dst.drain()
    tasks=[a.create_task(copy(rd,back)),a.create_task(copy(upstream,wr))]
    await a.wait(tasks,return_when=a.FIRST_COMPLETED)
    for t in tasks:t.cancel()
    await a.gather(*tasks,return_exceptions=True)
    wr.close()
    back.close()

async def http(req):
    if req.path.endswith('/hello'):
        name=req.query['name']
        if name.startswith('Guest'):await gate.wait()
        return web.json_response(api.greet(name))
    return web.FileResponse(dist/Path(req.path).name,headers={'Cross-Origin-Opener-Policy':'same-origin','Cross-Origin-Embedder-Policy':'require-corp'})

class Player:
    async def start(self,idx):
        self.idx=idx
        self.log=open(out/f'client{idx}.log','a',buffering=1)
        if browser:
            self.process=await pw.chromium.launch(channel='chrome',args=['--enable-unsafe-swiftshader','--use-angle=swiftshader','--no-sandbox','--disable-background-timer-throttling','--disable-renderer-backgrounding'])
            self.page=await self.process.new_page(viewport={'width':800,'height':480})
            self.page.on('console',lambda msg: print(msg.text,file=self.log))
            self.page.on('pageerror',lambda err: print(err,file=self.log))
            await self.page.goto(base+'/index.html')
        else:
            self.process=sp.Popen([dist/'demo.x86_64','--headless','--max-fps','30','--audio-driver','Dummy'],stdout=self.log,stderr=sp.STDOUT)
        self.sock=await a.wait_for(queue.get(),45)
        print('client online',idx)
        return self
    async def cmd(self,action,arg=''):
        await self.sock.send(json.dumps([action,arg]))
        return json.loads(await a.wait_for(self.sock.recv(),16))
    async def shot(self,name):
        if browser:
            await self.page.screenshot(path=out/f'{name}-{self.idx}.png',timeout=12000)
    async def kill(self,hard=False):
        if browser:
            if hard:
                cdp=await self.page.context.new_cdp_session(self.page)
                try:await a.wait_for(cdp.send('Page.crash'),2)
                except Exception:pass
            await self.process.close()
        else:
            self.process.kill()
            self.process.wait()
        self.log.close()

players=[]
async def snapshot(label):
    states=[await p.cmd('status') if p else None for p in players]
    print('SNAP',label,json.dumps(states,separators=(',',':')))
    return states
async def launch():
    return await serve(f.connected,ip,8081,origins=f.allowed_origins(8911),subprotocols=['blazium'],max_size=16384)
async def scenario(case):
    global server
    print('CASE',case)
    gate.set()
    api.calls.clear()
    api.clear()
    for i in range(n):
        if players[i] is None:players[i]=await Player().start(i)
        p=players[i]
        await p.cmd('reset')
        r=await p.cmd('register',f'Player{i}')
        assert r['id'],r
        if i==1:target=streams[-1]
        r=await p.cmd('create',n) if not i else await p.cmd('join')
        assert r['room']=='local',r
        await p.cmd('viewer')
    await a.sleep(0.5)
    host,guest=players[:2]
    await host.cmd('send','before')
    await guest.cmd('hello','Before')
    await a.sleep(0.9)
    before=await snapshot('before')
    assert all(s['count']==n and 'before' in s['visible_chat'] for s in before)
    assert any(v[1]=='hello' and v[2][2]==200 for v in before[1]['events'])
    assert all(s['visible_count']==f'Demo {n}/{n}' for s in before)
    assert set(before[0]['kick'])=={s['id'] for s in before[1:]}
    assert not any(s['kick'] for s in before[1:])
    for p in players:await p.cmd('reset')
    during=None
    start=time.monotonic()
    if isinstance(case,int):
        target['block']=True
        gate.clear()
        await guest.cmd('send','outbound')
        await host.cmd('send','inbound')
        await guest.cmd('hello','Guest')
        await host.cmd('hello','Host')
        await a.sleep(min(case-0.4,10))
        during=await snapshot('stalled')
        await a.sleep(max(0,start+case-time.monotonic()))
        gate.set()
        target['block']=False
    elif case=='restart':
        server.close()
        await server.wait_closed()
        api.clear()
        server=await launch()
    else:
        idx=1 if case=='kill_guest' else 0
        await players[idx].kill(True)
        players[idx]=None
    duration=round(time.monotonic()-start,2)
    await a.sleep(1.6)
    after=await snapshot('restored')
    for p in players[:2]:
        if p:await p.shot(str(case))
    if guest in players:
        await guest.cmd('hello','Retry')
    if host in players and after[0]['room']:
        await host.cmd('send','after')
    await a.sleep(0.9)
    end=await snapshot('retry')
    if case in (30,120):
        assert 'timed out' in end[1]['message'] and 'before resending' in end[1]['message']
        assert 'rejoin' in end[1]['message']
    if case=='restart':
        assert all('Lost connection' in s['message'] for s in end)
    if case==5:
        assert all(s['room']=='local' and s['visible_chat'].count('outbound')==1 for s in end)
    record=dict(mode=mode,n=n,case=case,seconds=duration,during=during,after=after,end=end,hooks=api.calls)
    print('RESULT',json.dumps(record,separators=(',',':')))
    (out/(str(case)+'.json')).write_text(json.dumps(record,indent=2))
    for p in players:
        if p:await p.cmd('stop')
    await a.sleep(0.6)
    server.close()
    await server.wait_closed()
    server=await launch()

async def main():
    global server,pw
    sp.run([sys.executable,"game/tests/test_lobby_fixture.py","-v"],check=True)
    prepare()
    if not browser:
        local=sp.Popen([sys.executable,"game/tests/lobby_fixture.py"],stdout=sp.PIPE,text=True)
        assert "READY" in local.stdout.readline()
        try:
            smoke=sp.check_output(["./editor","--headless","--path","game","--script","res://tests/lobby_smoke.gd"],timeout=40,text=True)
            print(smoke)
            assert 'HANGMAN_LOBBY_OK' in smoke
        finally:
            local.kill()
            local.wait()
    app=web.Application()
    app.router.add_get('/{path:.*}',http)
    runner=web.AppRunner(app)
    await runner.setup()
    await web.TCPSite(runner,ip,8911).start()
    pw=await async_playwright().start()
    async with serve(control,ip,8910):
        players.append(await Player().start(0))
        if browser:
            original=sp.Popen([sys.executable,'game/tests/lobby_fixture.py'],stdout=sp.PIPE,text=True)
            assert 'READY' in original.stdout.readline()
            test=await players[0].cmd('register','Probe')
            print('ORIGINAL_BROWSER',json.dumps(test))
            await players[0].shot('original')
            original.kill()
            original.wait()
            assert not test['id'] and '--web-port' in str(test['events'])
            await players[0].cmd('stop')
            opt=sp.Popen([sys.executable,'game/tests/lobby_fixture.py','--web-port','8911'],stdout=sp.PIPE,text=True)
            assert 'READY' in opt.stdout.readline()
            test=await players[0].cmd('register','Probe')
            print('OPT_IN_BROWSER',json.dumps(test))
            assert test['id']
            await players[0].cmd('stop')
            opt.kill()
            opt.wait()
        server=await launch()
        proxy=await a.start_server(forward,ip,8080)
        for i in range(1,n):players.append(await Player().start(i))
        for case in (5,30,120,'restart','kill_guest','kill_host'):
            await scenario(case)
        for p in players:
            if p:await p.kill()
        await pw.stop()

try:a.run(main())
except BaseException:
    for log in out.glob('client*.log'):print(log,log.read_text(errors='replace')[-1700:])
    raise
