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
        entry('class','',(cl.findtext('brief_description') or '').strip() or cl.findtext('description'))
        for kind in ['method','signal','member']:
            for elem in cl.findall(kind+'s/'+kind):
                entry('setting' if kind=='member' else kind,elem.get('name'),elem.text if kind=='member' else elem.findtext('description'))
    return data
# Identify settings registered only on specific platforms and public classes
# without config.py doc paths, including those emitted into doc/classes.
def registrations(root):
    classes={}
    settings={}
    for p in sorted((root/'modules').glob('*/**/*')):
        m=p.parts[2]
        if p.suffix not in ('.cpp','.h','.mm') or {'thirdparty','tests','vendor'} & set(p.parts):continue
        s=p.read_text(errors='ignore')
        s=re.sub(r'/\*.*?\*/','',s,flags=re.S)
        s=re.sub(r'(?m)^\s*//.*','',s)
        for cls in re.findall(r'(?:GDREGISTER_\w*CLASS\s*\(\s*|ClassDB::register_\w*class\s*<\s*)(\w+)',s):
            classes[cls]=(m,str(p.relative_to(root)))
        for part in re.finditer(r'\bvoid\s+(\w+)::_bind_methods\s*\([^)]*\)\s*\{(.*?)^\}',s,re.S|re.M):
            cls,body=part.groups()
            for kind,pattern in [('method',r'\bD_METHOD\s*\(\s*"([\w]+)"'),('signal',r'\bADD_SIGNAL\s*\(\s*MethodInfo\s*\(\s*"(\w+)"')]:
                for name in re.findall(pattern,body):
                    settings[cls+'|'+kind+'|'+name]=[m,False,str(p.relative_to(root))]
        for typ,name in re.findall(r'\b(GLOBAL_DEF\w*|EDITOR_DEF\w*|_def_identity_setting)\s*\(\s*"([^"]+/[^"]+)"',s):
            k='EditorSettings' if typ.startswith('EDITOR') else 'ProjectSettings'
            settings[k+'|setting|'+name]=[m,False,str(p.relative_to(root))]
    return classes,settings

if sys.argv[1]!='rank':
    b,phase=sys.argv[1:]
    official=collect(P('godot'))
    own={k:v for k,v in collect(P(b)).items() if k not in official}
    if phase=='source':
        base,defaults=registrations(P('godot'))
        classes,settings=registrations(P(b))
        for cls,(mod,path) in classes.items():
            key=cls+'|class|'
            if cls not in base and key not in official and cls!='T':
                own.setdefault(key,[mod,False,path])
        for key,value in settings.items():
            if key not in defaults and key not in official and (key.split('|')[0] in classes or '|setting|' in key):
                own.setdefault(key,value)
        (out/(b+'classes.json')).write_text(json.dumps(classes))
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
    classes=json.loads((out/(b+'classes.json')).read_text())
    for key,(mod,desc,file) in (gen|source).items():
        if desc:continue
        name,kind,m=key.split('|')
        if name.startswith('_') or name in ('Object','RefCounted') and file.endswith('.cpp'):continue
        if mod=='core' and name in classes:
            mod=classes[name][0]
        if mod=='core' and name not in ('ProjectSettings','EditorSettings'):continue
        if name in ('ProjectSettings','EditorSettings') and kind!='setting':continue
        if key in gen and gen[key][1] and file.endswith(('.cpp','.h','.mm')):continue
        score=counts[m or name]
        allrows.setdefault(key,[score,mod,file,[]])[-1].append(b)
with (out/'gaps.tsv').open('w') as f:
    for k,(n,m,p,bs) in sorted(allrows.items(), key=lambda i:(-i[1][0],i[0])):
        print(n,m,*k.split('|'),','.join(bs),p,sep='\t',file=f)
print(len(allrows))
