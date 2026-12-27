# Sends marked test crashes of the public engine to our own test game.
import re, subprocess, sys, time
P = "app.blazium.exitcheck"
def adb(*a, t=60):
    try: return subprocess.run(["adb", *a], capture_output=True, text=True, timeout=t, errors="replace").stdout
    except subprocess.TimeoutExpired: return "TIMEOUT"
def sh(c, t=60): return adb("shell", c, t=t).strip()
def alive(): return bool(sh(f"pidof {P}"))
def log(): return [l[l.index("T853"):] for l in adb("logcat", "-d").splitlines() if "T853" in l]
def start(do, wait, limit=60):
    if alive(): sh(f"am force-stop {P}")
    adb("logcat", "-c"); sh(f"setprop debug.t853.do {do}"); sh("setprop debug.t853.consent yes")
    sh(f"monkey -p {P} -c android.intent.category.LAUNCHER 1")
    for _ in range(limit):
        if any(wait in l for l in log()): return True
        time.sleep(1)
    print("no line", wait, log()); return False
def gone(limit=60):
    for i in range(limit):
        if not alive(): time.sleep(4); return True
        time.sleep(1)
    return False
print(adb("install", "-r", "out/live.apk", t=180)); bad = 0
for do in ("native", "native", "other", "own"):
    start(do, "T853 now"); ended = gone(); start("idle", "T853 end"); time.sleep(12)
    sent = [l for l in log() if "sent" in l]; print("==", do, "ended", ended, sent, flush=True)
    trace = sh(f"dumpsys activity exit-info {P} | grep -m1 'reason='"); print("  ", trace); bad += not any("T853 sent" in l for l in sent)
start("freeze_ui", "T853 now")
for i in range(8):
    if not alive(): break
    sh("input tap 500 500", t=20); time.sleep(3)
print("== freeze ended", gone(60)); start("send", "T853 upload"); time.sleep(20); sent = [l for l in log() if "sent" in l or "upload" in l]; print("== freeze", sent); bad += not any("T853 sent" in l for l in sent)
print("RESULT", "FAIL" if bad else "PASS"); sys.exit(bad)
