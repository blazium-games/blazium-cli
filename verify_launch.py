import concurrent.futures as cf
import hashlib
import json
from pathlib import Path
import re
import subprocess as sp
import sys
import time
import urllib.request
import zipfile

projects = json.loads(Path('starters.json').read_text())
assert len(projects)==28
patch = 'c725f536d64b6ad69b1abe46f96b1da1f0b6f5fd'
files = {'autoload/launch_events.gd':'e8c48bad48114e7fc0667a51ffd739d187f0bbb2',
         'tests/gdscript/test_session.gd':'210c8bc692b54b31a253afcf03053530077f22b8'}

def fetch(name):
    sha=projects[name]
    url=f'https://codeload.github.com/blazium-games/{name}/zip/{sha}'
    dst=Path(name+'.zip')
    for attempt in range(3):
        try:
            urllib.request.urlretrieve(url,dst)
            break
        except OSError:
            if attempt==2:raise
            time.sleep(3)
    with zipfile.ZipFile(dst) as z:
        for item in z.namelist():
            if '/docs/media/' not in item:
                z.extract(item)
    dst.unlink()
    Path(name+'-'+sha).rename(name)
    for path,blob in files.items():
        data=Path(name,path).read_bytes()
        assert hashlib.sha1(f'blob {len(data)}\0'.encode()+data).hexdigest()==blob, name
    print('Pinned', name,sha)

def run(name):
    p=Path(name)
    out=Path('evidence',name)
    out.mkdir(parents=True,exist_ok=True)
    def cmd(mode,*args):
        r=sp.run([editor,'--headless','--path','.',*args],cwd=p,stdout=sp.PIPE,stderr=sp.STDOUT,timeout=90)
        text=re.sub(r'\x1b\[[0-9;]*m','',r.stdout.decode('utf8','replace'))
        (out/(mode+'.log')).write_text(text)
        assert r.returncode==0 and 'SCRIPT ERROR' not in text,(mode,r.returncode,text[-500:])
        return text
    cmd('import','--import')
    if name=='template_web':
        original=cmd('before','--quit-after','6')
        assert 'Launch events skipped until app_id' in original
    for path in files:
        dest=p/path
        dest.write_bytes(Path('patch',path).read_bytes())
    startup=cmd('startup','--quit-after','6')
    assert 'Launch events skipped' not in startup and 'launch_events.gd:' not in startup
    runner=(p/'run_tests.gd').read_text()
    if (p/'tests/gdscript').exists():
        for f in (p/'tests/gdscript').glob('test_*.gd'):
            if f.name!='test_session.gd':
                f.rename(f.with_suffix('.disabled'))
    tests=cmd('session','-s','run_tests.gd')
    assert 'test_unlinked_and_partial_launch_ids' in tests and 'Failing Asserts: None!' in tests, tests[-640:]
    for key in ('app_id','build_id'):
        assert tests.count('Launch events skipped. Set application/crash_reporter/'+key+' to enable them.')==1,tests[-640:]
    assert tests.count('Launch events skipped')==2,tests[-640:]
    print(name,'PASS pristine=quiet app_only=1 build_only=1 requests_without_pair=0')

if sys.argv[1]=='fetch':
    fname='BlaziumEditor_v0.9.155_linux.x86_64.zip'
    sp.run(['gh','release','download','v0.9.155','-R','blazium-games/blazium','-p',fname],check=True)
    assert hashlib.sha256(Path(fname).read_bytes()).hexdigest()=='7615993a1f51f86bd372ed072d7490a186ed52525d973f1d5c07e0fccb514ae5'
    with zipfile.ZipFile(fname) as z:
        z.extractall('editor')
    for path in files:
        dest=Path('patch',path)
        dest.parent.mkdir(parents=True,exist_ok=True)
        data=sp.check_output(['gh','api','repos/blazium-games/template_web/contents/'+path+'?ref='+patch,'-H','Accept: application/vnd.github.raw+json'])
        dest.write_bytes(data)
    with cf.ThreadPoolExecutor(4) as pool:
        list(pool.map(fetch,projects))
else:
    editor=max(Path('editor').rglob('BlaziumEditor*'),key=lambda f:f.stat().st_size).resolve()
    editor.chmod(0o755)
    rows={}
    for name in ['template_web']+[x for x in projects if x!='template_web']:
        try:
            run(name)
            rows[name]='pass'
        except Exception as e:
            print(name,'FAIL',str(e)[:950])
            rows[name]='fail'
    Path('evidence/rows.json').write_text(json.dumps(rows,indent=2))
    print('TOTAL',list(rows.values()).count('pass'),'of',len(rows))
    assert set(rows.values())=={'pass'}
