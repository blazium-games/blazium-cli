from prepare import BASE, EVIDENCE, WIN, Path, json, os, shutil, sp, hashlib
import re, traceback, time
from concurrent.futures import ThreadPoolExecutor
from PIL import Image

bins=json.loads((BASE/"bins.json").read_text())
sources=json.loads((EVIDENCE/"sources.json").read_text())["resolved"]
versions=["0.9.149"]
ext=".exe" if WIN else ""
if WIN:
    import ctypes
    ctypes.windll.kernel32.SetErrorMode(3)

def fixture(name):
    p=BASE/"games"/name
    p.mkdir()
    (p/"project.godot").write_text('''config_version=5
[application]
config/name="UpgradeManaged"
config/features=PackedStringArray("4.3", "C#", "GL Compatibility")
run/main_scene="res://main.tscn"
[dotnet]
project/assembly_name="UpgradeManaged"
[rendering]
renderer/rendering_method="gl_compatibility"
''')
    (p/"main.tscn").write_text('''[gd_scene load_steps=3 format=3]
[ext_resource type="Script" path="res://Player.cs" id="1"]
[ext_resource type="Script" path="res://enemy.luau" id="2"]
[node name="Player" type="Label"]
script = ExtResource("1")
[node name="Enemy" type="Node" parent="."]
script = ExtResource("2")
''')
    (p/"Player.cs").write_text('using Godot;\npublic partial class Player:Label {public override void _Ready(){Text="C# game loaded";GD.Print("MANAGED_OK");}}\n')
    (p/"enemy.luau").write_text('local Enemy = { extends = "Node" }\nfunction Enemy:_ready()\n print("LUAU_OK")\nend\nreturn Enemy\n')
    if name.startswith("managed_"):
        (p/"enemy.luau").unlink()
        scene=p/"main.tscn"
        scene.write_text("".join(l for l in scene.read_text().splitlines(True) if "enemy.luau" not in l and "Enemy" not in l and 'ExtResource("2")' not in l))
    packages=Path(bins["0.9.149-mono"][0]).parent/"GodotSharp/Tools/nupkgs"
    sdk=next(packages.glob("*.NET.Sdk.*.nupkg")).name[:-6].replace(".Sdk.",".Sdk/")
    (p/"UpgradeManaged.csproj").write_text(f'<Project Sdk="{sdk}"><PropertyGroup><TargetFramework>net10.0</TargetFramework><EnableDynamicLoading>true</EnableDynamicLoading><NuGetAudit>false</NuGetAudit></PropertyGroup></Project>')
    (p/"NuGet.Config").write_text(f'<configuration><packageSources><clear/><add key="engine" value="{packages}"/><add key="nuget" value="https://api.nuget.org/v3/index.json"/></packageSources></configuration>')
    sp.run(["dotnet","new","sln","--format","sln","--name","UpgradeManaged"],cwd=p,check=True)
    sp.run(["dotnet","sln","add","UpgradeManaged.csproj"],cwd=p,check=True)

def snapshot(p):
    files={}
    for f in p.rglob("*"):
        if any(x in f.relative_to(p).parts for x in [".git",".godot",".blazium","bin","obj"]) or not f.is_file(): continue
        with f.open("rb") as stream: files[f.relative_to(p).as_posix()]=hashlib.file_digest(stream,"sha256").hexdigest()
    return files

def run(folder,phase,exe,args,env,timeout):
    log=folder/(phase+".log")
    with log.open("wb") as out:
        try:
            rc=sp.run([exe,*args],cwd=Path(exe).parent,stdout=out,stderr=sp.STDOUT,timeout=timeout,env=env).returncode
        except sp.TimeoutExpired: rc="timeout"
    return rc,log.read_text(encoding="utf8",errors="replace")

