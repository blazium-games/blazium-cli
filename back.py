"""python back.py API NAME APK full|window STRICT: every way to go back gives exactly one request"""
import re, subprocess, sys, time
API, NAME, APK, SCREEN, STRICT = int(sys.argv[1]), sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5] == "strict"
P = "app.blazium.back"; bad = []
def adb(*a, t=90):
    try: return subprocess.run(["adb", *a], capture_output=True, text=True, errors="replace", timeout=t).stdout
    except subprocess.TimeoutExpired: return "TIMEOUT"
def sh(c, t=90): return adb("shell", c, t=t)
marker = ""
def begin():
    global marker
    marker = "BLZ_PROBE_"+str(time.monotonic_ns())
    sh("log -t BLZ_MARKER "+marker)
def lines():
    log = adb("logcat", "-b", "main", "-d")
    assert marker in log, "Missing action marker"
    return [l[l.index("BACK ")+5:].strip() for l in log.split(marker,1)[1].splitlines() if "BACK " in l]
def running(): return bool(sh(f"pidof {P}").strip())
def count(ls): return sum(l.startswith("request") for l in ls)
def check(ok, what, *more):
    print(("PASS" if ok else "FAIL" if STRICT else "DIFF"), f"{NAME} {SCREEN} android {API}: {what}", *([] if ok else more), flush=True)
    if not ok: bad.append(what)
def info(*a): print("INFO", f"{NAME} {SCREEN} android {API}:", *a, flush=True)
def start(case):
    sh(f"am force-stop {P}"); begin(); sh(f"setprop debug.back.case {case}"); sh(f"monkey -p {P} -c android.intent.category.LAUNCHER 1")
    for _ in range(45):
        r = [l for l in lines() if l.startswith("ready")]
        if r: break
        time.sleep(2)
    if not r: print("ERROR the game did not start", adb("logcat", "-d")[-1500:]); sys.exit(2)
    time.sleep(1); begin(); return r[0]
def after(do, wait=2.5): begin(); do(); time.sleep(wait); result=lines(); print("ACTION",result,flush=True); return result
def key(): sh("input keyevent 4")
w, h = map(int, re.findall(r"(\d+)x(\d+)", sh("wm size"))[-1])
def nav(mode):
    if API < 29: return False
    sh(f"cmd overlay enable-exclusive --category com.android.internal.systemui.navbar.{mode}"); time.sleep(5); return True

print(adb("install", "-r", APK).splitlines()[-1:]); nav("threebutton")
print("  ", start("stay"))
got = [after(key) for _ in range(5)]; n = [count(g) for g in got]
check(n == [1] * 5, "each press of the key gives one request", n, got[0])
check(all("held false" in " ".join(g) for g in got), "the key is not held afterwards", got[0])
check(all(g.count("key press") == 1 and g.count("key release") == 1 for g in got), "each press gives one press and one release event", got[0])
g = after(lambda: sh("input keyevent --longpress 4"), 4); check(count(g) == 1, "a long press gives one request", count(g), g)
if SCREEN == "window":
    y = h - 40; hit = None
    for f in (0.25, 0.2, 0.17, 0.3, 0.13, 0.35):
        if count(after(lambda: sh(f"input tap {int(w * f)} {y}"))): hit = f; break
    if hit:
        n = [count(after(lambda: sh(f"input tap {int(w * hit)} {y}"))) for _ in range(5)]; check(n == [1] * 5, "each tap on the Back button of the bar gives one request", n)
    else: info("SKIP the Back button of the bar was not found"); subprocess.run(f"adb exec-out screencap -p > shots/{NAME}-{SCREEN}-{API}-bar.png", shell=True)
print("  ", start("menu"))
a = after(key, 3); b = after(key, 3); check("menu open" in a and "held false menu true" in a and "menu closed" in b, "a menu opens with one press, stays open and closes with the next", a, b)
print("  ", start("quit")); g = after(key, 6); check(count(g) == 1 and not running(), "with quit on go back one press ends the game", count(g), running())
sh("settings put secure show_ime_with_hard_keyboard 1"); print("  ", start("keyboard")); info("with the screen keyboard, requests of two presses", [count(after(key, 3)) for _ in range(2)])
if nav("gestural"):
    print("  ", start("stay"))
    def swipe():
        for _ in range(2 if SCREEN == "full" else 1): sh(f"input swipe 2 {h // 2} {w * 2 // 3} {h // 2} 250"); time.sleep(0.6)
    got = [after(swipe, 3) for _ in range(5)]; n = [count(g) for g in got]
    if sum(n): check(set(n) <= {0, 1} and sum(n) >= 3, "each swipe gives one request", n, got[0]); info("swipes", n, got[0])
    else: info("SKIP no swipe reached the game")
    print("  ", start("quit")); g = after(swipe, 6); info("swipe with quit on go back", count(g), "still running:", running())
    n = [count(after(key)) for _ in range(5)] if start("stay") else []; check(n == [1] * 5, "each press of the key gives one request with swipes switched on", n)
nav("threebutton"); sh(f"am force-stop {P}"); adb("uninstall", P)
print("RESULT", NAME, SCREEN, API, len(bad), "differences", bad); sys.exit(bool(bad) and STRICT)
