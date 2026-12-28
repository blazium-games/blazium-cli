"""Starts the exported game against a receiver on this computer: python play.py <game> <new yes|no> <sessions yes|no> <driver>..."""
import gzip, http.server, json, os, re, shutil, subprocess, sys, threading
game, new, sessions, drivers = os.path.abspath(sys.argv[1]), sys.argv[2] == "yes", sys.argv[3] == "yes", sys.argv[4:]
got, bad = [], 0
class S(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        raw = self.rfile.read(int(self.headers["Content-Length"]))
        if raw[:2] == b"\x1f\x8b": raw = gzip.decompress(raw)
        body = json.loads(raw); got.append((self.path, body))
        count = len(body.get("events", body.get("windows", [])))
        out = json.dumps({"ok": True, "count": count, "inserted": count, "rejected": []}).encode()
        self.send_response(202); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(out))); self.end_headers(); self.wfile.write(out)
    def do_GET(self): got.append((self.path, {})); self.send_error(404)
    def log_message(self, *a): pass
threading.Thread(target=http.server.ThreadingHTTPServer(("127.0.0.1", 8099), S).serve_forever, daemon=True).start()
def check(ok, text):
    global bad
    bad += not ok; print("  PASS" if ok else "  FAIL", text, flush=True)
home = os.path.abspath("home")
def start(driver, case, seconds, kill=None):
    env = {**os.environ, "T_CASE": case, "T_SEC": str(seconds), "HOME": home, "APPDATA": home, "LOCALAPPDATA": home, "XDG_DATA_HOME": home}
    p = subprocess.Popen([game, "--rendering-driver", driver, "--resolution", "1152x648"], env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    try: out = p.communicate(timeout=kill or seconds + 60)[0]; ended = p.returncode
    except subprocess.TimeoutExpired: p.kill(); out = p.communicate()[0]; ended = "killed" if kill else "HUNG"
    out = out.decode("utf-8", "replace")
    print("  " + "\n  ".join([f"exit {ended}"] + [l for l in out.splitlines() if l.startswith("RES") or "ERROR" in l][:14]), flush=True)
    check(ended == ("killed" if kill else 0), "the game ended as planned")
def events(): return [{**e, "_agreed": body.get("sessions_agreed")} for path, body in got if path.endswith("/events") for e in body.get("events", [])]
def files(): return sorted(f for a, _, b in os.walk(home) for f in b if f.endswith((".json", ".jsonl")))
def value(e, key): return e.get(key, (e.get("properties") or {}).get(key))
def versions(): return sorted(set(re.findall(r'"gpu_driver": "([^"]*)"', json.dumps([b for p, b in got if p.endswith("/metrics")]))))
def measured(): return set(re.findall(r'"session_id": "([^"]+)"', json.dumps([b for p, b in got if p.endswith("/metrics")])))
def fresh(): shutil.rmtree(home, ignore_errors=True); os.makedirs(home); got.clear()
def of(case):
    everything = events(); mine = {e.get("session_id") for e in everything if str(value(e, "mark")).startswith(case + "-")}
    print("  all events:", [(e.get("event"), str(e.get("session_id"))[:6], value(e, "seconds"), value(e, "ending"), e["_agreed"]) for e in everything])
    check(len(mine) == 1 and None not in mine, f"both marks belong to one session: {mine}")
    return [e for e in everything if e.get("session_id") in mine]
for driver in drivers:
    for case in ("quiet", "no"):
        print(f"{driver}, {case}"); fresh(); start(driver, case, 45); start(driver, "quiet", 15)
        check(not got, f"nothing arrived, also after a second start: {[(p, str(b)[:200]) for p, b in got]}")
        check("events.jsonl" not in files(), f"no event waits on the disk: {files()}")
    for case in ("yes", "code", "usage_no"):
        print(f"{driver}, {case}"); fresh(); start(driver, case, 140); start(driver, "quiet", 20)
        check(any(p.endswith("/metrics") for p, _ in got), "performance data arrived")
        check(bool(versions()) == (new and case != "code"), f"driver version: {versions()}")
        both = {e.get("session_id") for e in events() if e.get("session_id")}; print("  sessions of performance data:", sorted(measured()), "of events:", sorted(both))
        if case == "yes": check(bool(measured() & {e.get("session_id") for e in events() if str(value(e, "mark")).startswith("yes-")}), "performance data names the play session of the events")
        if case == "code": check(bool(measured()) and not measured() & both, "performance data has a number of its own after an answer from the game's own window")
        if case == "usage_no":
            check(not events(), f"no usage event arrived: {[e.get('event') for e in events()]}"); continue
        ids = [e["event_id"] for e in events() if e.get("event_id")]; check(len(ids) == len(set(ids)), "no event arrived twice")
        marks = [value(e, "mark") for e in events() if e.get("event", "").startswith("mark_")]
        check(sorted(m for m in marks if not m.startswith("quiet")) == [f"{case}-1", f"{case}-2"], f"both marks from after the yes once, none from before it: {marks}")
        run = of(case); names = [e["event"] for e in run]
        for n in ("session_start", "boot_ok", "session_end"): check(names.count(n) == 1, f"{n} once: {names}")
        if sessions:
            alive = names.count("session_alive")
            check(1 <= alive <= 2 if case == "yes" else alive == 0, f"signs of life: {alive}")
            check(all(e["_agreed"] is True for e in run) if case == "yes" else not any(e["_agreed"] for e in events()), "the mark sessions_agreed")
            if case == "yes": check([value(e, "ending") for e in run if e["event"] == "session_end"] == ["clean"], "ending: clean")
    print(f"{driver}, killed"); fresh(); start(driver, "killed", 140, kill=80); start(driver, "quiet", 40)
    run = of("killed"); names = [e["event"] for e in run]
    for n in ("session_start", "session_end"): check(names.count(n) == 1, f"{n} once after a kill and a new start: {names}")
    if sessions: check([value(e, "ending") for e in run if e["event"] == "session_end"] == ["recovered"], "ending: recovered")
print("exported consent test:", "ok" if not bad else f"{bad} failures"); sys.exit(bool(bad))
