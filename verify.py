"""Public Windows Mono export regression. Uses the public ANGLE project from 512e703."""
import ctypes
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
import sys
import zipfile

from PIL import Image

ROOT = Path.cwd()
OUT = ROOT / "evidence"
VERSION = "0.9.182"
OLD = "0.9.149"
SHA = "7c76e1329e5b19f688f29a2eb276056108830b58"
REPO = "blazium-games/blazium"
CRASH = re.compile(r"Wrapper class not found|!rc_owner|_instance_binding_reference_callback|"
                   r"handle_crash|Fatal error|Unhandled exception|CrashHandlerException", re.I)
BUILD_FAIL = re.compile(r"Failed to build|\.NET build failed|Build.*failed|error CS1029|"
                        r"Failed to export .NET|\.NET project.*failed|BROKEN_EXPORT", re.I)


def asset(version, name):
    tag = "v" + version
    release = json.loads(sp.check_output(["gh", "api", f"repos/{REPO}/releases/tags/{tag}"]))
    assert not release["draft"] and release["published_at"] and release["tag_name"] == tag
    if version == VERSION:
        assert release["target_commitish"] == SHA
    info, = [x for x in release["assets"] if x["name"] == name and x["state"] == "uploaded"]
    sp.run(["gh", "release", "download", tag, "-R", REPO, "-p", name], check=True)
    with open(name, "rb") as f:
        digest = "sha256:" + hashlib.file_digest(f, "sha256").hexdigest()
    assert digest == info["digest"] and Path(name).stat().st_size == info["size"]
    print("VERIFIED", name, digest)
    with (OUT / "assets.txt").open("a") as f:
        print(name, digest, file=f)
    return zipfile.ZipFile(name)


def fetch():
    OUT.mkdir()
    with asset(VERSION, f"BlaziumEditor_v{VERSION}_windows.mono.64bit.zip") as z:
        z.extractall("editor")
    with asset(VERSION, f"Blazium_v{VERSION}_mono_export_templates.tpz") as z:
        folder = ROOT / "templates"
        folder.mkdir()
        for name in z.namelist():
            if Path(name).name in ["version.txt", "windows_debug_x86_64.exe", "windows_release_x86_64.exe"]:
                (folder / Path(name).name).write_bytes(z.read(name))
        assert (folder / "version.txt").read_text().strip() == VERSION + ".release.mono"
        for kind in ["debug", "release"]:
            assert (folder / f"windows_{kind}_x86_64.exe").stat().st_size > 1_000_000
    with asset(OLD, f"BlaziumEditor_v{OLD}_windows.mono.64bit.zip") as z:
        old = ROOT / "old"
        old.mkdir()
        for name in z.namelist():
            if "/nupkgs/" in name and name.endswith(".nupkg"):
                (old / Path(name).name).write_bytes(z.read(name))
        assert list(old.glob("BlaziumSharp.*.nupkg"))


def validate(title, code, log, reason):
    expected = 1 if reason else 0
    if code != expected or CRASH.search(log):
        raise AssertionError(f"{title} exit {code} (0x{code & 0xffffffff:08X}), expected {expected}, crash={bool(CRASH.search(log))}")
    if reason == "callback":
        assert "incompatible native callback layout" in log and "NUGET_PACKAGES" in log
        assert "Project export for preset" in log
    elif reason == "compiler":
        assert BUILD_FAIL.search(log), "Missing .NET failure diagnostic"
        assert "incompatible native callback layout" not in log
    else:
        assert "incompatible native callback layout" not in log
        assert "SCRIPT ERROR:" not in log and "error CS" not in log


def run(title, args, env, cwd=ROOT, reason=None):
    result = sp.run(list(map(str, args)), cwd=cwd, env=env, timeout=360, stdout=sp.PIPE,
                    stderr=sp.STDOUT, encoding="utf8", errors="replace")
    log = result.stdout
    print(title, result.returncode, flush=True)
    for line in log.splitlines():
        if CRASH.search(line) or BUILD_FAIL.search(line) or "ERROR:" in line or "incompatible native callback" in line:
            print(line[:350])
    try:
        validate(title, result.returncode, log, reason)
    except Exception:
        print(log[-1700:])
        raise
    record(title, "exit", result.returncode, reason or "ok")
    return log


def record(*args):
    with (OUT / "result.txt").open("a", encoding="utf8") as f:
        print(*args, file=f)


