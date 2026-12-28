"""Compare lifecycle delivery with repeated synthetic notifications on Windows."""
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
LIFECYCLE = "test_019_node_lifecycle.gd"
MODES = ["original", "once", "lifecycle", "combined"]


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
    if mode == "original":
        return src
    if i == len(FILES):
        start = src.index("\tadd_child_autofree(node)")
        end = src.index('\tif "enter_tree_called"')
        if mode == "once":
            line = "\t\tnode.notification(NOTIFICATION_ENTER_TREE)\n"
            assert src.count(line) == 1
            return src.replace(line, "")
        assert mode in ("lifecycle", "combined")
        return src[:start] + """\tvar count_before := get_tree().get_node_count()
\tadd_child_autofree(node)
\tassert_true(node.is_inside_tree() and node.is_node_ready(), "The fixture should enter the tree and become ready")

\t# add_child_autofree delivers enter and ready. Only simulate process ticks.
\tfor _i in 3:
\t\tnode.notification(NOTIFICATION_PROCESS)
\tassert_eq(get_tree().get_node_count(), count_before + 1, "The fixture should enter the tree exactly once")

""" + src[end:]
    name, anchor, var = FILES[i]
    if mode != "combined":
        return src
    assert src.count(anchor) == 1 and "\n\n"+anchor in src
    return src.replace("\n\n"+anchor, "\n\t"+var+".free()\n\n"+anchor)


def classify(log, rc):
    clean = re.sub(r"\x1b\[[0-9;]*m","",log)
    assert "Tests Run: 46" in clean and clean.count("[PENDING]") == 7
    assert "Failing Asserts: None!" in clean and "SCRIPT ERROR:" not in clean
    tail = clean.split("AUTOWORK TEST SUMMARY")[-1]
    def number(pattern):
        result = re.search(pattern,tail)
        return int(result[1]) if result else None
    return {
        "exit":rc, "crash":rc!=0 or "CrashHandlerException" in tail or "Backtrace:" in tail,
        "passes":number(r"Passing Asserts:\s*(\d+)"), "order":tail.count("Node::is_greater_than"),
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
    files=[f[0] for f in FILES]+[LIFECYCLE]
    originals=[(PROJ/"tests"/f).read_text(encoding="utf8") for f in files]
    counts=Counter()
    # Rotate every group, adding extra replays of the intended patch.
    trials=[]
    for i in range(40):
        cases=MODES if i%2==0 else ["original","lifecycle","combined"]
        k=(i//2)%len(cases)
        modes=cases[k:]+cases[:k]
        for mode in modes:
            trials.append((i,mode,False))
        trials.append((i+41, "combined", False))
    for mode in MODES:
        trials.append((40,mode,True))
    for i,mode,verbose in trials:
        for j,filename in enumerate(files):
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
        assert row["passes"] == (135 if mode in ("lifecycle","combined") else 133)
        counts[(mode, row["crash"] or row["order"] > 0)]+=1
    print(counts)
    if any(failed for mode,failed in counts if mode in ("combined","lifecycle")):
        raise SystemExit("Crash or node ordering error with real lifecycle delivery")


if __name__=="__main__":
    if not __debug__ or sys.platform!="win32":raise RuntimeError("Use Windows without optimization")
    {"fetch":fetch,"test":run}[sys.argv[1]]()
