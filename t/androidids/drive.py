"""Plays an exported game and looks at what arrives: python drive.py linux|windows GAME, or drive.py android API [memory|noask OLD.apk NEW.apk]"""
import gzip, http.server, json, os, pathlib, re, shutil, socket, ssl, subprocess, sys, threading, time

SYSTEM, WHAT = sys.argv[1], sys.argv[2]
HOST, P = "api.blazium.online", "app.blazium.fourtickets"
got, files, bad = [], {}, []
mode, last = "ok", ""  # down: the service refuses crash reports for now, slow: it answers late
SECRETS = ["tess.miller@example.com", "203.0.113.77", "tessmiller", "tess4242abcd", "hunter2"]


class Handler(http.server.BaseHTTPRequestHandler):
    def answer(self, code, value):
        data = json.dumps(value).encode()
        self.send_response(code); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(data))); self.end_headers(); self.wfile.write(data)
    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        if raw[:2] == b"\x1f\x8b": raw = gzip.decompress(raw)
        body = json.loads(raw); down = mode == "down" and self.path.endswith("/crashes"); got.append((self.path.rsplit("/", 1)[-1] + ("-down" if down else ""), body))
        if down: return self.answer(503, {"ok": False})
        if self.path.endswith("/crashes"):
            if mode == "slow": time.sleep(9)
            uploads = {k: {"url": f"https://{HOST}/upload/{len(got)}/{k}", "method": "PUT"} for k in ("dump", "log") if body.get("has_" + k)}
            return self.answer(201, {"ok": True, "id": "x", "build_id": body.get("build_id"), "origin": "player", "uploads": uploads, "support_code": "ABCD-1234"})
        n = len(body.get("events", body.get("windows", body.get("errors", []))))
        self.answer(202, {"ok": True, "count": n, "inserted": n, "accepted": n, "rejected": []})
    def do_PUT(self):
        files[self.path] = self.rfile.read(int(self.headers.get("Content-Length") or 0)); self.answer(200, {"ok": True})
    def do_GET(self): got.append(("GET " + self.path, {})); self.answer(404, {})
    def log_message(self, *a): pass


class Server(http.server.ThreadingHTTPServer):
    address_family = socket.AF_INET6
    def server_bind(self): self.socket.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0); super().server_bind()


def check(ok, what, *more):
    print(("PASS " if ok else "FAIL ") + SYSTEM + ": " + what, *([] if ok else [str(m)[:400] for m in more]), flush=True)
    if not ok: bad.append(what)


def adb(*a, t=60):
    try: return subprocess.run(["adb", *a], capture_output=True, text=True, timeout=t, errors="replace").stdout
    except subprocess.TimeoutExpired: return "TIMEOUT"


home = pathlib.Path("home").resolve()


def start(case, kill=None, late=False):
    """One run of the game. Returns what arrived during it."""
    global last
    print("==", case, "killed" if kill else "", "three days later" if late else "", flush=True)
    before, limit = len(got), int(case.split(",")[1]) + 60
    if SYSTEM == "android":
        adb("logcat", "-c"); adb("shell", f"setprop debug.t155.case '{case}'"); adb("shell", f"monkey -p {P} -c android.intent.category.LAUNCHER 1")
        end = time.time() + (kill or limit)
        time.sleep(8)
        while time.time() < end and (adb("shell", f"pidof {P}").strip()): time.sleep(2)
        if kill: adb("shell", f"kill -9 $(pidof {P})")
        time.sleep(4); text = "\n".join(l[l.index("T155"):] for l in adb("logcat", "-d").splitlines() if "T155" in l); code = "?"
        adb("shell", f"am force-stop {P}")
    else:
        env = {**os.environ, "T_CASE": case, "HOME": str(home), "APPDATA": str(home), "LOCALAPPDATA": str(home), "XDG_DATA_HOME": str(home)}
        p = subprocess.Popen([*(["faketime", "-f", "+3d"] if late else []), WHAT, "--audio-driver", "Dummy"], env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        try: text = p.communicate(timeout=kill or limit)[0]; code = p.returncode
        except subprocess.TimeoutExpired: p.kill(); text = p.communicate()[0]; code = "killed" if kill else "HUNG"
        text = text.decode("utf-8", "replace")
    last = text
    for l in [l for l in text.splitlines() if l.startswith("T155") or "ERROR" in l][:14]: print("   ", l[:220])
    print("    exit", code, "arrived", [k for k, _ in got[before:]], flush=True)
    if "STOP" in text or "T155 started" not in text: print(text[-2500:]); print("RESULT the game did not start as planned"); sys.exit(2)
    return got[before:]


def fresh():
    if SYSTEM == "android": adb("shell", f"pm clear {P}")
    else: shutil.rmtree(home, ignore_errors=True); home.mkdir()


def events(rows): return [{**e, "_agreed": b.get("sessions_agreed")} for k, b in rows if k == "events" for e in b["events"]]
def crashes(rows): return [b for k, b in rows if k == "crashes"]
def value(e, k): return e.get(k, (e.get("properties") or {}).get(k))
def short(rows): return [(e["event"], str(e.get("session_id"))[:6], str(e.get("install_id"))[:6], value(e, "ending"), value(e, "scene"), e["_agreed"]) for e in events(rows)]


CONTEXT_OFF = os.environ.get("CONTEXT") == "off"
tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); tls.load_cert_chain("c.pem", "k.pem")
if SYSTEM != "windows":  # the runner has its own proxy on 127.0.0.2:443
    Server.address_family = socket.AF_INET; Server.server_bind = http.server.ThreadingHTTPServer.server_bind
