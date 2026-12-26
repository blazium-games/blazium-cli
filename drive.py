import gzip, http.server, json, os, re, shutil, subprocess, sys, threading
engine, drivers = os.path.abspath(sys.argv[1]), sys.argv[2:]
new = "--old-engine" not in drivers; drivers = [d for d in drivers if d != "--old-engine"]
got = []; seen = []
class S(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        raw = self.rfile.read(int(self.headers["Content-Length"]))
        if raw[:2] == b"\x1f\x8b": raw = gzip.decompress(raw)
        seen.append(self.path)
        if self.path.endswith("metrics"): got.append(raw.decode())
        self.send_response(202); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", "22"); self.end_headers(); self.wfile.write(b'{"ok":true,"count": 1}')
    def do_GET(self): self.send_error(404)
    def log_message(self, *a): pass
threading.Thread(target=http.server.ThreadingHTTPServer(("127.0.0.1", 8099), S).serve_forever, daemon=True).start()
bad = 0; os.makedirs("shots", exist_ok=True)
settings = open("game/project.godot").read()
def run(driver, case, size="1152x648"):
    home = os.path.abspath("home"); shutil.rmtree(home, ignore_errors=True); os.makedirs(home + "/q")
    if case == "old": open(home + "/q/telemetry_consent.json", "w").write(json.dumps({"version": 1, "decided": True, "crashes": "accepted", "errors": "accepted", "performance": "accepted", "usage": "accepted"}))
    open("game/project.godot", "w").write(settings.replace("gpu_driver=true", "gpu_driver=false") if case == "window_off" else settings)
    got.clear(); seen.clear()
    env = {**os.environ, "T_CASE": case, "T_SEC": "140", "T_OUT": os.path.abspath(f"shots/{driver}-{size}.png"), "BLAZIUM_ANALYTICS_QUEUE_DIR": home + "/q", "HOME": home, "APPDATA": home}
    try: out = subprocess.run([engine, "--path", "game", "--rendering-driver", driver, "--resolution", size], env=env, timeout=220, stdout=subprocess.PIPE, stderr=subprocess.STDOUT).stdout.decode("utf-8", "replace")
    except subprocess.TimeoutExpired as e: out = "TIMEOUT " + (e.stdout or b"").decode("utf-8", "replace")
    return out
for driver in drivers:
    for case in ("old", "code", "window_off", "window"):
        out = run(driver, case); body = "\n".join(got)
        said = sorted(set(re.findall(r'"gpu_driver":"([^"]*)"', body)))
        ok = bool(got) and bool(said) == (new and case == "window"); bad += not ok
        print("PASS" if ok else "FAIL", driver, case, "requests", len(got), sorted(set(seen)), "queue", sorted(os.path.relpath(os.path.join(a, f), "home") for a, _, b in os.walk("home/q") for f in b), "gpu_driver", said, "driver", sorted(set(re.findall(r'"driver":"([^"]*)"', body))), flush=True)
        print("   " + "\n   ".join(l for l in out.splitlines() if l.startswith("RES") or "ERROR" in l)[:1500], flush=True)
for size in ("390x844", "1152x648", "844x390"): run(drivers[-1], "shot", size)
sys.exit(bad)
