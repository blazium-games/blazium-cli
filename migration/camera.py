from prepare import *
import re, traceback, time, base64,zlib,contextlib,threading
from PIL import Image, ImageDraw
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from functools import partial

mode=os.environ['CHECK']
v='0.9.155'
names=json.loads(Path('starters.json').read_text())
if mode=='mobile': names={k:names[k] for k in ('template_android','template_ios')}
names={"template_2d_empty":"ab937bb980a689a6c60537408e1ba286adcb50e1","template_3d_empty":"1f89cd4fa20b8bea2f48d6e36cd605fd857fb5bd"}
if os.getenv('SUBSET'): names={k:names[k] for k in os.environ['SUBSET'].split(',')}
if WIN:
    import ctypes
    ctypes.windll.kernel32.SetErrorMode(3)
BASE.mkdir()
EVIDENCE.mkdir()
editor,template=release(v,False)
os.environ.pop('GH_TOKEN',None)
tpl=Path(template).parent
rows={}
N='win' if WIN else mode

def send(tag,data):
    s=base64.b64encode(data).decode()
    for i in range(0,len(s),3600): print('TPLDATA',N,tag,s[i:i+3600])

def record(phase,code,log):
    errors=set()
    warnings=set()
    for l in log.splitlines():
        l=l.strip()[:230]
        if re.search('SCRIPT ERROR|ERROR:|FATAL|Parse Error|Uncaught|RuntimeError',l): errors.add(l)
        if 'WARNING:' in l: warnings.add(l)
    row[phase]=dict(code=code,errors=sorted(errors)[:10],warnings=sorted(warnings)[:8])
    if code or errors: print(phase,code,log[-650:])
    return code

def execute(phase,exe,args,timeout=90):
    f=folder/(phase+'.log')
    with f.open('wb') as out:
        try:
            rc=sp.run([exe,*args],cwd=Path(exe).parent,stdout=out,stderr=sp.STDOUT,env=dict(os.environ,SHOT=str(folder/(phase+'.png'))),timeout=timeout).returncode
        except sp.TimeoutExpired:rc='timeout'
    txt=f.read_text(encoding='utf8',errors='replace')
    runtime=folder/(phase+'.txt')
    if runtime.exists(): txt+='\n'+runtime.read_text(encoding='utf8',errors='replace')
    return record(phase,rc,txt)

def launch(exe,phase,extra):
    args=['--audio-driver','Dummy','--windowed','--resolution','1280x720','--rendering-method','gl_compatibility','--disable-crash-handler','--log-file',str(folder/(phase+'.txt'))]
    if WIN: args+=['--rendering-driver','opengl3_angle']
    execute(phase,exe,extra+args,60)

class Local(SimpleHTTPRequestHandler):
    def end_headers(self):
        self.send_header("Cross-Origin-Opener-Policy", "same-origin")
        self.send_header("Cross-Origin-Embedder-Policy", "require-corp")
        super().end_headers()
    def log_message(self,*args): pass

def browser():
    from playwright.sync_api import sync_playwright
    with ThreadingHTTPServer(('127.0.0.1',0),partial(Local,directory=str(out))) as server,sync_playwright() as pw:
        threading.Thread(target=server.serve_forever,daemon=True).start()
        chrome=pw.chromium.launch(channel='chrome',args=['--enable-unsafe-swiftshader','--use-angle=swiftshader','--no-sandbox'])
        page=chrome.new_page(viewport={'width':1280,'height':720})
        url='http://127.0.0.1:%d/'%server.server_port
        log=[]
        page.route('**/*',lambda r:r.continue_() if r.request.url.startswith((url,'blob:','data:')) else r.abort())
        page.on('console',lambda m:log.append(m.text))
        page.on('pageerror',lambda m:log.append('Uncaught '+str(m)))
        page.goto(url+'index.html')
        for i in range(45):
            page.wait_for_timeout(500)
            if page.locator('#status').count()==0 or not page.locator('#status').is_visible(): break
        page.wait_for_timeout(3400)
        page.screenshot(path=str(folder/'web.png'))
        ready=page.locator('canvas').first.is_visible() and not page.locator('#status').is_visible()
        (folder/'browser.log').write_text('\n'.join(log))
        record('web',0 if ready else 1,'\n'.join(log))
        chrome.close()
        server.shutdown()

def preset(platform,opts):
    (p/'export_presets.cfg').write_text(f'''[preset.0]
name="Smoke"
platform="{platform}"
runnable=true
export_filter="all_resources"
include_filter=""
exclude_filter=""
export_path=""
[preset.0.options]
{opts}
''')

