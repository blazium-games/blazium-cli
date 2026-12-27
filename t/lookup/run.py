import os, re, socket, subprocess, sys, time, statistics
exe, label = sys.argv[1:3]; step = int(sys.argv[3]); slow_ok = len(sys.argv) > 4
bad = 0
LINES = ["stdbuf", "-oL"] if os.name == "posix" else []  # Without it, a release build sends its lines only at its end.
seen = {}
def close(host, quit_ms, count=1):
    p = subprocess.Popen([*LINES, exe, *os.environ.get("SHOW", "--headless").split(), "--verbose", "--", f"host={host}", f"quit={quit_ms}", f"count={count}"], stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    out, asked = [], None
    for l in p.stdout:
        l = l.decode("utf8", "replace"); out.append(l)
        if "CHECK quit" in l: asked = time.monotonic()
    code = p.wait(120); took = time.monotonic() - asked if asked else 999
    text = "".join(out)
    # Undefined-behaviour notes of other code are listed at the end. They also come without any lookup.
    fault = code != 0 or not asked or re.search(r"AddressSanitizer|LeakSanitizer|ThreadSanitizer|CrashHandler|signal \d+|(ip|ip_unix)\.(cpp|h):\d+:\d+: runtime error", text)
    for where in re.findall(r"(\S+:\d+:\d+): runtime error", text): seen.setdefault(where, host or "no lookup")
    return took, bool(fault), code, text
def case(name, runs):
    global bad
    got = [close(*r) for r in runs]; t = sorted(g[0] for g in got)
    faults = [g for g in got if g[1]]; slow = sum(x > 4 for x in t); bad += len(faults) + slow
    print(f"RESULT {label} | {name}: {len(got)} closes, faults {len(faults)}, over 4 s {slow}, median {statistics.median(t):.2f} s, longest {t[-1]:.2f} s", flush=True)
    for g in faults[:2]: print("FAULT code", g[2], "\n", g[3][-6000:], flush=True)
for h in ("d0.slow.test", "d300.slow.test"):
    t = time.monotonic(); print("name server test", h, socket.gethostbyname(h), "%.2f s" % (time.monotonic() - t))
none = [("", 100)] * 40
case("no lookup at all", none)
base = statistics.median([close("", 100)[0] for _ in range(10)])
print(f"a normal end takes {base:.2f} s")
case("lookup answered long before the end", [("d0.slow.test", 400)] * 20)
case("name server does not answer", [("never.slow.test", 200)] * 20)
case("20 lookups queued, no answer", [("never.slow.test", 200, 20)] * 10)
# The request starts about when the timer does, so the answer comes (delay - 200) ms after the wish to quit.
last = int(200 + 250 + base * 1000 + 150)
case(f"answer from 100 ms before the end to after it, every {step} ms", [(f"d{ms}.slow.test", 200) for ms in range(100, last, step)])
edge = int(200 + 250); case("answer around the 0.25 s limit, every ms", [(f"d{ms}.slow.test", 200) for ms in range(edge - 40, edge + 60)])
tail = int(200 + 250 + base * 1000); case("answer in the last moments of the program, every ms", [(f"d{ms}.slow.test", 200) for ms in range(tail - 60, tail + 40)])
print("RESULT", label, "bad", bad); [print("NOTE", w, "first seen with:", h) for w, h in seen.items()]; sys.exit(1 if bad and not slow_ok else 0)
