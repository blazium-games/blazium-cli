import json, re
cases, cur = {}, None
for l in open('got.jsonl'):
    r = json.loads(l)
    if 'case' in r: cur = cases.setdefault(r['case'], []); continue
    cur.append(r)
bad = 0
def check(name, ok, *more):
    global bad; bad += not ok; print("ok   " if ok else "WRONG", name, *more)
ev = lambda c: [(b['body'].get('sessions_agreed'), e) for b in cases[c] if b['path'].endswith('/events') for e in b['body']['events']]
cr = lambda c: [b['body'] for b in cases[c] if b['path'].endswith('/crashes')]
for c in cases:
    print("--", c)
    for b in cases[c]:
        if b['path'].endswith('/events'): print("   events agreed", b['body'].get('sessions_agreed'), [(e['event'], e.get('session_id', '')[:6], str(e.get('install_id', ''))[:6], e.get('properties', '')) for e in b['body']['events']])
        else: print("   crash install", str(b['body'].get('install_id'))[:6], "session", str(b['body'].get('play_session_id'))[:6], b['body'].get('metadata', {}).get('kind'))
hexa = lambda s: bool(re.fullmatch('[0-9a-f]{32}', str(s or '')))
check("first start without an answer sends nothing", not cases['first-start'])
for c in ('old-yes', 'old-yes-next'):
    check(c + " sends events", bool(ev(c))); check(c + " is not marked and has no sign of life", all(a is None and e['event'] != 'session_alive' for a, e in ev(c)))
check("old-yes crash has no IDs", len(cr('old-yes-next')) == 1 and not any(k in cr('old-yes-next')[0] for k in ('install_id', 'play_session_id')))
w = ev('window-yes'); alive = [e for a, e in w if e['event'] == 'session_alive']; start = [e for a, e in w if e['event'] == 'session_start']
check("window-yes events are marked", bool(w) and all(a is True for a, e in w)); check("window-yes has a session_start", bool(start))
check("two signs of life in 135 seconds", len(alive) == 2, len(alive)); check("signs of life are complete", bool(alive) and all(hexa(e['session_id']) and e['properties'].get('scene') and e['properties'].get('errors') == 0 for e in alive))
check("no private mark in any event", all('_sessions_agreed' not in e for c in cases for a, e in ev(c)))
k = cr('window-yes-next')
check("window-yes crash has both IDs", len(k) == 1 and hexa(k[0].get('install_id')) and hexa(k[0].get('play_session_id')))
check("the crash names the run that crashed", bool(k and alive) and k[0].get('play_session_id') == alive[0]['session_id'])
check("the crash has the same installation as the events", bool(k and w) and k[0].get('install_id') == w[-1][1].get('install_id'))
# Before the click the older yes still counts, so events may leave in that moment.
check("window-no sends no crash", not cr('window-no')); check("window-no sends no sign of life", not [e for a, e in ev('window-no') if e['event'] == 'session_alive'])
check("after-no sends nothing at all", not cases['after-no'])
raise SystemExit(bad > 0)