def inspect(name):
    p=BASE/"games"/name
    history=[]
    root=EVIDENCE/name
    root.mkdir(exist_ok=True)
    try:
        if name.startswith("managed"): fixture(name)
        if name in ("legacy","godot48"): shutil.copytree(BASE/"original",p)
        project=next(p.glob("project.blazium"),p/"project.godot")
        cfg=project.read_text(encoding="utf-8-sig").replace('config/name="UpgradeManaged"',f'config/name="{name}"')
        if name=="games_plugin": cfg=cfg.replace("[application]",'[application]\nrun/main_scene="res://examples/analytics_demo.tscn"')
        if name=="games_plugin": cfg+='\n[editor_plugins]\nenabled=PackedStringArray("res://addons/blazium_games/plugin.cfg")\n'
        if "[autoload]" not in cfg: cfg+="\n[autoload]\n"
        project.write_text(cfg.replace("[autoload]",'[autoload]\nUpgradeProbe="*res://upgrade_probe.gd"'),encoding="utf8")
        shutil.copy("migration/probe.gd",p/"upgrade_probe.gd")
        presets=p/"export_presets.cfg"
        original=presets.read_bytes() if presets.exists() else b""
        idx=max([-1]+[int(n) for n in re.findall(rb"\[preset\.(\d+)\]",original)])+1
        platform="Windows Desktop" if WIN else "Linux"
        test_template=BASE/(name+"-template"+ext)
        presets.write_bytes(original+f'''
[preset.{idx}]
name="Upgrade"
platform="{platform}"
runnable=true
export_filter="all_resources"
include_filter=""
exclude_filter=""
export_path=""
[preset.{idx}.options]
custom_template/release="{test_template.as_posix()}"
binary_format/architecture="x86_64"
application/modify_resources=false
debug/export_console_wrapper=0
'''.encode())
        if name=="godot48":
            editor=bins["official"]
            code,log=run(root,"godot",editor,["--headless","--path",str(p),"--import"],dict(os.environ),120)
            assert code==0 and "4.8.stable" in log,log[-300:]
            save=p/"save_settings.gd"
            save.write_text("extends SceneTree\nfunc _initialize():\n    ProjectSettings.set_setting('application/config/features', PackedStringArray(['4.8', 'GL Compatibility']))\n    quit(ProjectSettings.save())\n")
            code,log=run(root,"save",editor,["--headless","--path",str(p),"--script","res://save_settings.gd"],dict(os.environ),60)
            assert code==0,log[-300:]
            save.unlink()
            print("Official Godot 4.8 saved default_project")
        initial=snapshot(p)
        steps=["0.6.1001","0.9.155"] if name=="legacy" else versions
        if name=="godot48": steps=["0.9.155","back"]
        if name=="managed_fresh": steps=["0.9.155"]
        for v in steps:
            folder=root/v
            folder.mkdir()
            row={"version":v}
            history.append(row)
            try:
                key=("0.9.149" if v=="back" else v)+("-mono" if name.startswith("managed") else "")
                editor,template=bins[key]
                shutil.copyfile(template,test_template)
                dest=BASE/"out"/name/v
                dest.mkdir(parents=True)
                game=dest/("play"+ext)
                env=dict(os.environ,PASS_ID=v,SHOT=str(folder/"game.png"),DOTNET_NOLOGO="1",DOTNET_CLI_TELEMETRY_OPTOUT="1")
                if name.startswith("managed"):
                    env["NUGET_PACKAGES"]=str(BASE/("cache-"+name+("-"+key if name in ["managed_matched","managed_cache"] else "")))
                    packages=Path(editor).parent/"GodotSharp/Tools/nupkgs"
                    row["sdk"]=[f.name for f in packages.glob("*.NET.Sdk.*.nupkg")]
                    row["hashes"]={f.name:hashlib.sha256(f.read_bytes()).hexdigest()[:12] for f in packages.glob("*.nupkg")}
                    if name=="managed_stale":
                        # Reproduce a wrong assembly in the publish directory without mixing SDK versions.
                        (p/"Directory.Build.targets").write_text(f'''<Project><Target Name="TestOldApi" AfterTargets="Publish">
                        <Copy SourceFiles="{BASE/'old'/'GodotSharp.dll'}" DestinationFiles="$(PublishDir)/GodotSharp.dll"/>
                        </Target></Project>''')
                    if name in sources:
                        cfgpath=p/"NuGet.Config"
                        cfgpath.write_text(re.sub('key="engine" value="[^"]+"',lambda m:'key="engine" value="'+str(packages)+'"',cfgpath.read_text()))
                    if name in ["managed_clean","managed_matched"]:
                        for child in [".godot",".blazium","obj","bin"]:
                            if (p/child).exists():shutil.rmtree(p/child)
                args=["--headless","--disable-crash-handler","--path",str(p)]
                row["import"],a=run(folder,"import",editor,args+["--import"],env,150)
                if name in ("default_project","godot48"):
                    code,log=run(folder,"menu",editor,args+["--script","res://tests/startup.gd"],env,30)
                    row["menu"]=code==0 and "Starter menu and HUD passed" in log
                    if not row["menu"]: print("MENU",log[-500:])
                row["export"],b=run(folder,"export",editor,args+["--export-release","Upgrade",str(game)],env,360)
                for line in b.splitlines():
                    if any(word in line for word in ["callback layout","failed to export","ERROR:","error NU","error MSB","ERROR ","Export .NET","error CS"]):print(line[:500])
                row["rejected"]="incompatible native callback layout" in b and "NUGET_PACKAGES" in b
                print("export",row["export"],"file",game.is_file(),"rejected",row["rejected"],b[-1000:])
                c=""
                if name=="managed_current" and game.is_file() and not row["rejected"]:
                    game.chmod(0o755)
                    flags=["--audio-driver","Dummy","--windowed","--resolution","800x500","--rendering-method","gl_compatibility","--disable-crash-handler"]
                    if WIN: flags+=["--rendering-driver","opengl3_angle"]
                    row["game"],c=run(folder,"game",game,flags+["--log-file",str(folder/"runtime.txt")],env,40)
                    runtime=folder/"runtime.txt"
                    if runtime.exists(): c+="\n"+runtime.read_text(encoding="utf8",errors="replace")
                    for label in ["SAVE","SCENE","INPUT"]:
                        found=re.search("UPGRADE_"+label+"=(.*)",c)
                        if found:
                            value=found[1].strip()
                            if label=="INPUT":
                                (folder/"input.txt").write_text(value,encoding="utf8")
                                value=hashlib.sha256(re.sub(r"#\d+","#",value).encode()).hexdigest()[:10]
                            row[label]=value
                    if name.startswith("managed"):
                        row["runtime"]=[l[:220] for l in c.splitlines() if re.search("NET|Exception|Unhandled|mismatch|[Ee]rror|LUAU|MANAGED|GodotSharp|[Vv]ersion",l)][:20]
                        row["languages"]=["MANAGED_OK" in c,"LUAU_OK" in c]
                    if (folder/"game.png").exists():
                        with Image.open(folder/"game.png") as im: row["pixels"]=len(set(im.convert("RGB").resize((60,40)).getdata()))
                row["errors"]=sorted(set(line[:200] for line in (a+b+c).splitlines() if re.search(r"(SCRIPT ERROR|ERROR:|FATAL|Parse Error|error CS|error MSB)",line)))[:12]
                row["warnings"]=sum(1 for line in (a+b+c).splitlines() if "WARNING:" in line)
                now=snapshot(p)
                row["changed"]=sorted(k for k in initial.keys()|now.keys() if initial.get(k)!=now.get(k))
                row["settings"]=now.get(project.name)==initial[project.name]
                row["presets"]=now.get(presets.name)==initial[presets.name]
                shutil.rmtree(dest)
            except Exception:
                row["problem"]=traceback.format_exc()[-500:]
            print(name,v,str(row)[:330])
            (root/"checks.json").write_text(json.dumps(history,indent=2))
    except Exception:
        (root/"failed.txt").write_text(traceback.format_exc())
        print(name,traceback.format_exc()[-400:])

for name in ["managed_stale","managed_current"]:
    sources[name]=""
    inspect(name)
rows=[json.loads((EVIDENCE/k/"checks.json").read_text())[0] for k in sources]
print([(r.get("export"),r.get("rejected"),r.get("languages"),r.get("SCENE"),r.get("problem")) for r in rows])
assert rows[0]["rejected"] and rows[0]["export"]!=0
assert rows[1]["export"]==0 and rows[1]["game"]==0 and rows[1]["languages"][0]
