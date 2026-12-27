import http.server, json, os, re, subprocess, sys, threading, time
API = int(sys.argv[1])
P = "app.blazium.exitcheck"
DIR = f"/data/data/{P}/files/crashes"
got, fails, server = [], [], None

class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        meta = re.search(rb'name="metadata"\r\n.*?\r\n\r\n(.*?)\r\n--', body, re.S)
        log = re.search(rb'name="log"; filename=.*?\r\n\r\n(.*?)\r\n--', body, re.S)
        got.append((json.loads(meta.group(1)), log.group(1).decode() if log else ""))
        self.send_response(200); self.send_header("Content-Length", "2"); self.end_headers(); self.wfile.write(b"{}")
    def log_message(self, *a): pass

def serve(on):
    global server
    if on and not server:
        server = http.server.ThreadingHTTPServer(("0.0.0.0", 8853), H); threading.Thread(target=server.serve_forever, daemon=True).start()
    if not on and server:
        server.shutdown(); server.server_close(); server = None

def adb(*a, t=60):
    try: return subprocess.run(["adb", *a], capture_output=True, text=True, timeout=t, errors="replace").stdout
    except subprocess.TimeoutExpired: return "TIMEOUT"
def sh(c, t=60): return adb("shell", c, t=t).strip()
def alive(): return bool(sh(f"pidof {P}"))
def files(): return sh(f"ls {DIR} 2>/dev/null").split()
def reports(): return [f for f in files() if f.startswith("exit-")]
def check(ok, what):
    print(("PASS " if ok else "FAIL ") + what, flush=True)
    if not ok: fails.append(what)
def log(): return [l[l.index("T853"):] for l in adb("logcat", "-d").splitlines() if "T853" in l]
def start(do, consent="", wait="T853 end", limit=60):
    sh(f"am force-stop {P}") if alive() else None
    adb("logcat", "-c"); sh(f"setprop debug.t853.do {do}"); sh(f"setprop debug.t853.consent '{consent}'")
    sh(f"monkey -p {P} -c android.intent.category.LAUNCHER 1")
    for _ in range(limit):
        if any(wait in l for l in log()): break
        time.sleep(1)
    else: print("   no line", wait, log()[-5:]); adb_log = adb("logcat", "-d"); open(f"shots/nolog-{len(os.listdir('shots'))}.txt", "w").write(adb_log)
def gone(limit=40):
    for _ in range(limit):
        if not alive(): time.sleep(3); return True  # Android writes the trace after the end.
        time.sleep(1)
    return False
def new():
    out = got[:]; got.clear(); return out
def show(r):
    print("   ", json.dumps({k: v for k, v in r[0].items()})[:900]); print("   | " + "\n   | ".join(r[1].splitlines()[:14]), flush=True)
def idle(): start("idle"); time.sleep(3); return new()
def install(apk): adb("uninstall", P); print(adb("install", "-r", apk, t=180).strip())

os.makedirs("shots", exist_ok=True); serve(True); NEW = API >= 30
print("== not asked yet: nothing is written, read or sent"); install("out/on.apk")
start("native", wait="T853 now"); check(gone(), "the game crashed"); check(files() == [], f"no file without an answer {files()}")
check(idle() == [], "nothing sent without an answer"); check(files() == [], "no file at the next start either")

print("== native crash"); start("native", "yes", "T853 now"); check(gone(), "the game crashed")
run = sh(f"cat {DIR}/android_run.json"); print("    run file:", re.sub(r"\s+", " ", run)[:700])
check(("android_run.json" in files()) == NEW, "the run file exists only from Android 11"); check("player@example.com" not in run, "no address in the run file")
r = idle(); check(len(r) == (1 if NEW else 0), f"{len(r)} report"); [show(x) for x in r]
if r:
    m = r[0][0]; d = m["metadata"]
    check(d["kind"] == "crash" and d["exit_reason"] == "native_crash", "kind and reason")
    check(m["build_id"] == "b1" and m["has_dump"] is False and d["context"].get("scene") == "Level2", "build and scene of the run")
    check(any("Opened the door" in b["message"] for b in d["context"]["breadcrumbs"]) and d["context"]["tags"] == {"level": "2"}, "actions and tags")
    check(("SIGSEGV" in r[0][1] and "(crashed)" in r[0][1] and "libgodot_android.so" in r[0][1]) == (API >= 31), "call stack from Android 12")
    check(d["message"].startswith("SIGSEGV in ") == (API >= 31), "title: " + d["message"])
    check(not re.search("/data/|exitcheck-|player@", r[0][1]), "no path or address in the stack")
