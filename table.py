"""One line per ticket from all results. Ends with 1 when a ticket failed or a check did not work."""
import collections, glob, os, sys
v = open("version.txt").read().strip(); got = collections.defaultdict(list)
only = open("only.txt").read().split() if os.path.exists("only.txt") else []
wanted = {t for l in open("tickets-by-job.txt") if not only or any(l.split(":")[0] == o or l.startswith(o + "-") for o in only) for t in l.split(":")[1].split()} | (set() if only else {"1071"})
for f in glob.glob("all/**/*.txt", recursive=True):
    for l in open(f, encoding="utf8", errors="replace"):
        p = l.rstrip("\n").split("|", 2)
        if len(p) == 3 and p[1] in ("PASS", "FAIL", "ERROR"): got[p[0]].append((p[1], p[2], os.path.basename(f)[:-4]))
key = lambda t: (not t.isdigit(), int(t) if t.isdigit() else 0, t); out = [f"# Blazium {v}: tickets that wait for a release", "", "| Ticket | Result | Checks | What was seen |", "|---|---|---|---|"]; bad = 0
for t in sorted(wanted | set(got), key=key):
    r = got.get(t, []); s = [x[0] for x in r]
    state = "NOT CHECKED" if t == "1071" and not r else "FAIL" if "FAIL" in s else "ERROR" if "ERROR" in s or not r else "PASS"; bad += state in ("FAIL", "ERROR")
    show = [x for x in r if x[0] == state] if state != "PASS" else r
    more = [x for x in r if x[0] == "ERROR"] if state == "FAIL" else []
    text = "<br>".join(sorted({f"{x[1]} ({x[2]})" for x in show} | {f"check did not work: {x[1]} ({x[2]})" for x in more})) or ("see below" if t == "1071" else "no result from any computer")
    out.append(f"| {'#' + t if t.isdigit() else t} | **{state}** | {s.count('PASS')} of {len(s)} pass | {text} |")
if only: out += ["", "Only these jobs ran: " + ", ".join(only)]
out += ["", "FAIL: the fault is in this version. ERROR: the check itself did not work.", "", "## Not checked here", "", "| Ticket | What | Why |", "|---|---|---|"]
out += ["| #" + " | ".join(l.strip().split("|")) + " |" for l in open("not-checked.txt") if l.strip()]
text = "\n".join(out) + "\n"; print(text); open("table.md", "w", encoding="utf8").write(text)
if os.environ.get("GITHUB_STEP_SUMMARY"): open(os.environ["GITHUB_STEP_SUMMARY"], "a", encoding="utf8").write(text)
sys.exit(bad > 0)
