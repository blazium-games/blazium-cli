from prepare import *
import re,traceback,base64,zlib
from PIL import Image,ImageDraw
BASE.mkdir()
EVIDENCE.mkdir()
names={n:v for n,v in json.loads(Path('starters.json').read_text()).items() if not n.endswith('_empty')}
assert len(names)==26
platform='win' if WIN else 'linux'
asset='BlaziumEditor_v0.9.155_'+('windows.64bit' if WIN else 'linux.x86_64')+'.zip'
release=json.loads(cmd('gh','api','repos/blazium-games/blazium/releases/tags/v0.9.155'))
meta=next(a for a in release['assets'] if a['name']==asset)
archive=BASE/asset
cmd("gh","release","download","v0.9.155","-R","blazium-games/blazium","-p",asset,"-O",archive)
assert archive.stat().st_size==meta['size']
with archive.open('rb') as f: assert meta.get('digest') in (None,'sha256:'+hashlib.file_digest(f,'sha256').hexdigest())
with zipfile.ZipFile(archive) as z: z.extractall(BASE/'editor')
editor=max((f for f in (BASE/'editor').rglob('*') if f.is_file()),key=lambda f:f.stat().st_size)
editor.chmod(0o755)
(editor.parent/'_sc_').touch()
os.environ.pop('GH_TOKEN',None)
print(cmd(editor,'--version'))
source=BASE/'launch'
checkout('template_web','c725f536d64b6ad69b1abe46f96b1da1f0b6f5fd',source)
originals={'autoload/launch_events.gd':'e8c48bad48114e7fc0667a51ffd739d187f0bbb2','tests/gdscript/test_session.gd':'210c8bc692b54b31a253afcf03053530077f22b8'}
before='if not view_current():'
after='if get_tree().current_scene != null and not view_current():'
camera='No current camera. Add one and mark it current before shipping a build.'
rows={}
N=platform

def send(tag,data):
    s=base64.b64encode(data).decode()
    for i in range(0,len(s),3600):print('TPLDATA',N,tag,s[i:i+3600])

def run(label,args,screen=False):
    log=folder/(label+'.log')
    opts=['--headless'] if not screen else ['--windowed','--audio-driver','Dummy','--resolution','1280x720','--rendering-method','gl_compatibility']
    with log.open('wb') as out:
        code=sp.run([editor,*opts,'--path',p,'--disable-crash-handler',*args],cwd=editor.parent,stdout=out,stderr=sp.STDOUT,timeout=135,
                    env=dict(os.environ,SHOT=str(folder/'preview.png'))).returncode
    text=log.read_text(errors='replace')
    row[label]={'exit':code,'camera':text.count(camera),'launch':len(re.findall(r'WARNING: .*Launch events skipped',text)),
        'other':sorted(set(l.strip()[:180] for l in text.splitlines() if re.search('ERROR:|SCRIPT ERROR|FATAL|Parse Error',l) and camera not in l))[:8]}
    summary=re.search(r'Autowork done: pass=(\d+) fail=(\d+) pending=(\d+)',text)
    if summary:row[label]['suite']=list(map(int,summary.groups()))
    return text

def check():
    assert checkout(name,names[name],p)==names[name]
    project=next(p.glob('project.blazium'),p/'project.godot')
    cfg=project.read_text(encoding='utf-8-sig')
    assert not re.search(r'crash_reporter/(app_id|build_id)="[^"]+',cfg)
    guard=p/'autoload/boot_guard.gd'
    code=guard.read_text()
    assert code.count(before)==1
    row['guard']=cmd('git','-C',p,'rev-parse','HEAD:autoload/boot_guard.gd')
    run('import',['--import'])
    run('baseline',['-s','res://run_tests.gd'])
    guard.write_bytes(guard.read_bytes().replace(before.encode(),after.encode()))
    run('camera_only',['-s','res://run_tests.gd'])
    for rel,oid in originals.items():
        assert cmd('git','-C',p,'rev-parse','HEAD:'+rel)==oid
        shutil.copyfile(source/rel,p/rel)
    run('combined',['-s','res://run_tests.gd'])
    run('startup',['--quit-after','16'])
    lens='Camera3D' if re.search(r'const USE_3D.*true',code) else 'Camera2D'
    flag='current' if lens=='Camera3D' else 'enabled'
    scene=p/'guard_check.tscn'
    blank='[gd_scene format=3]\n\n[node name="Authored" type="Node"]\n'
    scene.write_text(blank)
    run('missing',['res://guard_check.tscn','--quit-after','8'])
    scene.write_text(blank+f'\n[node name="Lens" type="{lens}" parent="."]\n{flag} = true\n')
    run('present',['res://guard_check.tscn','--quit-after','8'])
    if not WIN:
        project.write_text(cfg.replace('[autoload]','[autoload]\nCheckFrame="*res://check_frame.gd"'))
        probe=Path('migration/probe.gd').read_text()
        probe=probe[:probe.index('    var save')] + probe[probe.index('    await get_tree().create_timer'):].replace('1.5','2.4')
        (p/'check_frame.gd').write_text(probe)
        run('preview',[],True)
        assert (folder/'preview.png').exists() and not row['preview']['camera'] and not row['preview']['launch']
    for phase,want in [('camera_only',0),('combined',0),('startup',0),('missing',1),('present',0)]:
        got=row[phase]
        assert got['exit']==0 and got['camera']==want and not any('SCRIPT ERROR' in l or 'Parse Error' in l for l in got['other']),(phase,got)
    assert not row['startup']['launch']
    for phase in ('baseline','camera_only','combined'):
        assert row[phase]['suite'][1:]==[0,0],row[phase]
    assert row['baseline']['suite']==row['camera_only']['suite']
    assert row['combined']['suite'][0]>row['baseline']['suite'][0]

for name in names:
    print('Testing',name)
    p=BASE/'games'/name
    folder=EVIDENCE/name
    folder.mkdir()
    row=rows[name]={'sha':names[name]}
    try:check()
    except Exception: row['exception']=traceback.format_exc()[-440:]
    print('RESULT',name,row.get('exception','OK'))
    (EVIDENCE/'rows.json').write_text(json.dumps(rows,indent=2))

if not WIN:
    for start in range(0,len(names),12):
        group=list(names)[start:start+12]
        im=Image.new('RGB',(4*264,((len(group)+3)//4)*184),'#151b26')
        draw=ImageDraw.Draw(im)
        for i,n in enumerate(group):
            x=i%4*264
            y=i//4*184
            draw.text((x+4,y+2),n,fill='white')
            file=EVIDENCE/n/'preview.png'
            if file.exists():
                with Image.open(file) as shot:
                    shot.thumbnail((260,160))
                    im.paste(shot,(x+(264-shot.width)//2,y+20))
        jpg=EVIDENCE/('preview'+str(start)+'.jpg')
        im.save(jpg,quality=89)
        send(jpg.stem,jpg.read_bytes())
send('rows',zlib.compress(json.dumps(rows).encode()))
assert not any('exception' in r for r in rows.values())
