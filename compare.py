"""Open the same demo in two editors and return to the original editor."""
import difflib
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess as sp
import sys
import time
import zipfile

from PIL import Image, ImageGrab, ImageDraw

ROOT = Path.cwd()
OUT = ROOT / "evidence"
REF = "64e8cd6dd1495acf1dfa1461d632b9b18abeab0e"
DEMOS = ["2d/pong", "3d/csg", "gui/control_gallery", "networking/multiplayer_pong", "plugins", "mono/pong"]
ASSETS = {
    "godot": ("godotengine/godot", "4.8-stable", {
        "Godot_v4.8-stable_linux.x86_64.zip": "df6cc1aa1dab73ae61bfe9607a4cbcd8e9d8312f1c2792bc7234c2c3bb3b8893",
        "Godot_v4.8-stable_export_templates.tpz": "b8469c093e25fab3b78c8e3e12474cd962550116ba363eac7bb83adc9c730c78",
        "Godot_v4.8-stable_mono_linux_x86_64.zip": "f470bda737ca82c46049b8a94886f56242652b3d65e3dae40606a34a53d60324",
        "Godot_v4.8-stable_mono_export_templates.tpz": "f2c760514f465d963bd50a213e3f13c8eac1dd225cd2ed1985f854e80ff79cfd",
    }),
    "blazium": ("blazium-games/blazium", "v0.9.182", {
        "BlaziumEditor_v0.9.182_linux.x86_64.zip": "532fb4d40c49711d9f7c2bd621276fca8093a6d3760256a7c580909044ba2994",
        "Blazium_v0.9.182_export_templates.tpz": "3f047266fc5910dd1fc018735a3143905ff3d59a5d6d3128e5fbc4d5dfbe1fa3",
        "BlaziumEditor_v0.9.182_linux.mono.x86_64.zip": "02decdbc484f43748f5905a9ac65279fb7834b2a1fc1cb7cc580879542c38685",
        "Blazium_v0.9.182_mono_export_templates.tpz": "ae99c26b035c7bb3860a77d08b3ee7fd7ba8942661da7cf9dced4f6128930222",
    }),
}


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def fetch():
    OUT.mkdir()
    sp.run(["git", "clone", "--filter=blob:none", "--no-checkout",
            "https://github.com/godotengine/godot-demo-projects.git", "official"], check=True)
    git = ["git", "-C", "official"]
    sp.run(git + ["sparse-checkout", "set", *DEMOS], check=True)
    sp.run(git + ["checkout", "--detach", REF], check=True)
    assert sp.check_output(git + ["rev-parse", "HEAD"], text=True).strip() == REF
    for name, text in [("LICENSE.md", "Permission is hereby granted"),
                       ("3d/csg/textures/checker.LICENSE.md", "CC0 1.0")]:
        original = Path("official") / name
        assert text.lower() in original.read_text().lower()
        shutil.copy(original, OUT / original.name)
    with (OUT / "pins.txt").open("w") as f:
        print("godotengine/godot-demo-projects", REF, *DEMOS, file=f)
        print("dotnet", sp.check_output(["dotnet", "--version"], text=True).strip(), file=f)
        for engine, (repo, tag, files) in ASSETS.items():
            for name, sha in files.items():
                dest = ROOT / (engine + ("-mono" if "mono" in name else ""))
                dest.mkdir(exist_ok=True)
                url = f"https://github.com/{repo}/releases/download/{tag}/{name}"
                sp.run(["curl", "-fsSL", "--retry", "4", "-o", name, url], check=True)
                assert digest(Path(name)) == sha, name
                print("Verified", name, sha)
                print(sha, url, file=f, flush=True)
                with zipfile.ZipFile(name) as z:
                    if name.endswith(".zip"):
                        z.extractall(dest)
                    else:
                        for member in z.namelist():
                            leaf = Path(member).name
                            if leaf.startswith("linux_debug.x86_64") or leaf.startswith("linux_debug_x86_64") or leaf == "version.txt":
                                (dest / leaf).write_bytes(z.read(member))
                        exe, = [p for p in dest.glob("linux_debug*") if p.stat().st_size > 1000000]
                        exe.rename(dest / "debug")
                        (dest / "debug").chmod(0o755)
                        print(dest.name, (dest / "version.txt").read_text().strip(), file=f)
                Path(name).unlink()


