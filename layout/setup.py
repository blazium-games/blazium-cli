from prepare import *
BASE.mkdir()
EVIDENCE.mkdir()
bins=release("0.9.155",False)
(BASE/"tools.json").write_text(json.dumps(bins))
for repo,refs in json.loads(Path('layout/heads.json').read_text()).items():
    for version,rev in zip(['before','after'],refs):
        p=BASE/repo/version
        assert checkout(repo,rev,p)==rev
        print(repo,version,rev)
    assert (BASE/repo/'before/project.blazium').read_text().replace('window/size/viewport_height=720','window/size/viewport_height=720\nwindow/stretch/mode="canvas_items"')==(BASE/repo/'after/project.blazium').read_text()
