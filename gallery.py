"""Check Linux Control Gallery imports, previews and debug exports."""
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
DEMO = "gui/control_gallery"
PINS = {
    "4.8": (52299726826, "78270fae0e04a0d98b13553fc7ea133164bf33eb", [
        (18052008178, "linux-editor", "4e271059f55214729fd829fad60e765a35c29d633f1e1c330b828fdb4215a5b7"),
        (18053010557, "linux-template-mono-debug", "ebbfdc34f969df69d985ab94544eac977fbfbdf3933a2d2eeba57954c18409de"),
    ]),
    "dev": (52293478150, "5fd03a90733d582823b2f55edb4970a5e90accdf", [
        (18049632422, "linux-editor", "3d7bd7147c9d2d46e126742e84705dd2e5f24909abc1cecd04310614711b45ee"),
        (18049422173, "linux-template-mono-debug", "c0dab9d5682267eb23a20456f779d2e5f5dc4f8f62a455b0a81fc3745a9d99c7"),
    ]),
}
GODOT = {
    "Godot_v4.8-stable_linux.x86_64.zip": "df6cc1aa1dab73ae61bfe9607a4cbcd8e9d8312f1c2792bc7234c2c3bb3b8893",
    "Godot_v4.8-stable_export_templates.tpz": "b8469c093e25fab3b78c8e3e12474cd962550116ba363eac7bb83adc9c730c78",
}
API = "repos/blazium-games/blazium/actions/"


