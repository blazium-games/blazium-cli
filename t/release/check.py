"""The release itself: is checksum.txt right, are the files on the CDN the same, and did the upload to blazium.games run.
Usage: check.py VERSION. Needs gh with a token that may read public repositories. Prints lines "ticket|PASS or FAIL or ERROR|text"."""
import hashlib, json, re, subprocess, sys, urllib.error, urllib.request
V = sys.argv[1]; CDN = f"https://cdn.blazium.app/release/{V}/"; CI = "repos/blazium-games/ci_cd/actions"
def gh(path, raw=False):
    p = subprocess.run(["gh", "api", *([] if raw else ["--paginate", "--slurp"]), path], capture_output=True)
    if raw and b"escape sequences" in p.stderr: p = subprocess.run(["gh", "api", "--allow-escape-sequences", path], capture_output=True)
    if p.returncode: raise SystemExit(f"1170|ERROR|GitHub did not answer {path.split('?')[0]}: {p.stderr.decode()[:120]}")
    return p.stdout.decode("utf8", "replace") if raw else json.loads(p.stdout)
def say(ticket, good, right, wrong): print(f"{ticket}|{'PASS' if good else 'FAIL'}|{right if good else wrong}", flush=True)
def fetch(url):
    try: return urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": "blazium-release-check"}), timeout=120)
    except urllib.error.HTTPError as e: return None if e.code in (403, 404) else (_ for _ in ()).throw(e)
release = json.loads(gh(f"repos/blazium-games/blazium/releases/tags/v{V}", True))
files = {a["name"]: (a.get("digest") or "")[7:] for a in release["assets"]}; own = files.pop("checksum.txt", None)
def lines(text): return dict(reversed(l.split(None, 1)) for l in text.replace("*", "").splitlines() if re.match(r"[0-9a-f]{64}\s+\S", l))
url = f"https://github.com/blazium-games/blazium/releases/download/v{V}/checksum.txt"
for place, address in ("GitHub", url), ("the CDN", CDN + "checksum.txt"):
    answer = fetch(address); listed = lines(answer.read().decode("utf8", "replace")) if answer else {}
    wrong = [n for n in files if listed.get(n) != files[n]] + [n for n in listed if n not in files]
    say(1158, answer and not wrong, f"checksum.txt on {place} is right for all {len(files)} files of the release", f"checksum.txt on {place}: " + (f"{len(wrong)} missing or wrong, first {wrong[:1]}" if answer else "does not exist"))
bad = []
for name, digest in files.items():
    answer = fetch(CDN + name); h = hashlib.sha256()
    while answer and (part := answer.read(1 << 22)): h.update(part)
    if not answer or h.hexdigest() != digest: bad.append(name + ("" if answer else " (not there)"))
say(1158, not bad, f"all {len(files)} files on the CDN are the same as on GitHub", f"{len(bad)} files on the CDN are not the same as on GitHub, first {bad[:1]}")
# The upload to the store. The release run makes it, or a recovery run, or somebody starts it by hand.
since = release["created_at"][:10]; runs = [r for page in gh(f"{CI}/runs?created=>={since}&per_page=100") for r in page["workflow_runs"] if r["path"].split("/")[-1] in ("runner.yml", "blazium_games_deploy.yml") and r["status"] == "completed"]
log = lambda job: gh(f"{CI}/jobs/{job['id']}/logs", True); mine, by_hand = [], []
for run in runs:
    jobs = [j for page in gh(f"{CI}/runs/{run['id']}/jobs?per_page=100") for j in page["jobs"]]; hand = run["path"].endswith("blazium_games_deploy.yml")
    store = [j for j in jobs if "Deploy to blazium.games" in j["name"]]; change = [j for j in jobs if "Changelog Generation" in j["name"] and j["conclusion"] == "success"]
    if hand: by_hand += [log(j) for j in store if j["conclusion"] == "success"]
    elif change and re.search(rf"(?<![\d.]){re.escape(V)}(?![\d.])", log(change[0])): mine.append((run["id"], [(j["conclusion"], j) for j in store]))
print(f"release runs of {V}: {[(i, [c for c, _ in s]) for i, s in mine]}, uploads by hand since then: {len(by_hand)}")
ran = [log(j) for _, s in mine for c, j in s if c == "success"]
if not mine: print(f"1170|ERROR|no release run of {V} was found")
else: say(1170, ran, "the release run uploaded the engine to blazium.games by itself", "the release run skipped its upload to blazium.games" + (". Somebody started it by hand later" if any(f"v{V}..." in t for t in by_hand) else ""))
sent = [m for t in ran + by_hand for m in re.finditer(rf"(Verified native release symbols\s+(?:Verified telemetry[^\n]*\s+)?(?:Validating files\.\.\.\s+)?)?Uploading files for (\S+) (\w+)/(\w+) \(stable\) v{re.escape(V)}\.\.\.", re.sub(r"(?m)^\S+Z ", "", t))]
got = {(m[2], m[3], m[4]): bool(m[1]) for m in sent}
# A second try skips what is there already. The upload sends the symbols before the files, so a build with files has them.
for t in ran + by_hand:
    for m in re.finditer(rf"Already on blazium\.games, not uploaded again: (\S+) (\w+)/(\w+) \(stable\) v{re.escape(V)}\s", t): got.setdefault((m[1], m[2], m[3]), m[1] in ("main", "editor-mono", "export-templates", "export-templates-mono"))
print("in the store:", sorted((*k, "with symbols" if v else "no symbols") for k, v in got.items()))
need = [(w, s, a) for w in ("main", "editor-mono") for s, a in (("windows", "x86_64"), ("windows", "x86"), ("windows", "arm64"), ("linux", "x86_64"), ("linux", "x86"))]; lack = ["/".join(k) for k in need if k not in got]; bare = ["/".join(k) for k in need if got.get(k) is False]
templates = [k for k, v in got.items() if "template" in k[0] and v]
say(1170, not lack and not bare and templates, f"{len(got)} engine files are uploaded to blazium.games, the desktop editors with their symbols, and {len(templates)} template packages with theirs", f"on blazium.games: editors missing {lack}, editors without symbols {bare}, templates with symbols {len(templates)}")
