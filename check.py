"""Check whether releasing detached test fixtures changes Windows suite teardown."""
from collections import Counter
import ctypes
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess as sp
import sys
import zipfile

PIN = "8a7a8a8493d78d4d956b758bb1c0861b43259809"
SHA = "d7b3b9b6bac41890645bcafd3876ff51d8a79ee8b43b8ff92c30ce5132e9bd71"
PROJ = Path("project")
OUT = Path("results")
FILES = [
    ("test_023_export_options.gd", "func test_025_annotation_signals()", "inst"),
    ("test_033_object_return.gd", "func test_034_class_helper_return()", "node"),
]
MODES = ["original", "annotation", "object", "both"]


def fetch():
    assert sp.check_output(["git","-C","project","rev-parse","HEAD"],text=True).strip() == PIN
    name = "BlaziumEditor_v0.9.182_windows.64bit.zip"
    sp.run(["gh","release","download","v0.9.182","-R","blazium-games/blazium","-p",name],check=True)
    with open(name,"rb") as f:
        assert hashlib.file_digest(f,"sha256").hexdigest() == SHA
    with zipfile.ZipFile(name) as z:
        z.extractall("editor")
    print("VERIFIED",name,SHA,PIN)


def variant(src, i, mode):
    name, anchor, var = FILES[i]
    if not (MODES.index(mode) & (1 << i)):
        return src
    assert src.count(anchor) == 1 and "\n\n"+anchor in src
    return src.replace("\n\n"+anchor, "\n\t"+var+".free()\n\n"+anchor)


def classify(log, rc):
    clean = re.sub(r"\x1b\[[0-9;]*m","",log)
    assert "Tests Run: 46" in clean and "Passing Asserts: 133" in clean
    assert "Failing Asserts: None!" in clean and "SCRIPT ERROR:" not in clean
    tail = clean.split("AUTOWORK TEST SUMMARY")[-1]
    def number(pattern):
        result = re.search(pattern,tail)
        return int(result[1]) if result else None
    return {
        "exit":rc, "crash":rc!=0 or "CrashHandlerException" in tail or "Backtrace:" in tail,
        "pending":clean.count("[PENDING]"), "orphans":number(r"Orphaned Objects:\s*(\d+)"),
        "notree":tail.count("!data.tree"), "depth":tail.count("data.depth < 0"),
        "objects":number(r"(\d+) ObjectDB instances"), "resources":number(r"(\d+) resources still in use"),
        "retained":re.findall(r"Resource still in use: res://(\S+)",tail),
    }


def run():
    ctypes.windll.kernel32.SetErrorMode(3)
    OUT.mkdir()
    exe=max((x for x in Path("editor").rglob("*.exe") if "console" not in x.name.lower()),
            key=lambda f:f.stat().st_size).resolve()
    env={k:v for k,v in os.environ.items() if not re.search("TOKEN|SECRET|PASSWORD|GITHUB|ACTIONS_",k,re.I)}
    for k in ["HOME","APPDATA","LOCALAPPDATA"]:
        p=Path("test-home",k).resolve()
        p.mkdir(parents=True)
        env[k]=str(p)
    originals=[(PROJ/"tests"/f[0]).read_text(encoding="utf8") for f in FILES]
    counts=Counter()
    # Alternate the order of the stock and paired cases. Each single change
    # is checked every other round, rotating the four configurations.
    trials=[]
    for i in range(40):
        modes=MODES[i//2%4:]+MODES[:i//2%4] if i%2==0 else ["both","original"]
        for mode in modes:
            trials.append((i,mode,False))
    for mode in MODES:
        trials.append((40,mode,True))
    for i,mode,verbose in trials:
        for j,(filename,_,_) in enumerate(FILES):
            (PROJ/"tests"/filename).write_text(variant(originals[j],j,mode),encoding="utf8")
        cmd=[exe,"--headless","--path",".","-s","run_tests.gd"]
        if verbose: cmd.insert(2,"--verbose")
        name=f"{mode}-{i:02d}"
        result=sp.run(cmd,cwd=PROJ,env=env,timeout=60,stdout=sp.PIPE,stderr=sp.STDOUT,
                      encoding="utf8",errors="replace")
        (OUT/(name+".log")).write_text(result.stdout,encoding="utf8")
        row=classify(result.stdout,result.returncode)
        row.update(mode=mode,round=i,verbose=verbose)
        print(name,json.dumps(row))
        with (OUT/"rows.jsonl").open("a",encoding="utf8") as f:
            print(json.dumps(row),file=f)
        counts[(mode, row["crash"])]+=1
    print(counts)
    if any(failed for mode,failed in counts if mode=="both"):
        raise SystemExit("Crash still occurs after both releases")


if __name__=="__main__":
    if not __debug__ or sys.platform!="win32":raise RuntimeError("Use Windows without optimization")
    {"fetch":fetch,"test":run}[sys.argv[1]]()