def snapshot(project):
    return {str(p.relative_to(project)): digest(p) for p in sorted(project.rglob("*"))
            if p.is_file() and p.relative_to(project).parts[0] not in (".godot", ".blazium", ".mono", "obj", "bin")}


def keys(text):
    section = ""
    found = {}
    for line in text.splitlines():
        if line.startswith("["):
            section = line
        elif re.match(r"^[\w./-]+=", line):
            key, value = line.split("=", 1)
            found[section + key] = value
    return found


def save(out, obj):
    out.write_text(json.dumps(obj, indent=2) + "\n")


def call(cmd, log, cwd, env, limit=100, shot=None):
    with log.open("w") as output:
        proc = sp.Popen(cmd, cwd=cwd, env=env, stdout=output, stderr=sp.STDOUT)
        try:
            if shot:
                for _ in range(40):
                    if proc.poll() is not None:
                        break
                    time.sleep(.25)
                    windows = sp.run(["xdotool", "search", "--onlyvisible", "--name", "."],
                                     capture_output=True, text=True).stdout.splitlines()
                    if windows:
                        time.sleep(3)
                        if proc.poll() is None:
                            screen = ImageGrab.grab(xdisplay=os.environ["DISPLAY"]).convert("RGB")
                            box = screen.getbbox()
                            if box:
                                screen.crop(box).save(shot)
                        break
            return proc.wait(timeout=limit)
        except sp.TimeoutExpired:
            proc.kill()
            proc.wait()
            return "timeout"
        finally:
            if proc.poll() is None:
                proc.kill()
                proc.wait()


