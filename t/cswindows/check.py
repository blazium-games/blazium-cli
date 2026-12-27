"""Exports a C# game with the Windows .NET editor and starts it with ANGLE. Usage: check.py VERSION EDITOR"""
import re, shutil, subprocess, sys
from pathlib import Path

V = sys.argv[1]
ROOT = Path.cwd()
OUT = ROOT / "out"
OUT.mkdir()
NOTE = re.compile(r"InterDVD|LiveWallpaper|rc_owner|csharp_script|crash|FATAL|SCRIPT ERROR|Failed|Unhandled", re.I)


def run(title, *args, cwd=ROOT, limit=900):
    try:
        p = subprocess.run([str(a) for a in args], cwd=cwd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, encoding="utf-8", errors="replace", timeout=limit)
        code, log = p.returncode, p.stdout
    except subprocess.TimeoutExpired as e:
        code, log = -1, str(e)
    (OUT / (re.sub(r"\W+", "-", title) + ".log")).write_text(log, encoding="utf-8")
    print(f"RESULT|{V}|{title}|exit {code} (0x{code & 0xFFFFFFFF:08X})", flush=True)
    for line in [x for x in log.splitlines() if NOTE.search(x)][:12]:
        print("   ", line[:260])
    return code, log


exe = Path(sys.argv[2]).resolve()
packs = exe.parent / "GodotSharp" / "Tools" / "nupkgs"
sdk = next(x.name for x in packs.glob("Blazium.NET.Sdk.*.nupkg"))[len("Blazium.NET.Sdk."):-len(".nupkg")]
print("SDK", sdk)
game = ROOT / "game"
(game / "Angle.csproj").write_text(f'<Project Sdk="Blazium.NET.Sdk/{sdk}"><PropertyGroup><TargetFramework>net10.0</TargetFramework><EnableDynamicLoading>true</EnableDynamicLoading></PropertyGroup></Project>\n')
(game / "nuget.config").write_text(f'<configuration><packageSources><add key="engine" value="{packs}" /></packageSources></configuration>\n')

base = [exe, "--headless", "--path", game]
run("import", *base, "--import")
for kind in ("debug", "release"):
    for i in (1, 2, 3):
        d = ROOT / f"{kind}{i}"
        d.mkdir()
        run(f"export {kind} {i}", *base, f"--export-{kind}", "Windows", d / "game.exe")
        print("    files:", ", ".join(f"{x.name} {x.stat().st_size if x.is_file() else 'folder'}" for x in sorted(d.iterdir())))
run("export pack", *base, "--export-pack", "Windows", OUT / "game.zip")
for kind in ("debug", "release"):
    d = ROOT / f"{kind}1"
    if not (d / "game.exe").exists():
        print(f"RESULT|{V}|start {kind}|no exported game")
        continue
    run(f"start {kind}", d / "game.exe", "--rendering-method", "gl_compatibility", "--rendering-driver", "opengl3_angle", "--audio-driver", "Dummy", "--resolution", "640x360", cwd=d, limit=180)
    for n in ("result.txt", "csharp.txt"):
        print("   ", n, (d / n).read_text().split("\n") if (d / n).exists() else "missing")
    if (d / "shot.png").exists():
        shutil.copy(d / "shot.png", OUT / f"{kind}.png")
code = (game / "Main.cs").read_text()
(game / "Main.cs").write_text(code.replace("GD.Print(", "ThisDoesNotExist("))
(ROOT / "broken").mkdir()
run("export of a broken project", *base, "--export-debug", "Windows", ROOT / "broken" / "game.exe")
