"""Exercise pinned public projects using the published standard editors."""
import concurrent.futures
import hashlib
import io
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import time
import urllib.request
import zipfile

PROJECTS = json.loads(Path(__file__).with_name("projects.json").read_text())
EDITOR = set("anticheat assettags coldstorage json multiuser_editor navimesh_export "
             "obfuscation semanticsearch trenchbroom warcry justaacp".split())
SKIP = {"town_sdk": "withdrawn", "dddbrowser": "withdrawn",
        "games_enet_webrtc": "unshipped", "xbox": "unshipped"}
WINDOWS_ONLY = {"inter_dvd", "livewallpaper", "screensaver"}
WINDOWS = os.name == "nt"
OS = "Windows" if WINDOWS else "Linux"
RESULTS = Path("results")


def version():
    value = os.environ["EDITOR_VERSION"].removeprefix("module-matrix-1223/")
    if not re.fullmatch(r"\d+\.\d+\.\d+", value):
        raise ValueError("Expected a public release number")
    return value


def fetch_project(name):
    sha = PROJECTS[name]
    if not re.fullmatch("[a-z0-9_]+", name) or not re.fullmatch("[a-f0-9]{40}", sha):
        raise ValueError(name)
    repo = name + "_module_tests"
    url = f"https://codeload.github.com/blazium-games/{repo}/zip/{sha}"
    for attempt in range(3):
        try:
            with urllib.request.urlopen(url, timeout=60) as response:
                archive = io.BytesIO(response.read())
            break
        except OSError:
            if attempt == 2:
                raise
            time.sleep(3)
    with zipfile.ZipFile(archive) as z:
        z.extractall("projects")
    Path("projects", f"{repo}-{sha}").rename(Path("projects", name))


def fetch():
    release = version()
    platform = "windows.64bit" if WINDOWS else "linux.x86_64"
    name = f"BlaziumEditor_v{release}_{platform}.zip"
    repo = "blazium-games/blazium"
    info = json.loads(subprocess.check_output(["gh", "api", f"repos/{repo}/releases/tags/v{release}"]))
    asset = next(a for a in info["assets"] if a["name"] == name)
    subprocess.run(["gh", "release", "download", f"v{release}", "-R", repo, "-p", name], check=True)
    with open(name, "rb") as f:
        digest = "sha256:" + hashlib.file_digest(f, "sha256").hexdigest()
    if digest != asset["digest"]:
        raise ValueError("Editor checksum mismatch")
    print(name, digest)
    with zipfile.ZipFile(name) as z:
        z.extractall("editor")
    # JustAACP exercises the public command line client using its local mock agent.
    cli = "blazium-cli-windows-x86_64.exe" if WINDOWS else "blazium-cli-linux-x86_64"
    sha = ("76129b0416bd89924aa17841a1f65642dc2b47d1e21993779a349049c4ff0481" if WINDOWS
           else "4ecaa8f68af4e7ce067639a7d4e77d3a76f3420e6a4457c093032cf8b14856a0")
    dest = Path("editor", cli)
    subprocess.run(["gh", "release", "download", "v0.1.58", "-R", "blazium-games/blazium-cli",
                    "-p", cli, "-O", str(dest)], check=True)
    with dest.open("rb") as f:
        if hashlib.file_digest(f, "sha256").hexdigest() != sha:
            raise ValueError("CLI checksum mismatch")
    dest.chmod(0o755)
    with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:
        list(pool.map(fetch_project, ["luau"]))
    RESULTS.mkdir()
    (RESULTS / "editor.json").write_text(json.dumps([release, OS, digest]))


def classify(name, code, output):
    if code is None:
        return "timeout"
    if code < 0 or code > 255 or re.search(r"handle_crash|CrashHandlerException|Backtrace:", output):
        return "crash"
    failures = re.search(r"Failing Asserts:\s*(\d+|None!)", output)
    tests = re.search(r"Tests Run:\s*(\d+)", output)
    if failures and failures[1] not in ("0", "None!"):
        return f"fail ({failures[1]})"
    if code or "SCRIPT ERROR:" in output:
        return "error"
    if failures and tests and int(tests[1]):
        return "pass"
    if name in ("analytics", "crash_reporter") and f"All {name}_module_test checks passed." in output:
        return "pass"
    return "no summary"


