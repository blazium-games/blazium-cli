from pathlib import Path as P
import collections,subprocess,sys,json,re,xml.etree.ElementTree as ET
out=P('result')
def collect(root):
    data={}
    for file in list(root.glob('modules/*/doc_classes/*.xml'))+list(root.glob('doc/classes/*.xml')):
        cl=ET.parse(file).getroot()
        name=cl.get('name')
        mod=file.parts[2] if file.parts[1]=='modules' else 'core'
        def entry(kind,member,desc):
            data['|'.join([name,kind,member])]=[mod,bool((desc or '').strip()),str(file.relative_to(root))]
        entry('class','',cl.findtext('brief_description') or cl.findtext('description'))
        for kind in ['method','signal','member']:
            for elem in cl.findall(kind+'s/'+kind):
                entry('setting' if kind=='member' else kind,elem.get('name'),elem.text if kind=='member' else elem.findtext('description'))
    return data
if sys.argv[1]!='rank':
    b,phase=sys.argv[1:]
    official=collect(P('godot'))
    own={k:v for k,v in collect(P(b)).items() if k not in official}
    print(b,phase,len(own))
    (out/(b+phase+'.json')).write_text(json.dumps(own))
    sys.exit()
counts=collections.Counter()
with (out/'refs.txt').open('w') as refs:
    for repo in sorted(P('corpus').iterdir()):
        assert any(p.name!='.git' for p in repo.iterdir()),repo
        print(repo,subprocess.check_output(['git','-C',repo,'rev-parse','HEAD'],text=True).strip(),file=refs)
        for p in repo.rglob('*'):
            if '.git' in p.parts or not p.is_file():continue
            text=p.read_text(errors='ignore')
            counts.update(set(re.findall(r'\b\w+(?:/\w+)*\b',text)))
            counts.update(set(re.findall(r'\b\w+\.\w+\b',text)))
allrows={}
for b in ['blazium_4.8','blazium-dev']:
    source,gen=[json.loads((out/(b+phase+'.json')).read_text()) for phase in ('source','generated')]
    for key,(mod,desc,file) in (gen|source).items():
        if desc:continue
        name,kind,m=key.split('|')
        if mod=='core' and name not in ('ProjectSettings','EditorSettings'):continue
        score=counts[m or name]
        allrows.setdefault(key,[score,mod,file,[]])[-1].append(b)
with (out/'gaps.tsv').open('w') as f:
    for k,(n,m,p,bs) in sorted(allrows.items(), key=lambda i:(-i[1][0],i[0])):
        print(n,m,*k.split('|'),','.join(bs),p,sep='\t',file=f)
print(len(allrows))
