"""window.py EDITOR ADDONS FOLDER_OF_check_dotnet_export.py: presses Export PCK/ZIP in the export window, with a broken and a good C# project."""
import sys, shutil, subprocess, tempfile
from pathlib import Path
sys.path.insert(0, sys.argv[3])
import check_dotnet_export as c
ed = Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory() as t:
    t = Path(t); c.write_project(t, ed.parent / "GodotSharp/Tools/nupkgs"); shutil.copytree(sys.argv[2], t / "addons")
    with open(t / "project.godot", "a") as f: f.write('\n[editor_plugins]\n\nenabled=PackedStringArray("res://addons/w/plugin.cfg")\n')
    for code in ("ThisDoesNotExist()", 'GD.Print("Ready")'):
        (t / "Main.cs").write_text(c.CODE % code)
        subprocess.run([ed, "--headless", "--path", t, "--import"], capture_output=True, timeout=300)
        r = subprocess.run(["xvfb-run", "-a", ed, "--editor", "--path", t, "--rendering-driver", "opengl3"], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, encoding="utf8", errors="replace", timeout=300)
        print("==== window,", code, r.returncode); print("\n".join(l for l in r.stdout.splitlines() if "WINDOW" in l or "SCRIPT ERROR" in l or "Failed to build" in l)[:3000], flush=True)