def run(name, editor, verbose=False):
    cmd = [str(editor), "--headless"]
    if verbose: cmd.append("--verbose")
    if name in EDITOR:
        cmd.append("--editor")
    cmd.extend(["--path", ".", "-s", "run_tests.gd"])
    env = {k: v for k, v in os.environ.items()
           if not re.search("TOKEN|SECRET|PASSWORD|GITHUB|ACTIONS_", k, re.I)}
    if name == "justaacp":
        env["BLAZIUM_CLI_BIN"] = str(next(Path("editor").glob("blazium-cli-*")).resolve())
        env["BLAZIUM_PYTHON"] = sys.executable
    if name == "crash_reporter":
        env["BLAZIUM_TEST_LOCAL_DUMP"] = "1"
    home = Path("home", name).resolve()
    for key in ("HOME", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"):
        (home / key).mkdir(parents=True, exist_ok=True)
        env[key] = str(home / key)
    log = RESULTS / (name + ".log")
    if name == "tiled_importer":
        # The map fixtures refer to generated scenes missing in clean checkouts.
        with (RESULTS / "tiled_import.log").open("wb") as f:
            result = subprocess.run([str(editor), "--headless", "--import", "--path", "."],
                                    cwd=Path("projects", name), env=env, stdout=f,
                                    stderr=subprocess.STDOUT, timeout=120)
            if result.returncode:
                print("ROW tiled_importer import failed", flush=True)
                return "import failed"
    with log.open("wb") as f:
        proc = subprocess.Popen(cmd, cwd=Path("projects", name), env=env, stdout=f,
                                stderr=subprocess.STDOUT, start_new_session=not WINDOWS)
        try:
            code = proc.wait(timeout=60)
        except subprocess.TimeoutExpired:
            if WINDOWS:
                subprocess.run(["taskkill", "/F", "/T", "/PID", str(proc.pid)])
            else:
                os.killpg(proc.pid, signal.SIGKILL)
            proc.wait(timeout=10)
            code = None
    output = re.sub(r"\x1b\[[0-9;]*m", "", log.read_text(encoding="utf8", errors="replace"))
    state = classify(name, code, output)
    print(f"ROW {name} {state} exit={code}", flush=True)
    if state != "pass":
        lines = [line for line in output.splitlines()
                 if re.search(r"FAIL|ERROR|Tests Run:|Failing Asserts:|crash", line, re.I)]
        for line in (lines[:12] or output.splitlines()[-6:]):
            print("   |", line[:300])
    for line in output.splitlines():
        if "New orphan " in line:
            print(line)
    if name == "justamcp":
        calls = [line for line in output.splitlines() if "Catalog test (" in line]
        if calls:
            print("Last catalog call", calls[-1][:200])
    return state


def test():
    editor = max((p for p in Path("editor").rglob("*") if p.is_file()
                  and p.name.lower().startswith("blaziumeditor")), key=lambda p: p.stat().st_size).resolve()
    editor.chmod(0o755)
    import collections
    counts=collections.Counter()
    f=Path("projects/luau/run_tests.gd")
    original=f.read_text()
    assert original.count("quit(autowork.get_fail_count())")==2
    for i in range(16):
        modes=["stock","single","delayed","free"]
        for mode in modes[i%4:]+modes[:i%4]:
            script=original
            if mode!="stock":
                script=script.replace("quit(autowork.get_fail_count())","_finish(autowork)")
                script+="""
var exiting := false
func _finish(runner):
    if exiting:
        return
    exiting = true
    var fails: int = runner.get_fail_count()
    print("Finishing test run")
"""
                if mode=="free":script+="    runner.queue_free()\n"
                if mode in ["delayed","free"]:script+="    await create_timer(0.35).timeout\n"
                script+="    quit(fails)\n"
            if mode != "stock":
                script=script.replace("\n        ","\n\t\t").replace("\n    ","\n\t")
            f.write_text(script)
            print("TRIAL",i,mode,flush=True)
            result=run("luau",editor)
            counts[mode+" "+result]+=1
            log=RESULTS / "luau.log"
            text=log.read_text(errors="replace")
            log.rename(RESULTS / f"{mode}-{i}.log")
            assert result in ["pass","crash"] and "Passing Asserts: 133" in text and "Failing Asserts: None!" in text,text[-1250:]
    (RESULTS / "rows.json").write_text(json.dumps(counts))
    print(counts)
    if any("crash" in key for key in counts):raise SystemExit("Crash reproduced. See rows.json.")


def compare():
    data = {}
    for path in Path("collected").glob("*/rows.json"):
        release, platform, digest = json.loads(path.with_name("editor.json").read_text())
        print(release, platform, digest)
        data[release, platform] = json.loads(path.read_text())
    keys = [(v, p) for v in ("0.9.83", version()) for p in ("Linux", "Windows")]
    lines = ["| Project | " + " | ".join(" ".join(key) for key in keys) + " |", "|---|" + "---|" * len(keys)]
    failed = False
    for name, sha in PROJECTS.items():
        cells = [data.get(key, {}).get(name, "missing") for key in keys]
        expected = SKIP.get(name, "pass")
        failed |= cells[-2:] != ["Windows only" if name in WINDOWS_ONLY else expected, expected]
        link = f"https://github.com/blazium-games/{name}_module_tests/tree/{sha}"
        lines.append(f"| [{name}]({link}) | " + " | ".join(cells) + " |")
    counts = []
    for key in keys:
        statuses = data.get(key, {}).values()
        total = sum(v not in ("Windows only", "withdrawn", "unshipped") for v in statuses)
        counts.append(f"{sum(v == 'pass' for v in statuses)}/{total}" if total else "missing")
    lines.append("| **Passed** | " + " | ".join(counts) + " |")
    summary = "\n".join(lines) + "\n"
    print(summary)
    Path(os.environ["GITHUB_STEP_SUMMARY"]).write_text(summary, encoding="utf8")
    if failed or not all(key in data for key in keys):
        sys.exit("Target failures or incomplete comparison. See job artifacts for logs.")


if __name__ == "__main__":
    {"fetch": fetch, "test": test, "compare": compare}[sys.argv[1]]()
