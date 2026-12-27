from prepare import *
import re, traceback, time, base64,zlib,contextlib,threading
from PIL import Image, ImageDraw
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from functools import partial

mode=os.environ['CHECK']
v='0.9.155'
names=json.loads(Path('starters.json').read_text())
names={k:names[k] for k in ['template_2d_dungeon', 'template_2d_menus', 'template_2d_metroidvania', 'template_2d_push_puzzle', 'template_2d_survivor', 'template_3d_card_battle', 'template_3d_city', 'template_3d_dungeon', 'template_3d_exploration', 'template_3d_vehicle']}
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
    args=['--verbose','--audio-driver','Dummy','--windowed','--resolution','800x500','--rendering-method','gl_compatibility','--disable-crash-handler','--log-file',str(folder/(phase+'.txt'))]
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
        page=chrome.new_page(viewport={'width':900,'height':560})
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
    probe=Path('migration/exit.gd').read_text()
    (p/'template_capture.gd').write_text(probe)

    game=out/('play.exe' if WIN else 'play')
    preset('Windows Desktop' if WIN else 'Linux',f'custom_template/release="{Path(template).as_posix()}"\nbinary_format/architecture="x86_64"\napplication/modify_resources=false\ndebug/export_console_wrapper=0')
    execute('export',editor,common+['--export-release','Smoke',str(game)],180)
    if game.is_file():
        game.chmod(0o755)
        for kind in ('frame','menu','stop'):
            os.environ['EXIT_KIND']=kind
            launch(game,kind,[])
            data='\n'.join(f.read_text(errors='ignore') for f in folder.glob(kind+'.*') if f.suffix in ('.txt','.log'))
            print(name,kind,sorted(set(l.strip()[:240] for l in data.splitlines() if re.search('EXIT_KIND|Resource still in use|resources still in use|Leaked instance|Orphan StringName.*(music|audio)',l)))[:18])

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