server = Server(("127.0.0.1" if SYSTEM != "windows" else "::", 443), Handler); server.socket = tls.wrap_socket(server.socket, server_side=True, do_handshake_on_connect=False)
threading.Thread(target=server.serve_forever, daemon=True).start()
if SYSTEM == "android": print(adb("shell", f"ping -c 1 -W 2 {HOST}").splitlines()[:1])
else: print(sorted({a[4][0] for a in socket.getaddrinfo(HOST, 443)}))

if sys.argv[3:] == ["memory"]:  # the game takes memory until Android ends it, while the player sees it
    fresh(); start("accept,20,quit"); a = start("keep,5,memory"); why = adb("shell", f"dumpsys activity exit-info {P}")
    record = " ".join(why.partition("ApplicationExitInfo #0:")[2].partition("ApplicationExitInfo #1:")[0].split()); print("    Android says:", record[:300])
    if not re.search(r"reason=3 .*importance=1[02][05]", record): print("RESULT not tested: Android names another reason:", (re.search(r"reason=.*?importance=\d+", record) or [why[-150:]])[0]); sys.exit(3)
    b = start("keep,40,quit"); c = start("keep,20,quit"); own = [x for x in crashes(a + b + c)]; meta = (own[0].get("metadata") or {}) if own else {}
    print("    report:", json.dumps(own)[:1500])
    check(len(own) == 1, "one report about the end", len(own))
    check(meta.get("kind") == "out_of_memory" and meta.get("exit_reason") == "low_memory", "it says that memory ran out", meta)
    check(bool(own) and not own[0].get("has_dump") and not own[0].get("has_log"), "it has no trace and no log", own)
    fresh(); start("decline,20,quit"); a = start("keep,5,memory"); b = start("keep,30,quit"); check(not crashes(a + b), "nothing is sent after a no")
    print("RESULT", len(bad), "failures", bad); sys.exit(bool(bad))
