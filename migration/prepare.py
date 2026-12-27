from pathlib import Path
import hashlib, json, os, shutil, subprocess as sp, sys, zipfile

WIN = sys.platform == "win32"
BASE = Path(os.environ["RUNNER_TEMP"])/"migration"
EVIDENCE = Path("evidence").resolve()

def cmd(*args):
    return sp.check_output(args,text=True,encoding="utf-8").strip()

def checkout(repo,rev,directory):
    directory.mkdir(parents=True)
    cmd("git","init","-q",directory)
    cmd("git","-C",directory,"fetch","-q","--depth=1","https://github.com/blazium-games/"+repo+".git",rev)
    cmd("git","-C",directory,"checkout","-q","--detach","FETCH_HEAD")
    return cmd("git","-C",directory,"rev-parse","HEAD")

def release(v,mono):
    dest=BASE/(v+("-mono" if mono else ""))
    dest.mkdir()
    suffix=("windows" if WIN else "linux")+(".mono" if mono else "")+(".64bit" if WIN else ".x86_64")
    names=["BlaziumEditor_v"+v+"_"+suffix+".zip","Blazium_v"+v+("_mono" if mono else "")+"_export_templates.tpz"]
    assets={a["name"]:a for a in json.loads(cmd("gh","api","repos/blazium-games/blazium/releases/tags/v"+v))["assets"]}
    target="windows_release_x86_64.exe" if WIN else "linux_release.x86_64"
    for n,name in enumerate(names):
        archive=BASE/name
        print("Fetch",name)
        for attempt in range(3):
            sp.run(["gh","release","download","v"+v,"-R","blazium-games/blazium","-p",name,"-O",archive,"--clobber"])
            if archive.exists() and archive.stat().st_size==assets[name]["size"]:
                with archive.open("rb") as stream:
                    digest="sha256:"+hashlib.file_digest(stream,"sha256").hexdigest()
                if assets[name].get("digest") in (None,digest): break
        else: raise RuntimeError(name)
        with zipfile.ZipFile(archive) as z:
            if n==0: z.extractall(dest)
            else:
                item=next(f for f in z.namelist() if Path(f).name==target)
                with z.open(item) as src,(dest/target).open("wb") as out: shutil.copyfileobj(src,out)
        archive.unlink()
    editor=max((f for f in dest.rglob("*") if f.is_file() and f.name!=target),key=lambda f:f.stat().st_size)
    editor.chmod(0o755)
    (editor.parent/"_sc_").touch()
    print(editor,cmd(editor,"--version"))
    return [str(editor),str(dest/target)]

if __name__=="__main__":
    BASE.mkdir()
    EVIDENCE.mkdir(exist_ok=True)
    versions={}
    for v in ["0.9.83","0.9.149","0.9.155","0.6.1001"]:
        for mono in ([False,True] if v!="0.6.1001" else [False]):
            key=v+("-mono" if mono else "")
            try: versions[key]=release(v,mono)
            except Exception as err: print("missing",key,err)
    asset="Godot_v4.8-stable_"+("win64.exe.zip" if WIN else "linux.x86_64.zip")
    cmd("gh","release","download","4.8-stable","-R","godotengine/godot","-p",asset,"-O",BASE/asset)
    with zipfile.ZipFile(BASE/asset) as z: z.extractall(BASE/"godot")
    official=max((BASE/"godot").rglob("*"),key=lambda f:f.stat().st_size)
    official.chmod(0o755)
    versions["official"]=str(official)
    (BASE/"bins.json").write_text(json.dumps(versions))
    projects={}
    catalog=BASE/"catalog"
    sha=checkout("blazium-templates","HEAD",catalog)
    sources={"default_project":"18d7c02e1db9a7ebbfc870b64aa0aaad86bb73a9","games_plugin":"419fbbd9904939c5bcce8b3a4a26fd6ac825f62c"}
    for name,rev in sources.items():
        try:
            projects[name]=checkout(name,rev,BASE/"games"/name)
            print("Source",name,projects[name])
        except Exception as err: print("missing",name,err)
    (EVIDENCE/"sources.json").write_text(json.dumps({"catalog":sha,"requested":sources,"resolved":projects},indent=2))