def check(demo, adapted, results):
    mono = demo.startswith("mono/")
    name = demo.replace("/", "-") + ("-matched" if adapted else "")
    base = OUT / name
    base.mkdir()
    project = ROOT / name
    shutil.copytree(ROOT / "official" / demo, project)
    config = project / "project.godot"
    preset = project / "export_presets.cfg"
    assert not preset.exists()
    preset.write_text(f'''[preset.0]
name="Linux"
platform="Linux"
runnable=true
export_filter="all_resources"
include_filter=""
exclude_filter=""
export_path=""
[preset.0.options]
custom_template/debug="{ROOT}/chosen-template"
custom_template/release="{ROOT}/chosen-template"
binary_format/architecture="x86_64"
binary_format/embed_pck=false
debug/export_console_wrapper=0
''')
    if mono:
        cs, = project.glob("*.csproj")
        original = cs.read_text()
    before = snapshot(project)
    save(base / "before.json", before)
    settings = config.read_text()
    (base / "before.txt").write_text(settings)
    for stage, engine in enumerate(("godot", "blazium", "godot"), 1):
        tool = engine + ("-mono" if mono else "")
        home = ROOT / ("home-" + tool)
        home.mkdir(exist_ok=True)
        folder = ROOT / tool
        editor = max((p for p in folder.rglob("*") if p.is_file() and
                      p.name.lower().startswith(("blazium", "godot"))), key=lambda p: p.stat().st_size)
        editor.chmod(0o755)
        template = ROOT / "chosen-template"
        template.unlink(missing_ok=True)
        template.symlink_to(folder / "debug")
        env = {k: os.environ[k] for k in ("PATH", "DISPLAY", "XAUTHORITY", "LIBGL_ALWAYS_SOFTWARE",
                                         "DOTNET_ROOT", "DOTNET_NOLOGO", "DOTNET_CLI_TELEMETRY_OPTOUT",
                                         "LANG") if k in os.environ}
        env.update(HOME=str(home), NUGET_PACKAGES=str(home / "packages"), NuGetAudit="false")
        out = base / f"{stage}-{engine}"
        out.mkdir()
        dest = ROOT / "export" / name / str(stage)
        dest.mkdir(parents=True)
        game = dest / "demo.x86_64"
        version = sp.check_output([editor, "--version"], env=env, text=True, timeout=20).strip()
        assert ("0.9.182" if engine == "blazium" else "4.8.stable") in version
        print(name, stage, editor.name, version)
        row = dict(name=name, stage=stage, version=version)
        if mono:
            packages = editor.parent / "GodotSharp/Tools/nupkgs"
            (home / ".nuget/NuGet").mkdir(parents=True, exist_ok=True)
            (home / ".nuget/NuGet/NuGet.Config").write_text(f'''<configuration><packageSources>
              <clear/><add key="engine" value="{packages}"/>
              <add key="nuget" value="https://api.nuget.org/v3/index.json"/>
              </packageSources></configuration>''')
            if adapted:
                sdk, = packages.glob("*.NET.Sdk.*.nupkg")
                package, number = sdk.name[:-6].split(".Sdk.")
                cs.write_text(original.replace("Godot.NET.Sdk/4.7.0", f"{package}.Sdk/{number}")
                              .replace("net8.0", "net10.0"))
                row["fixture_sdk"] = cs.read_text().splitlines()[0]
                before = snapshot(project)
            row["build"] = call(["dotnet", "build", cs, "--disable-build-servers"], out / "build.log", project, env)
        args = [editor, "--headless", "--path", project]
        row["opened"] = call([*args, "--import"], out / "import.log", project, env)
        row["export"] = call([*args, "--export-debug", "Linux", game], out / "export.log", project, env, 160)
        row["bytes"] = sum(p.stat().st_size for p in dest.rglob("*") if p.is_file())
        row["package"] = game.exists() and game.with_suffix(".pck").is_file() and game.stat().st_size > 1000000
        shot = out / "scene.png"
        launch = ["--rendering-method", "gl_compatibility", "--audio-driver", "Dummy",
                  "--max-fps", "30", "--quit-after", "180", "--resolution", "960x540", "--position", "40,40"]
        if row["package"] and row["export"] == 0:
            game.chmod(0o755)
            row["player"] = call([game, *launch], out / "player.log", dest, env, 30, shot)
        if not shot.exists():
            row["preview"] = call([editor, "--path", project, *launch], out / "preview.log", project, env, 30, shot)
        if shot.exists():
            with Image.open(shot) as im:
                row["image"] = [*im.size, len(im.getcolors(2000000) or [])]
        after = snapshot(project)
        save(out / "after.json", after)
        row["changed"] = [k for k in before if after.get(k) != before[k]]
        row["added"] = [k for k in after if k not in before]
        now = config.read_text()
        (out / "settings.txt").write_text(now)
        row["lost"] = sorted(keys(settings).keys() - keys(now).keys())
        row["settings_diff"] = list(difflib.unified_diff(settings.splitlines(), now.splitlines(), lineterm=""))
        if mono:
            (out / "project.txt").write_text(cs.read_text())
        row["messages"] = {log.stem: [line[:500] for line in log.read_text(errors="replace").splitlines()
                            if re.search(r"warning|error|exception|failed|incompatible", line, re.I)][:30]
                           for log in out.glob("*.log")}
        save(out / "result.json", row)
        results.append(row)
        print({k: v for k, v in row.items() if k not in ("settings_diff", "messages", "added", "changed")},
              len(row["changed"]), "changed", len(row["added"]), "added")
        settings, before = now, after
        save(OUT / "results.json", results)


def test():
    rows = []
    demos = DEMOS + ["mono/pong"]
    table = Image.new("RGB", (3 * 400, len(demos) * 252), "#141b27")
    draw = ImageDraw.Draw(table)
    for index, demo in enumerate(demos):
        try:
            check(demo, index == len(DEMOS), rows)
        except Exception:
            import traceback
            traceback.print_exc()
        for row in rows:
            x = (row["stage"] - 1) * 400
            y = [d.replace("/", "-") for d in DEMOS] + ["mono-pong-matched"]
            y = y.index(row["name"]) * 252
            source = "preview" if "preview" in row else "export"
            label = ("Godot", "Blazium", "Godot return")[row["stage"] - 1]
            draw.text((x+10, y+6), f'{row["name"]}  /  {label}  /  {source}', fill="white")
            for shot in OUT.glob(f'{row["name"]}/{row["stage"]}-*/scene.png'):
                with Image.open(shot) as im:
                    im.thumbnail((390, 220))
                    table.paste(im, (x + (400-im.width)//2, y+26))
        table.save(OUT / "comparison.png")
    assert len(rows) == len(demos) * 3
    for row in rows:
        if row["name"] != "mono-pong":
            assert row["opened"] == row["export"] == row.get("player") == 0 and row["image"][2] > 4, row


if __name__ == "__main__":
    {"fetch": fetch, "test": test}[sys.argv[1]]()
