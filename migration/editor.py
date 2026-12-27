from prepare import *
BASE.mkdir()
(BASE/"games").mkdir()
EVIDENCE.mkdir()
(EVIDENCE/"sources.json").write_text('{"resolved":{}}')
editor=max((f for f in Path("editor").resolve().rglob("blazium.linuxbsd.editor*.mono*") if f.is_file() and f.stat().st_size>50000000),key=lambda f:f.stat().st_size)
template=max((f for f in Path("template").resolve().rglob("blazium.linuxbsd.template_release*.mono*") if f.is_file() and f.stat().st_size>20000000),key=lambda f:f.stat().st_size)
editor.chmod(0o755)
(editor.parent/"_sc_").touch()
print(editor,cmd(editor,"--version"),template)
assert list((editor.parent/"GodotSharp/Tools/nupkgs").glob("BlaziumSharp.*.nupkg"))
old=BASE/"old"
old.mkdir()
asset="BlaziumEditor_v0.9.149_linux.mono.x86_64.zip"
cmd("gh","release","download","v0.9.149","-R","blazium-games/blazium","-p",asset)
with zipfile.ZipFile(asset) as z:
    for n in z.namelist():
        if "/nupkgs/" in n and n.endswith(".nupkg"):
            p=old/Path(n).name
            p.write_bytes(z.read(n))
assert list(old.glob("BlaziumSharp.*.nupkg"))
(BASE/"bins.json").write_text(json.dumps({"0.9.149-mono":[str(editor),str(template)]}))

pkg=next(old.glob("BlaziumSharp.*.nupkg"))
with zipfile.ZipFile(pkg) as z:
    api=next(s for s in z.namelist() if s.startswith("lib/") and s.endswith("/GodotSharp.dll"))
    (old/"GodotSharp.dll").write_bytes(z.read(api))
print("dev packages",list((editor.parent/"GodotSharp/Tools/nupkgs").glob("*.nupkg")))