def digest(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def fetch():
    OUT.mkdir()
    manifest = {}
    for branch, (run, sha, pins) in PINS.items():
        folder = ROOT / branch
        folder.mkdir()
        listing = json.loads(sp.check_output(["gh", "api", API + f"runs/{run}/artifacts?per_page=100"]))
        for ident, name, expected in pins:
            record, = [a for a in listing["artifacts"] if a["id"] == ident]
            assert record["name"] == name and not record["expired"]
            assert record["workflow_run"]["head_sha"] == sha and record["digest"] == "sha256:" + expected
            archive = folder / (name + ".zip")
            with archive.open("wb") as f:
                sp.run(["gh", "api", API + f"artifacts/{ident}/zip"], stdout=f, check=True)
            assert archive.stat().st_size == record["size_in_bytes"] and digest(archive) == expected
            with zipfile.ZipFile(archive) as z:
                role = "editor" if name == "linux-editor" else "template_debug"
                item, = [n for n in z.namelist() if Path(n).name.startswith(f"blazium.linuxbsd.{role}.")
                         and "x86_64" in n and not n.endswith((".pdb", ".debug", ".so", ".sym"))]
                exe = folder / ("editor" if role == "editor" else "debug")
                with z.open(item) as src, exe.open("wb") as dst:
                    shutil.copyfileobj(src, dst)
                exe.chmod(0o755)
            manifest[branch+"/"+name] = dict(id=ident, source=sha, run=run, archive=expected, member=item, binary=digest(exe))
            print("Verified", branch, name, item, expected)
            archive.unlink()
    folder = ROOT / "godot"
    folder.mkdir()
    for name, sha in GODOT.items():
        url = "https://github.com/godotengine/godot/releases/download/4.8-stable/" + name
        sp.run(["curl", "-fsSL", "--retry", "4", "-o", name, url], check=True)
        assert digest(Path(name)) == sha
        with zipfile.ZipFile(name) as z:
            editor = name.endswith(".zip")
            item, = [n for n in z.namelist() if Path(n).name == (name[:-4] if editor else "linux_debug.x86_64")]
            exe = folder / ("editor" if editor else "debug")
            with z.open(item) as src, exe.open("wb") as dst:
                shutil.copyfileobj(src, dst)
            exe.chmod(0o755)
        manifest[name] = dict(archive=sha, member=item, binary=digest(exe))
        print("Verified", name, sha)
        Path(name).unlink()
    sp.run(["git", "clone", "--filter=blob:none", "--no-checkout",
            "https://github.com/godotengine/godot-demo-projects.git", "official"], check=True)
    git = ["git", "-C", "official"]
    sp.run(git + ["sparse-checkout", "set", DEMO], check=True)
    sp.run(git + ["checkout", "--detach", REF], check=True)
    assert sp.check_output(git + ["rev-parse", "HEAD"], text=True).strip() == REF
    scene = (ROOT/"official"/DEMO/"control_gallery.tscn").read_text()
    assert 'type="GraphFrame"' in scene and 'type="GraphEdit"' in scene and "minimap_size" in scene
    license = Path("official/LICENSE.md")
    assert "permission is hereby granted" in license.read_text().lower()
    shutil.copy(license, OUT/"LICENSE.md")
    manifest[DEMO] = REF
    save(OUT/"pins.json", manifest)


def snapshot(project):
    return {str(p.relative_to(project)): digest(p) for p in sorted(project.rglob("*"))
            if p.is_file() and p.relative_to(project).parts[0] not in (".godot", ".blazium", ".mono", "obj", "bin")}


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


def check(branch, results):
    project = ROOT / ("gallery-" + branch)
    shutil.copytree(ROOT / "official" / DEMO, project)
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
    prior = snapshot(project)
    settings = digest(config)
    for stage, key in enumerate(("godot", branch, "godot"), 1):
        folder = ROOT / key
        name = f"{branch}-{stage}-{key}"
        out = OUT / name
        out.mkdir()
        home = ROOT / ("home-" + key + "-" + branch)
        home.mkdir(exist_ok=True)
        env = {k: os.environ[k] for k in ("PATH", "DISPLAY", "XAUTHORITY", "LIBGL_ALWAYS_SOFTWARE", "LANG") if k in os.environ}
        env["HOME"] = str(home)
        editor = folder / "editor"
        template = ROOT / "chosen-template"
        template.unlink(missing_ok=True)
        template.symlink_to(folder / "debug")
        dest = ROOT / ("player-" + name)
        dest.mkdir()
        game = dest / "demo.x86_64"
        version = sp.check_output([editor, "--version"], env=env, text=True, timeout=20).strip()
        row = dict(name=name, version=version)
        args = [editor, "--path", project]
        launch = ["--rendering-method", "gl_compatibility", "--audio-driver", "Dummy",
                  "--max-fps", "30", "--quit-after", "180", "--resolution", "960x540", "--position", "40,40"]
        print(name, version)
        row["import"] = call([*args, "--headless", "--import"], out/"import.log", project, env)
        row["preview"] = call([*args, *launch], out/"preview.log", project, env, 50, out/"preview.png")
        row["export"] = call([*args, "--headless", "--export-debug", "Linux", game], out/"export.log", project, env)
        if game.is_file() and game.with_suffix(".pck").is_file():
            game.chmod(0o755)
            row["player"] = call([game, *launch], out/"player.log", dest, env, 50, out/"player.png")
            row["game_bytes"] = game.stat().st_size
            row["pack_bytes"] = game.with_suffix(".pck").stat().st_size
        after = snapshot(project)
        row["changes"] = sorted(k for k in set(prior)|set(after) if prior.get(k) != after.get(k))
        row["settings_unchanged"] = settings == digest(config)
        prior = after
        for role in ("preview", "player"):
            file = out/(role+".png")
            if file.exists():
                with Image.open(file) as im:
                    row[role+"_size"] = list(im.size)
                    row[role+"_colors"] = len(im.getcolors(2000000) or [])
                    row[role+"_sha256"] = digest(file)
        row["messages"] = [line[:300] for p in sorted(out.glob("*.log"))
                           for line in p.read_text(errors="replace").splitlines()
                           if re.search(r"warning|error|signal 11|crashed|exception",line,re.I)][:15]
        results.append(row)
        save(OUT/"results.json", results)
        print(row)


def test():
    rows = []
    for branch in PINS:
        try:
            check(branch, rows)
        except Exception:
            import traceback
            traceback.print_exc()
    table = Image.new("RGB",(1200,1000),"#151723")
    draw = ImageDraw.Draw(table)
    for i,row in enumerate(rows):
        x = i % 3 * 400
        for j,role in enumerate(("preview","player")):
            y = (i//3 * 2 + j)*250
            draw.text((x+8,y+6),row["name"]+" / "+role,fill="white")
            file=OUT/row["name"]/(role+".png")
            if file.exists():
                with Image.open(file) as im:
                    im.thumbnail((392,220))
                    table.paste(im,(x+4,y+26))
    table.save(OUT/"comparison.png")
    assert len(rows)==6
    for i,row in enumerate(rows):
        assert row["settings_unchanged"] and all(row.get(k)==0 for k in ("import","preview","export","player")), row
        assert all(row.get(k+"_colors",0)>100 for k in ("preview","player")),row
        if i % 3 == 2:
            for role in ("preview","player"):
                assert rows[i-2][role+"_sha256"]==row[role+"_sha256"],role


if __name__=="__main__":
    {"fetch":fetch,"test":test}[sys.argv[1]]()