if sys.argv[3:4] == ["noask"]:  # crash_reporter/require_user_consent is off, and Android's record still needs a yes
    old, new = sys.argv[4:6]
    def kept(): return sorted(re.sub(r"[0-9a-f]{26}", "", x.rsplit("/", 1)[-1]) for x in adb("shell", f"find /data/data/{P}/files -type f").split() if re.search(r"/(exit-|android_run)", x))
    def tries(rows): return [k for k, _ in rows if k.startswith("crashes")]
    def own(): return re.findall(r"own call \S+ (-?\d+)", last)
    def saved(): return sum(x.endswith(".exit") for x in kept())
    def install(apk): fresh(); out = adb("install", "-r", apk, t=180); print("installed", apk, out.strip()[-60:])
    def update(apk): print("updated to", apk, adb("install", "-r", apk, t=180).strip()[-60:])

    print("#### no answer")
    install(new); a = start("keep,10,crash"); k = kept(); b = start("ask,15,quit")
    check(not tries(a + b), "no answer: nothing is sent", a, b); check(not k and not kept(), "no answer: nothing is kept on the device", k, kept())

    print("#### a yes")
    a = start("code,10,crash"); k = kept(); n = len(files); b = start("keep,20,quit")
    check(k == ["android_run.json"], "yes: the file about the run is kept", k)
    check(len(tries(a + b)) == 1, "yes: the crash after it is sent once, and the one before it is not", tries(a + b)); print("    INFO files sent with it:", len(files) - n)

    print("#### a yes that is taken back, with a saved report")
    start("keep,10,crash"); mode = "down"; a = start("keep,15,quit"); check(tries(a) == ["crashes-down"] and saved() == 1, "a report that could not be sent is saved", tries(a), kept())
    a = start("unset,15,quit"); one = own(); mode = "ok"; b = start("ask,15,quit"); two = own()
    check(not tries(a + b), "taken back: nothing is sent, at the start or by the game", tries(a + b)); check(one == ["4"] and two == ["4"], "taken back: the game's own call is refused", one, two)
    check(saved() == 1 and "android_run.json" not in kept(), "taken back: the report waits, the file about the run is gone", kept())
    a = start("code,10,quit"); b = start("keep,20,quit"); check(len(tries(a + b)) == 1, "a new yes: the report that waited is sent once", tries(a + b), kept())

    print("#### a yes that is taken back while a report is sent")
    start("keep,10,crash"); mode = "slow"; n = len(files); a = start("late,25,quit"); back = "taken back 0" in last; mode = "ok"; b = start("ask,15,quit")
    check(back and len(tries(a)) == 1 and len(files) == n, "taken back during the upload: the trace is not sent any more", back, tries(a), len(files) - n)
    check(not tries(b) and own() == ["4"] and saved() == 1, "taken back during the upload: it is not sent later either", tries(b), own(), kept())

    print("#### a no")
    a = start("decline,20,quit"); k = kept(); b = start("code,10,quit"); c = start("keep,20,quit")
    check(not k, "no: everything is deleted", k); check(not tries(a + b + c), "no: nothing is sent, also after a later yes", tries(a + b + c))
    fresh(); start("decline,20,crash"); a = start("ask,15,quit"); check(not tries(a) and not kept(), "no: the next crash is neither kept nor sent", tries(a), kept())

    print("#### saved by an older version of the engine, without an answer")
    install(old); start("keep,10,crash"); a = start("keep,20,quit")
    if len(tries(a)) != 1: print("RESULT not tested: the older engine did not send its report"); sys.exit(3)
    start("keep,10,crash"); mode = "down"; start("keep,20,crash"); mode = "ok"; k = kept(); check(saved() == 1 and "android_run.json" in k, "the older engine leaves a report and the file about its last run", k)
    update(new); a = start("ask,15,quit"); one = own(); b = start("ask,15,quit")
    check(not tries(a + b) and one == own() == ["4"], "older engine: nothing is sent without an answer", tries(a + b), one, own())
    check(saved() == 1 and "android_run.json" not in kept(), "older engine: the file about its last run is deleted unread", kept())
    a = start("code,10,quit"); b = start("keep,20,quit"); check(len(tries(a + b)) == 1, "older engine: after a yes the saved report is sent once", tries(a + b), kept())
    print("RESULT", len(bad), "failures", bad); sys.exit(bool(bad))
print("#### no answer, then a no")
fresh(); a = start("keep,10,crash"); b = start("keep,15,quit"); check(not a and not b, "nothing is sent without an answer", a, b)
a = start("decline,10,crash"); b = start("keep,15,quit"); check(not a and not b, "nothing is sent after a no", a, b)

print("#### an answer that the game passes on does not count for sessions")
fresh(); a = start("code,20,crash"); b = start("keep,30,quit"); print("   ", short(a), short(b)); c = crashes(b)
check(events(a + b) and not any(e["_agreed"] or e["event"] == "session_alive" for e in events(a + b)), "events are not marked as agreed and there is no sign of life", short(a + b))
check(len(c) == 1 and not any(k in c[0] for k in ("install_id", "play_session_id")), "the crash names no installation and no session", [list(x) for x in c])

print("#### a yes in the window, then a crash")
fresh(); a = start("accept,140,crash"); b = start("keep,40,quit"); print("   ", short(a)); print("   ", short(b))
run = [e for e in events(a) if e["event"] == "session_start" and e["_agreed"]]; sid = run[0].get("session_id") if run else None; inst = run[0].get("install_id") if run else None
alive = [e for e in events(a) if e["event"] == "session_alive"]
check(len(run) == 1 and sid and inst, "one agreed session starts", short(a))
check(1 <= len(alive) <= 3 and all(e["session_id"] == sid and value(e, "scene") for e in alive), f"{len(alive)} signs of life with the scene, of the same session", alive)
check(all(e.get("session_id") == sid for e in events(a) if e["_agreed"]), "all agreed events belong to it", short(a))
metric = [w for k, w in a if k == "metrics"]; ids = set(re.findall(r'"session_id": "([^"]+)"', json.dumps(metric)))
print("    metrics:", len(metric), "sessions named in them:", [i[:6] for i in ids], "keys:", sorted({k for m in metric for k in m}))
print("    INFO in the run of the yes, performance data and events have the same session:", ids == {sid})
c = crashes(b); check(len(c) == 1, "the next start sends one crash", len(c))
if c:
    c = c[0]; ctx = (c.get("metadata") or {}).get("context") or {}
    print("    report:", json.dumps(c)[:1800])
    check(c.get("play_session_id") == sid, "the crash names the session that crashed", c.get("play_session_id"), sid)
    check(c.get("install_id") == inst, "the crash names the installation of the events", c.get("install_id"))
    print("    INFO session in the context:", str(ctx.get("session_id"))[:6], "same as the events:", ctx.get("session_id") == sid)
    if CONTEXT_OFF: check(not any(k in ctx for k in ("session_id", "scene", "breadcrumbs")), "the crash has no context and still names both", ctx)
    else: check(ctx.get("scene") and (ctx.get("tags") or {}).get("level") == "dock" and any("Opened the map" in x.get("message", "") for x in ctx.get("breadcrumbs", [])), "scene, tag and step are in the report", ctx)
    text = json.dumps(c); check(not [s for s in SECRETS if s in text], "no made-up personal data in tags, custom data and steps", [s for s in SECRETS if s in text])
    logs = [v.decode("utf-8", "replace") for k, v in files.items() if k.endswith("/log")]
    if logs:
        lines = {n: next((l for l in logs[-1].splitlines() if f"end of the {n} line" in l), "") for n in ("text", "folder", "name", "option")}
        for n, l in lines.items(): print(f"    log, {n}: {l[:400]}")
        if SYSTEM != "android": check(lines["text"] and not [s for s in SECRETS if s in lines["text"]], "the log line has no made-up personal data", lines["text"])
        print("    INFO own names still in the log:", [n for n in {os.environ.get("USERNAME"), os.environ.get("USER"), os.environ.get("COMPUTERNAME"), socket.gethostname()} if n and re.search(r"\b" + re.escape(n) + r"\b", lines["name"], re.I)], "| password after an option still in the log:", "hunter2" in lines["option"])
    else: print("    INFO the report has no log")

