from prepare import *
import threading,traceback,functools,re
from PIL import Image,ImageStat
from http.server import SimpleHTTPRequestHandler,ThreadingHTTPServer
from playwright.sync_api import sync_playwright
mode=os.environ['CHECK']
editor,template=map(Path,json.loads((BASE/'tools.json').read_text()))
if WIN:
    import ctypes
    ctypes.windll.kernel32.SetErrorMode(3)
def run(tag,*args,shot=None):
    result=sp.run(args,text=True,encoding='utf8',errors='replace',cwd=Path(args[0]).parent,
        stdout=sp.PIPE,stderr=sp.STDOUT,timeout=170,env=dict(os.environ,SHOT=str(shot)))
    (folder/(tag+'.log')).write_text(result.stdout,encoding='utf8')
    print(tag,result.returncode,[line[:150] for line in result.stdout.splitlines() if re.search('Autowork done|ERROR:|LAYOUT_RESULT',line)][:8])
    if result.returncode:print(result.stdout[-800:])
    result.check_returncode()
    assert 'SCRIPT ERROR' not in result.stdout
    return result.stdout

class Local(SimpleHTTPRequestHandler):
    def end_headers(self):
        self.send_header('Cross-Origin-Opener-Policy','same-origin')
        self.send_header('Cross-Origin-Embedder-Policy','require-corp')
        super().end_headers()
    def log_message(self,*args):pass

def browser():
    with ThreadingHTTPServer(('127.0.0.1',0),functools.partial(Local,directory=str(out))) as server,sync_playwright() as pw:
        threading.Thread(target=server.serve_forever,daemon=True).start()
        url=f'http://127.0.0.1:{server.server_port}/'
        chrome=pw.chromium.launch(channel='chrome',args=['--enable-unsafe-swiftshader','--use-angle=swiftshader','--no-sandbox'])
        page=chrome.new_page(viewport={'width':1280,'height':720})
        logs=[]
        page.route('**/*',lambda r:r.continue_() if r.request.url.startswith((url,'blob:','data:')) else r.abort())
        page.on('console',lambda m:logs.append(m.text))
        page.on('pageerror',lambda m:logs.append('Uncaught '+str(m)))
        page.goto(url+'index.html')
        page.wait_for_timeout(2000)
        page.locator('#status').wait_for(state='hidden',timeout=40000)
        page.wait_for_timeout(2500)
        for w,h in [(1280,720),(640,360),(800,500)]:
            page.set_viewport_size({'width':w,'height':h})
            page.wait_for_timeout(1200)
            print('canvas',w,h,page.locator('canvas').first.bounding_box())
            page.screenshot(path=folder/f'{w}.png')
        if version=='after':
            page.mouse.click(155,325) if repo=='template_platform_menu' else page.mouse.click(400,250)
            page.wait_for_timeout(2400)
            page.screenshot(path=folder/'clicked.png')
        (folder/'browser.log').write_text('\n'.join(logs),encoding='utf8')
        chrome.close()
        server.shutdown()
        assert not [s for s in logs if 'SCRIPT ERROR' in s or 'Uncaught' in s]

def project():
    cfg=p/'project.blazium'
    assert not re.search(r'crash_reporter/(app_id|build_id)="[^"]+',cfg.read_text())
    common=[editor,'--headless','--disable-crash-handler','--path',p]
    run('import',*common,'--import')
    if mode=='linux' and version=='after':
        assert 'fail=0' in run('tests',*common,'--script','res://run_tests.gd')
    platform='Web' if mode=='web' else ('Windows Desktop' if WIN else 'Linux')
    if mode!='web':
        cfg.write_text(cfg.read_text().replace('[autoload]','[autoload]\nLayoutCapture="*res://layout_capture.gd"'))
        shutil.copy('layout/snap.gd',p/'layout_capture.gd')
    tpl=next(template.parent.glob('web_nothreads_release.zip'),template.parent/'web_release.zip') if mode=='web' else template
    (p/'export_presets.cfg').write_text(f'''[preset.0]
name="Check"
platform="{platform}"
runnable=true
export_filter="all_resources"
include_filter=""
exclude_filter=""
export_path=""
[preset.0.options]
custom_template/release="{tpl.as_posix()}"
variant/thread_support=false
html/export_icon=false
binary_format/architecture="x86_64"
application/modify_resources=false
debug/export_console_wrapper=0
''')
    game=out/('index.html' if mode=='web' else 'play.exe' if WIN else 'play')
    run('export',*common,'--export-release','Check',game)
    if mode=='web':
        browser()
    else:
        game.chmod(0o755)
        for size in [1280,800,640]:
            opts=[] if size==1280 else ['--resolution','800x500' if size==800 else '640x360']
            if WIN:opts+=['--rendering-driver','opengl3_angle']
            log=folder/f'{size}.txt'
            run(str(size),game,'--windowed','--audio-driver','Dummy','--rendering-method','gl_compatibility',
                '--disable-crash-handler','--log-file',str(log),*opts,shot=folder/f'{size}.png')
            text=log.read_text(encoding='utf8',errors='replace')
            layout=next(s for s in text.splitlines() if 'LAYOUT_RESULT' in s)
            print(layout[:150])
            observed=json.loads(layout.split('LAYOUT_RESULT ',1)[1])
            if version=='after':
                dimensions=list(map(float,observed[0].strip('()').split(',')))
                assert len(dimensions)==2 and all(abs(x-y)<1 for x,y in zip(dimensions,[1280,720])),layout[:200]
    for image in folder.glob('*.png'):
        with Image.open(image) as im:
            assert max(ImageStat.Stat(im.convert('RGB')).stddev)>5,image
            print(image.name,im.size)
            im.convert('RGB').save(image.with_suffix('.jpg'),quality=94)
        image.unlink()

failed=[]
for repo in json.loads(Path('layout/heads.json').read_text()):
    for version in ('before','after'):
        print(repo,version)
        p=BASE/repo/version
        out=BASE/'build'/repo/version
        out.mkdir(parents=True)
        folder=EVIDENCE/repo/version
        folder.mkdir(parents=True)
        try:project()
        except Exception:
            traceback.print_exc()
            failed.append((repo,version))
assert not failed,failed