def inspect():
    assert checkout(name,names[name],p)==names[name]
    project=next(p.glob("project.blazium"),p/"project.godot")
    cfg=project.read_text(encoding="utf-8-sig")
    assert not re.search(r'crash_reporter/(app_id|build_id)="[^"]+',cfg)
    if mode=='linux':
        readme=(p/'README.md').read_text()
        lic=(p/'LICENSE').read_text()
        row['docs']=[readme.splitlines()[0],lic.splitlines()[0],hashlib.sha256(lic.encode()).hexdigest()[:10]]
        row['missing']=[s for s in re.findall(r'(?:\x60|\()((?:scenes|scripts|assets|docs|tests)/[A-Za-z0-9_/.+-]+)(?:\x60|\))',readme) if not (p/s).exists()]
        row['media']=[s for s in ['header.png','screenshot.png','preview.mp4'] if not (p/'docs/media'/s).is_file()]
        row['license']=[l[:160] for l in readme.splitlines() if re.search(r'MIT|license|licence',l,re.I)][:4]
    common=['--headless','--disable-crash-handler','--path',str(p)]
    execute('import',editor,common+['--import'],150)
    if mode!='web':
        execute('tests',editor,common+['-s','res://run_tests.gd'])
        text=(folder/'tests.log').read_text(errors='replace')
        print("TESTS",name,[l for l in text.splitlines() if 'Autowork done:' in l])
        row['autowork']=bool(re.search('Autowork done:.*fail=0',text))
        camera_checks(common)
        if mode=='linux':
            record('names',sp.run([sys.executable,'tools/check_names.py'],cwd=p).returncode,'')
    if mode=='mobile':
        mobile(common)
        return
    if mode=='web':
        z=next(tpl.glob("web_nothreads_release.zip"),tpl/'web_release.zip')
        preset('Web',f'custom_template/release="{z.as_posix()}"\nvariant/thread_support=false\nhtml/export_icon=false')
        if not execute('export',editor,common+['--export-release','Smoke',str(out/'index.html')],180):
            browser()
        return
    if '[autoload]' not in cfg:cfg+='\n[autoload]\n'
    project.write_text(cfg.replace('[autoload]','[autoload]\nTemplateCapture="*res://template_capture.gd"'),encoding='utf8')
    probe=Path('migration/probe.gd').read_text()
    probe=probe[:probe.index('    var save')] + probe[probe.index('    await get_tree().create_timer'):].replace('1.5','3.0')
    (p/'template_capture.gd').write_text(probe)
    if not WIN: launch(editor,'preview',['--path',str(p)])
    game=out/('play.exe' if WIN else 'play')
    preset('Windows Desktop' if WIN else 'Linux',f'custom_template/release="{Path(template).as_posix()}"\nbinary_format/architecture="x86_64"\napplication/modify_resources=false\ndebug/export_console_wrapper=0')
    execute('export',editor,common+['--export-release','Smoke',str(game)],180)
    if game.is_file():
        game.chmod(0o755)
        launch(game,N,[])

def sheet(phase):
    for start in range(0,len(names),12):
        group=list(names)[start:start+12]
        im=Image.new('RGB',(4*264,((len(group)+3)//4)*184),'#151b26')
        draw=ImageDraw.Draw(im)
        for i,n in enumerate(group):
            x=i%4*264
            y=i//4*184
            draw.text((x+4,y+2),phase+' '+n.removeprefix('template_'),fill='white')
            shot=EVIDENCE/n/(phase+'.png')
            if shot.exists():
                with Image.open(shot) as pic:
                    pic.thumbnail((260,160))
                    im.paste(pic,(x+(264-pic.width)//2,y+20))
                    rows[n][phase+'_colors']=len(set(pic.convert('RGB').resize((60,40)).getdata()))
            else: draw.text((x+40,y+55),'No image',fill='orange')
        path=EVIDENCE/(phase+str(start)+'.jpg')
        im.save(path,quality=89)
        send(path.stem,path.read_bytes())

def camera_checks(common):
    opener=p/'scenes/opener.tscn'
    original=opener.read_text()
    lens='Camera2D' if name=='template_2d_empty' else 'Camera3D'
    setting='enabled' if lens=='Camera2D' else 'current'
    authored='\n[node name="Added" type="Node" parent="."]\n'
    camera=f'\n[node name="Lens" type="{lens}" parent="."]\n{setting} = true\n'
    without_welcome=original.split('[node name="Welcome"')[0]
    cases={'stock':(original,0),'authored':(original+authored,1),'removed':(without_welcome,1),'valid':(original+camera,0)}
    try:
        for case,(scene,want) in cases.items():
            opener.write_text(scene)
            phase='camera_'+case
            code=execute(phase,editor,common+['--quit-after','6'])
            result=row[phase]
            message='ERROR: No current camera. Add one and mark it current before shipping a build.'
            actual=(folder/(phase+'.log')).read_text(errors='replace').count(message)
            print('CAMERA',name,case,'expected',want,'got',actual,flush=True)
            result['expected_camera_errors']=want
            result['actual_camera_errors']=actual
            assert not code and actual==want and result['errors']==([message] if want else []),result
    finally:
        opener.write_text(original)

for name in names:
    print('Checking',name)
    folder=EVIDENCE/name
    folder.mkdir()
    p=BASE/'games'/name
    out=BASE/'out'/name
    out.mkdir(parents=True)
    row=rows[name]={'sha':names[name]}
    try: inspect()
    except Exception:
        row['exception']=traceback.format_exc()[-550:]
        print(row['exception'])
    print(name,str(row)[:600])
    (EVIDENCE/'rows.json').write_text(json.dumps(rows,indent=2))
for phase in {'linux':['preview','linux'],'win':['win'],'web':['web'],'mobile':['android']}[N]: sheet(phase)
send('rows',zlib.compress(json.dumps(rows).encode()))
for n,r in rows.items():
    assert 'exception' not in r and r.get('autowork',True)
    for phase,item in r.items():
        if not isinstance(item,dict):continue
        assert item['code']==0
        if phase.startswith('camera_'): continue
        errors=item['errors']
        if phase=='web':
            errors=[e for e in errors if not any(x in e for x in ('JustAMCP: Failed to listen','[MCP Runtime]','Condition "err != OK"'))]
        assert not errors,(n,phase,errors)
    assert r.get(N+'_colors',0)>1
    if N=='linux':assert r['preview_colors']>1
    print('PASS',n,N)
