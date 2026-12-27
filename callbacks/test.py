from pathlib import Path
import io,zipfile,subprocess as sp,hashlib,json,sys
platform="windows.mono.64bit" if sys.platform=="win32" else "linux.mono.x86_64"
for patch in ["149","155"]:
    v="v0.9."+patch
    asset=f"BlaziumEditor_{v}_{platform}.zip"
    repo="blazium-games/blazium"
    assets=json.loads(sp.check_output(["gh","api",f"repos/{repo}/releases/tags/{v}"]))["assets"]
    expected=next(a for a in assets if a["name"]==asset)
    sp.run(["gh","release","download",v,"-R",repo,"-p",asset],check=True)
    assert expected["size"]==Path(asset).stat().st_size
    with open(asset,"rb") as f: assert expected.get("digest") in [None,"sha256:"+hashlib.file_digest(f,"sha256").hexdigest()]
    with zipfile.ZipFile(asset) as z:
        api=next(n for n in z.namelist() if n.endswith("Api/Debug/GodotSharp.dll"))
        Path("editor"+patch+".dll").write_bytes(z.read(api))
        package=next(n for n in z.namelist() if "nupkgs/BlaziumSharp." in n and n.endswith(".nupkg"))
        with zipfile.ZipFile(io.BytesIO(z.read(package))) as pkg:
            dll=next(n for n in pkg.namelist() if n.startswith("lib/") and n.endswith("/GodotSharp.dll"))
            Path("package"+patch+".dll").write_bytes(pkg.read(dll))