def mobile(common):
    import plistlib
    pkg="org.example."+name.replace("_","")
    if name=='template_ios':
        z=tpl/"ios.zip"
        assert z.exists()
        preset('iOS',f'custom_template/release="{z.as_posix()}"\napplication/export_project_only=true\napplication/app_store_team_id="XXXXXXXXXX"\napplication/bundle_identifier="{pkg}"')
        dest=EVIDENCE/'xcode'
        dest.mkdir()
        if not execute('ios',editor,common+['--export-release','Smoke',str(dest/'Starter.ipa')],360):
            pbx=next(dest.rglob('project.pbxproj'))
            print('PROJECT',pbx, pkg in pbx.read_text())
            row['pck']=[a.stat().st_size for a in dest.rglob('*.pck')]
            plist=next(dest.rglob('*-Info.plist'),None)
            if plist: print("PLIST",plist)
            row['xcode']=True
    apk=out/'starter.apk'
    preset('Android',f'''custom_template/release="{(tpl/'android_release.apk').as_posix()}"
custom_template/debug="{(tpl/'android_debug.apk').as_posix()}"
package/unique_name="{pkg}"
package/signed=true
gradle_build/use_gradle_build=false
architectures/arm64-v8a=true
architectures/x86_64=true
architectures/armeabi-v7a=false
architectures/x86=false
permissions/internet=false''')
    if execute('export',editor,common+['--export-release','Smoke',str(apk)],180):return
    with zipfile.ZipFile(apk) as a:
        row['abis']=sorted({f.split('/')[1] for f in a.namelist() if f.startswith('lib/') and f.endswith('.so')})
        assert 'x86_64' in row['abis'] and 'AndroidManifest.xml' in a.namelist() and a.testzip() is None
    bt=sorted((Path(os.environ['ANDROID_HOME'])/'build-tools').glob('*/apksigner'))[-1].parent
    row['signature']=cmd(bt/'apksigner','verify','--verbose',apk).splitlines()[:4]
    manifest=sp.run([bt/'aapt2','dump','badging',apk],text=True,capture_output=True)
    row['aapt2']=manifest.stdout.splitlines()[:1] or manifest.stderr.splitlines()[:2]
    print("ADB",cmd('adb','devices'))
    cmd('adb','shell','settings','put','secure','immersive_mode_confirmations','confirmed')
    cmd('adb','shell','settings','put','global','immersive_mode_confirmations','confirmed')
    cmd('adb','shell','svc','power','stayon','true')
    cmd('adb','shell','wm','dismiss-keyguard')
    cmd('adb','logcat','-c')
    result=sp.run(['adb','install','--no-incremental',apk],text=True,capture_output=True,timeout=120)
    print('INSTALL',name,result.stdout,result.stderr)
    assert 'Success' in result.stdout
    row['package']=cmd('adb','shell','pm','path',pkg)
    assert 'package:' in row['package']
    cmd('adb','shell','monkey','-p',pkg,'-c','android.intent.category.LAUNCHER','1')
    time.sleep(15)
    for i in range(4):
        current=[l for l in cmd('adb','shell','dumpsys','window').splitlines() if 'mCurrentFocus' in l]
        print('WINDOW',current)
        if any(pkg in l for l in current): break
        cmd('adb','shell','uiautomator','dump','/sdcard/screen.xml')
        dump=cmd('adb','shell','cat','/sdcard/screen.xml')
        import xml.etree.ElementTree as ET
        for node in ET.fromstring(dump).iter('node'):
            if node.attrib.get('text','').lower()=='got it':
                x,y,X,Y=map(int,re.findall('[0-9]+',node.attrib['bounds']))
                cmd('adb','shell','input','tap',str((x+X)//2),str((y+Y)//2))
        time.sleep(3)
    time.sleep(3)
    result=sp.run(['adb','shell','pidof',pkg],text=True,capture_output=True)
    if not result.stdout.strip():
        print(cmd('adb','logcat','-b','crash','-d')[-1800:])
        raise RuntimeError('No active process')
    pid=result.stdout.split()[0]
    (folder/'android.png').write_bytes(sp.check_output(['adb','exec-out','screencap','-p']))
    log=cmd('adb','logcat','-d','--pid='+pid)
    (folder/'android.log').write_text(log)
    row['focus']=[l for l in cmd('adb','shell','dumpsys','window').splitlines() if 'mCurrentFocus' in l]
    print('FOCUS',row['focus'])
    print('DIAGNOSTICS', [l[:250] for l in log.splitlines() if 'ERROR:' in l or 'FATAL' in l][:10])
    assert any(pkg in l for l in row['focus'])
    record('android',0,log)
    cmd('adb','shell','am','force-stop',pkg)

if mode=='mobile':
    seeds=BASE/'seed'
    seeds.mkdir()
    (seeds/'project.blazium').write_text('config_version=5\n[application]\nconfig/name="Seed"\n')
    sp.run([editor,'--headless','--path',seeds,'--editor','--quit'],timeout=90,check=True)
    settings=next(Path(editor).parent.rglob('editor_settings*.tres'))
    inst=Path(editor).parent/'editor_data/export_templates/0.9.155.release'
    inst.mkdir(parents=True,exist_ok=True)
    for f in ('android_debug.apk','android_release.apk','ios.zip'):shutil.copyfile(tpl/f,inst/f)
    with settings.open('a') as f:
        f.write(f'\nexport/android/shutdown_adb_on_exit = false\nexport/android/java_sdk_path = "{os.environ["JAVA_HOME_17_X64"]}"\nexport/android/android_sdk_path = "{os.environ["ANDROID_HOME"]}"\n')
    key=BASE/'temporary.jks'
    sp.run(['keytool','-genkeypair','-keystore',key,'-alias','starter','-storepass','temporary','-keypass','temporary','-keyalg','RSA','-keysize','2048','-validity','1','-dname','CN=Runner'],check=True)
    os.environ.update(GODOT_ANDROID_KEYSTORE_RELEASE_PATH=str(key),GODOT_ANDROID_KEYSTORE_RELEASE_USER='starter',GODOT_ANDROID_KEYSTORE_RELEASE_PASSWORD='temporary')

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
assert rows and all(all(r.get(k,{}).get('code')==0 for k in ('menu','stop','frame')) for r in rows.values())