def fixture(name, packages):
    game = ROOT / name
    shutil.copytree(ROOT / "game", game)
    sdk, = packages.glob("Blazium.NET.Sdk.*.nupkg")
    version = sdk.name.removeprefix("Blazium.NET.Sdk.").removesuffix(".nupkg")
    assert version == "4.8.0-dev", version
    record(name, "SDK", version, "source", OLD if name == "stale" else VERSION)
    (game / "Angle.csproj").write_text(f'''<Project Sdk="Blazium.NET.Sdk/{version}">
  <PropertyGroup>
    <TargetFramework>net10.0</TargetFramework>
    <EnableDynamicLoading>true</EnableDynamicLoading>
    <NuGetAudit>false</NuGetAudit>
  </PropertyGroup>
</Project>''')
    (game / "NuGet.Config").write_text(f'''<configuration><packageSources>
      <clear/><add key="engine" value="{packages.as_posix()}"/>
      <add key="nuget" value="https://api.nuget.org/v3/index.json"/>
    </packageSources></configuration>''')
    with (game / "export_presets.cfg").open("a") as f:
        print('\napplication/modify_resources=false\ndebug/export_console_wrapper=0', file=f)
        for kind in ["debug", "release"]:
            template = ROOT / "templates" / f"windows_{kind}_x86_64.exe"
            print(f'custom_template/{kind}="{template.as_posix()}"', file=f)
    env = {k:v for k,v in os.environ.items() if not re.search("TOKEN|SECRET|PASSWORD|GITHUB|ACTIONS_", k, re.I)}
    env["NUGET_PACKAGES"] = str(ROOT / f"cache-{name}")
    return game, env


def test():
    ctypes.windll.kernel32.SetErrorMode(3)
    editor = max((p for p in Path("editor").rglob("*.exe") if "console" not in p.name.lower()),
                 key=lambda p:p.stat().st_size).resolve()
    (editor.parent / "_sc_").touch()
    version = sp.check_output([editor, "--version"], text=True).strip()
    print("EDITOR", version)
    assert VERSION in version and SHA[:8] in version and "mono" in version, version
    record("editor", VERSION, SHA)
    sdk_version = sp.check_output(["dotnet","--version"], text=True).strip()
    assert sdk_version == "10.0.300", sdk_version
    record("dotnet", sdk_version)
    for name, source in [("matched", editor.parent / "GodotSharp/Tools/nupkgs"), ("stale", ROOT / "old")]:
        game, env = fixture(name, source)
        base = [editor, "--headless", "--path", game]
        run(name + " import", [*base, "--import"], env)
        if name == "stale":
            dest = ROOT / "mismatch"
            dest.mkdir()
            log = run("stale release", [*base,"--export-release","Windows",dest/"game.exe"],env,reason="callback")
            count = re.search(r"incompatible native callback layout \(\d+ entries, editor expects \d+\)", log)
            record(count[0] if count else "incompatible native callback layout", "NUGET_PACKAGES")
            continue
        for broken in (False, True):
            if broken:
                with (game / "Main.cs").open("a") as f:
                    print("\n#error BROKEN_EXPORT", file=f)
            for kind in ["debug", "release", "pack"]:
                case = ("broken" if broken else "matched") + "-" + kind
                folder = ROOT / case
                folder.mkdir()
                target = folder / ("game.zip" if kind == "pack" else "game.exe")
                run(case, [*base, "--export-" + kind, "Windows", target], env,
                    reason="compiler" if broken else None)
                if broken:
                    continue
                assert target.stat().st_size > 0
                if kind == "pack":
                    with zipfile.ZipFile(target) as z:
                        assert z.namelist() and z.testzip() is None
                    continue
                assert target.with_suffix(".pck").stat().st_size > 0
                run("play-" + kind, [target, "--rendering-method", "gl_compatibility", "--rendering-driver",
                    "opengl3_angle", "--audio-driver", "Dummy", "--resolution", "640x360"], env, folder)
                assert (folder / "csharp.txt").read_text().strip() == "C# runs"
                assert (folder / "result.txt").read_text().splitlines()[0] == "x86_64"
                shot = folder / "shot.png"
                with Image.open(shot) as image:
                    assert image.size == (640,360)
                    assert len(image.convert("RGB").getcolors(640*360)) > 50
                shutil.copyfile(shot, OUT / (kind + ".png"))
                record(kind, "C# runs", "x86_64", "640x360")
    record("PASS")
    print("PASS")


if __name__ == "__main__":
    if not __debug__ or sys.platform != "win32":
        raise RuntimeError("Use Windows Python without -O")
    {"fetch":fetch, "test":test}[sys.argv[1]]()
