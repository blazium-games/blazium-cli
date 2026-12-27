import json, os, sys
name = sys.argv[1]; lines = name != "release-nosymbols"; path = f"out/{name}.jsonl"
rows = [json.loads(l) for l in open(path)] if os.path.exists(path) else []
raw = "\n".join(r["body"] for r in rows)
errs = [e for r in rows if r["path"].endswith("/errors") for e in json.loads(r["body"])["errors"]]
if name == "noconsent":
    assert not errs, errs; print(name, "nothing sent"); sys.exit()
print("====", name)
for e in errs: print(e["type"], f'{e["file"]}:{e["line"]}', e["function"], "|", " <- ".join(f'{s["file"]}:{s["line"]} {s["function"]}' for s in e["stack"]))
bad = [w for w in ("marigold", "/home/", "runner", "hunter2") if w in raw]
got = {(e["file"], e["line"]) for e in errs}
want = {("res://enemy.luau", 6), ("res://enemy.luau", 12), ("res://enemy.luau", 18)}
if lines: want |= {("res://Player.cs", 10), ("res://Player.cs", 17), ("res://lib/Rules.cs", 7), ("res://Player.cs", 28)}
else: want |= {("res://Player.cs", 0)}
if name == "release": want = (want - {("res://Player.cs", 28)}) | {("res://Player.cs", 27)}  # Optimized code: one line off.
bad += [f["function"] for e in errs for f in e["stack"] if "GodotInternal" in f["function"]]
print("missing", want - got, "more", got - want, "private words", bad)
sys.exit(bool(want - got or bad))