check(reports() == [], "nothing left after sending"); check(idle() == [], "sent once")

if NEW:
    print("== Java crash"); start("idle"); sh(f"am crash {P}"); check(gone(), "the game crashed")
    r = idle(); check(len(r) == 1 and r[0][0]["metadata"]["exit_reason"] == "java_crash" and r[0][0]["metadata"]["kind"] == "crash", f"one Java crash {len(r)}"); [show(x) for x in r]

    check(all(x[0]["metadata"].get("message") == "Java crash" for x in r), "title of the Java crash")
    print("== performance numbers leave the file with a no"); start("perf_off", "perf", "T853 now"); before = sh(f"cat {DIR}/android_run.json"); time.sleep(8); after = sh(f"cat {DIR}/android_run.json")
    check('"metrics"' in before and '"metrics"' not in after and '"scene"' in after, "the numbers are gone, the rest stays"); sh(f"am force-stop {P}"); idle()

print("== normal ends give no report"); start("quit", wait="T853 now"); check(gone(), "the game ended"); check("android_run.json" not in files(), "run file removed after a normal end"); check(idle() == [], "nothing after a normal end")
start("idle"); sh("input keyevent KEYCODE_HOME"); time.sleep(3); sh(f"am force-stop {P}"); check(idle() == [], "nothing after closing the app"); check(reports() == [], "nothing saved either")

if NEW:
    for how in ("freeze_ui", "freeze_game"):
        print("==", how); start(how, wait="T853 now")
        for i in range(8):
            if not alive(): break
            sh("input tap 500 500", t=20); time.sleep(3)
            if how == "freeze_game" and i == 2: sh("input keyevent KEYCODE_HOME", t=20)
        ended = gone(45); print("    ended by Android:", ended); print("   ", sh(f"dumpsys activity exit-info {P} | grep -m3 'reason='"))
        if how == "freeze_game" and not ended: print("    INFO a frozen game loop alone is no 'not responding' for Android"); sh(f"am force-stop {P}"); idle(); continue
        r = idle(); check(r == [], "a freeze is not sent by itself"); print("   ", log()); check(len([f for f in reports() if f.endswith(".exit")]) == 1, f"the freeze is saved {reports()}")
        check(any("freeze_report_ready" in l for l in log()), "the signal came"); idle(); check(not any("freeze_report_ready" in l for l in log()) and any("freezes=1" in l for l in log()), "the signal came once, the call still knows the freeze")
        start("send" if how == "freeze_ui" else "discard"); time.sleep(3); r = new(); [show(x) for x in r]
        check(len(r) == (1 if how == "freeze_ui" else 0), "sent after the player's yes, or removed after a no"); check(reports() == [], "nothing left")
        if r: check(r[0][0]["metadata"]["kind"] == "hang" and 'Thread "main"' in r[0][1], "a freeze with the main thread")

    print("== without a connection"); serve(False); start("native", wait="T853 now"); gone(); idle(); check(len([f for f in reports() if f.endswith(".exit")]) == 1, "kept"); serve(True)
    r = idle(); check(len(r) == 1, f"sent later, once {len(r)}")
    print("== no after a crash"); serve(False); start("native", wait="T853 now"); gone(); idle(); check(reports() != [], "a report waits"); start("idle", "no"); check(files() == [], f"a no removes it {files()}"); serve(True)
start("native", "no", "T853 now"); gone(); check(files() == [], "nothing written after a no"); check(idle() == [], "nothing sent after a no"); check(files() == [], "still nothing")

print("== setting off"); install("out/off.apk"); start("native", "yes", "T853 now"); check(gone(), "the game crashed"); check("android_run.json" not in files(), f"no run file {files()}"); check(idle() == [] and reports() == [], "nothing with the setting off")
print("RESULT", "FAIL" if fails else "PASS", fails); sys.exit(bool(fails))