print("#### a yes, then a no to usage data only")
start("nousage,12,crash"); c = crashes(start("keep,20,quit"))
check(len(c) == 1 and not any(k in json.dumps(c[0]) for k in ("install_id", "play_session_id", '"session_id"')), "the crash names no installation and no session any more", c and json.dumps(c[0])[:900])
fresh(); start("accept,20,quit")

print("#### a normal end, and a killed run")
def named(rows): return set(re.findall(r'"session_id": "([^"]+)"', json.dumps([b for k, b in rows if k == "metrics"][1:])))  # the first batch can be of the run before
z = start("keep,75,quit"); print("   ", short(z)); mine = {[e["session_id"] for e in events(z) if e["event"] == "session_start" and e["_agreed"]][-1]}  # the run before is sent late
print("    INFO in a later run, performance data and events have the same session:", named(z) == mine, [i[:6] for i in named(z)], [i[:6] for i in mine])
a = start("keep,100,quit", kill=80)  # the end of a run is sent at the next start
check([value(e, "ending") for e in events(z + a) if e["event"] == "session_end" and e["session_id"] in mine] == ["clean"], "a normal end is clean", short(z + a)); b = start("keep,40,quit"); print("   ", short(a)); print("   ", short(b))
dead = {e["session_id"] for e in events(a) if e["event"] == "session_start"}; ends = [value(e, "ending") for e in events(a + b) if e["event"] == "session_end" and e["session_id"] in dead]
check(len(dead) == 1 and ends == ["recovered"], "a killed run is closed once at the next start as recovered", dead, ends)
check(not crashes(a + b), "a killed run sends no crash")

if SYSTEM != "android":
    print("#### capture_context off, as it is by default")
    over = pathlib.Path(WHAT).with_name("override.cfg"); over.write_text("[application]\ncrash_reporter/capture_context=false\n")
    fresh(); start("accept,20,quit"); a = start("keep,45,crash"); b = crashes(start("keep,20,quit")); over.unlink()
    mine = {[e["session_id"] for e in events(a) if e["event"] == "session_start"][-1]}  # the first one is the end of the run before, sent late
    print("    context", b and json.dumps((b[0].get("metadata") or {}).get("context")), "session", b and b[0].get("play_session_id"), "installation", b and b[0].get("install_id"))
    print("    INFO performance data and events have the same session:", named(a) == mine, [i[:6] for i in named(a)], [i[:6] for i in mine])
    check(len(b) == 1 and "session_id" not in ((b[0].get("metadata") or {}).get("context") or {}) and {b[0].get("play_session_id")} == mine, "the crash has no context and still names its session", b and json.dumps(b[0])[:900])

if SYSTEM == "linux":
    print("#### sent three days later")
    start("keep,12,crash"); b = crashes(start("keep,15,quit", late=True)); t = lambda s: time.mktime(time.strptime(s[:19], "%Y-%m-%dT%H:%M:%S"))
    if len(b) == 1: print("    crashed", b[0].get("crashed_at"), "sent", b[0].get("sent_at"))
    check(len(b) == 1 and abs(t(b[0]["sent_at"]) - t(b[0]["crashed_at"]) - 3 * 86400) < 300, "both times are three days apart", b and (b[0].get("crashed_at"), b[0].get("sent_at")))
print("RESULT", len(bad), "failures", bad); sys.exit(bool(bad))
