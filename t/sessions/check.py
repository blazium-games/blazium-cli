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
w = ev('window-yes'); new = [e for a, e in w if a is True]; old = [e for a, e in w if a is not True]
alive = [e for e in new if e['event'] == 'session_alive']; start = [e for e in new if e['event'] == 'session_start']; sid = start[0]['session_id'] if start else ''
check("the yes starts one new marked session", len(start) == 1 and hexa(sid)); check("marked events belong only to it", bool(new) and all(e['session_id'] == sid for e in new))
check("what came before the yes is not marked", all(e['session_id'] != sid for e in old) and any(e['event'] == 'session_end' for e in old))
gaps = [b['client_time'] - a['client_time'] for a, b in zip(alive, alive[1:])]
check("a sign of life about once a minute", len(alive) >= 2 and all(59 <= g <= 95 for g in gaps), len(alive), gaps)
check("signs of life are complete", bool(alive) and all(e['session_id'] == sid and e['properties'].get('scene') == 'res://main.tscn' and e['properties'].get('errors') == 0 for e in alive))
check("no private mark in any event", all('_sessions_agreed' not in e for c in cases for a, e in ev(c)))
k = cr('window-yes-next')
check("window-yes crash has both IDs", len(k) == 1 and hexa(k[0].get('install_id')) and hexa(k[0].get('play_session_id')))
check("the crash names the run that crashed", bool(k and alive) and k[0].get('play_session_id') == alive[0]['session_id'])
check("the crash has the same installation as the events", bool(k and start) and k[0].get('install_id') == start[0].get('install_id'))
kill = [e for a, e in ev('killed') if e['event'] == 'session_start']; rec = [(a, e) for a, e in ev('killed-next') if e['event'] == 'session_end' and kill and e['session_id'] == kill[0]['session_id']]
check("a killed run is closed at the next start", len(rec) == 1 and rec[0][0] is True and rec[0][1].get('ending') == 'recovered', rec and rec[0][1].get('seconds'))
check("a killed run sends no crash", not cr('killed') and not cr('killed-next'))
# Before the click the older yes still counts, so events may leave in that moment.
check("window-no sends no crash", not cr('window-no')); check("window-no sends no sign of life", not [e for a, e in ev('window-no') if e['event'] == 'session_alive'])
check("after-no sends nothing at all", not cases['after-no'])
raise SystemExit(bad > 0)
