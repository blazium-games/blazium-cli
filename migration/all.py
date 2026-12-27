from prepare import *
import re
BASE.mkdir()
EVIDENCE.mkdir()
editor,_=release("0.9.155",False)
os.environ.pop("GH_TOKEN",None)
results={}
for n,sha in json.loads(Path("starters.json").read_text()).items():
 p=BASE/n
 assert checkout(n,sha,p)==sha
 def run(kind,*args):
  r=sp.run([editor,"--headless","--path",p,*args],stdout=sp.PIPE,stderr=sp.STDOUT,timeout=120)
  text=r.stdout.decode(errors='replace')
  (EVIDENCE/(n+'-'+kind+'.txt')).write_text(text)
  return r.returncode,text
 run('import1','--import')
 code,imp=run('import2','--import')
 rc,t=run('tests','-s','res://run_tests.gd')
 rc2,s=run('start','--quit-after','12')
 summary=next((l for l in t.splitlines() if 'Autowork done:' in l),'')
 problems=[line for line in (imp+t+s).splitlines() if 'SCRIPT ERROR' in line or 'No current camera' in line]
 if 'Launch events skipped' in s:problems.append('Unexpected unlinked warning')
 ok=code==rc2==0 and 'fail=0' in summary and not problems
 results[n]=dict(sha=sha,ok=ok,summary=summary,issues=problems[:12],exit=[code,rc,rc2])
 print(n,results[n])
 (EVIDENCE/'report.json').write_text(json.dumps(results,indent=2))
assert len(results)==28 and all(r['ok'] for r in results.values())
