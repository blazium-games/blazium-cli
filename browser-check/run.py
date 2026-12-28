"""Browser integration proof for an isolated synthetic editor room."""
import argparse
import asyncio
from contextlib import ExitStack
from datetime import datetime, timezone
from http.client import HTTPConnection
import json
import os
from pathlib import Path
import re
from urllib.parse import urlsplit

from playwright.async_api import async_playwright
from lobby import scratch as transient_workspace, Lobby, Refusal, SCENE, SEATS, TOOL, Workspace, require
from server import digest, engine_files, serve
from trial import WorkletAccess

HERE = Path(__file__).resolve().parent
EXPECTED = [{"revision":1,"x":220},{"revision":2,"x":420}]


def now():
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


def clean(text):
    # Keep the runner log useful without storing browser URLs, host paths or arbitrary output.
    text = re.sub(r"(?:https?|file)://\S+|(?:[a-zA-Z]:)?[/\\](?:home|Users|runner|tmp|opt|projects)[/\\]\S+","[location]",str(text))
    return " ".join(text.split())[:200]


class Report:
    def __init__(self, target):
        self.out = target
        self.out.mkdir(exist_ok=True, parents=True)
        self.data = {"scope":"Isolated loopback test lobby with a synthetic project and two browser processes",
                     "started":now(),"status":"running","events":[],"screenshots":[],"blocked_requests":0}
        self.logfile = self.out/"runner.log"
        self.logfile.write_text("",encoding="utf8")
        self.save()

    def save(self):
        tmp = self.out/"results.tmp"
        tmp.write_text(json.dumps(self.data,indent=2)+"\n",encoding="utf8")
        tmp.replace(self.out/"results.json")

    def log(self, line):
        with self.logfile.open("a",encoding="utf8") as stream:
            print(now(),clean(line),file=stream)

    def record(self, stage, **details):
        self.data["events"].append({"time":now(),"stage":stage,**details})
        self.log(stage)
        self.save()
        print(now(),stage,flush=True)

    async def shot(self, page, name):
        if not name.startswith("diagnostic-"):
            # The signal fires in the editor update. Allow the canvas to present the edit.
            await page.wait_for_timeout(1500)
        target = self.out/(name+".png")
        await page.screenshot(path=target,timeout=12000)
        self.data["screenshots"].append({"file":target.name,"sha256":digest(target),"time":now()})
        self.save()

    async def diagnose(self, seat, page):
        try:
            await self.shot(page,"diagnostic-"+seat)
        except Exception as exc:
            self.log(f"{seat} diagnostic frame unavailable ({type(exc).__name__})")
        try:
            state=await asyncio.wait_for(page.evaluate("""() => ({
                isolated:crossOriginIsolated,
                globals:[typeof window.Engine,typeof window.BlaziumEngine],
                signals:window.EditorFixture?.events().map(e=>({event:e.event,error:e.error})),
                lobby:window.TestLobby?.status()
            })"""),5)
            self.record("diagnostic-"+seat, state=state)
        except Exception as exc:
            self.log(f"{seat} status unavailable ({type(exc).__name__})")


async def open_editor(browser, seat, origin, pages, report, recovered=False):
    ctx=await browser.new_context(viewport={"width":1440,"height":920},service_workers="block")
    page=pages[seat]=await ctx.new_page()

    async def protect(route):
        url=route.request.url
        if url.startswith(origin+"/") or url.startswith("blob:"+origin+"/") or url.startswith("data:"):
            await route.continue_()
        else:
            report.data["blocked_requests"]+=1
            report.log(f"{seat}: external {route.request.resource_type} blocked")
            await route.abort()

    async def reject_socket(ws):
        report.data["blocked_requests"]+=1
        await ws.close(code=1008, reason="Local fixture only")

    await ctx.route("**/*",protect)
    await ctx.route_web_socket("**/*",reject_socket)
    page.on("pageerror",lambda e:report.log(f"{seat} page error: {clean(e)}"))
    page.on("crash",lambda _:report.log(f"{seat} renderer stopped"))
    console_count=0
    def console(msg):
        nonlocal console_count
        if console_count >= 100:
            return
        if msg.type in ("warning","error") or msg.text.startswith("Blazium Engine"):
            console_count+=1
            report.log(f"{seat} {msg.type}: {clean(msg.text)}")
    page.on("console",console)
    await page.goto(origin+"/engine-bridge/index.html",wait_until="domcontentloaded",timeout=60000)
    capabilities=await page.evaluate("""() => ({
        isolated:crossOriginIsolated, engine:typeof window.Engine, alias:typeof window.BlaziumEngine,
        webgl2:!!document.createElement('canvas').getContext('webgl2')
    })""")
    report.record("open-"+seat, reconnect=recovered, capabilities=capabilities)
    require(capabilities["isolated"] and capabilities["webgl2"],"threaded_editor_requirements")
    require("function" in (capabilities["engine"],capabilities["alias"]),"engine_missing")
    state=await asyncio.wait_for(page.evaluate("window.EditorFixture.start()"),205)
    check_state(state,0,64)
    wasm=await page.evaluate("""() => performance.getEntriesByType('resource')
        .some(r=>new URL(r.name).pathname==='/blazium.editor.wasm')""")
    require(wasm,"editor_wasm_request_missing")
    events=await page.evaluate("EditorFixture.events()")
    for signal in ("plugin_entered","schema_verified","ready"):
        require(any(e["event"]==signal for e in events),"missing_"+signal)
    await report.shot(page,"initial-"+seat+("-reconnect" if recovered else ""))
    admission=await page.evaluate((HERE/"client.js").read_text(encoding="utf-8-sig"))
    require(admission=={"session":2 if recovered else 1,"head":2 if recovered else 0},"unexpected_admission")
    await page.wait_for_function("() => TestLobby.status().connected || TestLobby.status().failure",timeout=20000)
    require(not (await page.evaluate("TestLobby.status()"))["failure"],"stream_open_failed")
    report.record("joined-"+seat, admission=admission,initial=state,wasm_requested=wasm,signals=[e["event"] for e in events])


def check_state(state, revision, x):
    require(state == {"ok":True,"revision":revision,"x":x,"tool":TOOL,**SCENE},"scene_verification_failed")


async def post(page, action, **args):
    return await page.evaluate("([name, fields]) => TestLobby.post(name, fields)",[action,args])


async def observe(page, revision):
    await page.wait_for_function("""n => {
        const status=TestLobby.status(); return status.failure || status.seen.length>=n;
    }""",arg=revision,timeout=75000)
    status=await page.evaluate("TestLobby.status()")
    require(not status["failure"] and status["seen"]==EXPECTED[:revision],"unexpected_event_order")
    state=await page.evaluate("EditorFixture.inspect()")
    check_state(state,revision,EXPECTED[revision-1]["x"])
    signals=await page.evaluate("EditorFixture.events().filter(e=>e.event==='revision_applied')")
    require(signals==[{"event":"revision_applied",**edit} for edit in EXPECTED[:revision]],"unexpected_native_signals")
    return {"seen":status["seen"],"state":state,"signals":signals}


def rpc_request(origin, ident, method):
    url=urlsplit(origin)
    require(url.hostname=="127.0.0.1" and url.scheme=="http","loopback_only")
    body={"jsonrpc":"2.0","id":ident,"method":method}
    if method=="tools/call":
        body["params"]={"name":TOOL,"arguments":{}}
    conn=HTTPConnection(url.hostname,url.port,timeout=45)
    try:
        conn.request("POST","/mcp",json.dumps(body),{"Content-Type":"application/json","Origin":origin})
        res=conn.getresponse()
        require(res.status==200,"rpc_transport_error")
        data=json.loads(res.read(8192))
        require(data["id"]==ident and data["jsonrpc"]=="2.0","rpc_id_mismatch")
        return data
    finally:
        conn.close()


async def test_tools(page, origin, report):
    async def rpc(ident,method):
        return await asyncio.to_thread(rpc_request,origin,ident,method)
    async def calls():
        return await page.evaluate("EditorFixture.events().filter(e=>e.event==='reply'&&e.tool==='scene_get_current').length")
    before=await calls()
    off=await rpc(1,"tools/call")
    require(off["error"]["code"]==-32001 and await calls()==before,"tools_should_be_off")
    require((await post(page,"opt",enabled=True))["ok"],"opt_in_failed")
    listed=await rpc(2,"tools/list")
    [tool]=listed["result"]["tools"]
    require(tool["name"]==TOOL and tool["annotations"]["readOnlyHint"],"invalid_tool_list")
    result=await rpc(3,"tools/call")
    scene=result["result"]["structuredContent"]
    require(scene=={"path":SCENE["scene"],"root_type":SCENE["root_type"],"root_name":SCENE["root_name"]}
            and json.loads(result["result"]["content"][0]["text"])==scene,"unexpected_rpc_scene")
    await page.wait_for_function("() => TestLobby.status().toolsRead===1",timeout=5000)
    require(await calls()==before+1,"missing_native_reply")
    require((await post(page,"opt",enabled=False))["ok"],"opt_out_failed")
    revoked=await rpc(4,"tools/call")
    require(revoked["error"]["code"]==-32001 and await calls()==before+1,"revocation_failed")
    report.record("editor-mcp",off=off,listed=listed,called=result,revoked=revoked,native_replies=1)


async def exercise(browsers, pages, origins, report):
    for seat in SEATS:
        await open_editor(browsers[seat],seat,origins[seat],pages,report)
    owner,peer=(pages[s] for s in SEATS)
    async def both(n, label=None):
        observed=await asyncio.gather(*(observe(pages[s],n) for s in SEATS))
        report.record(label or "observed-"+str(n),**dict(zip(SEATS,observed)))
    first=dict(id="move-a",base=0,x=220)
    require(await post(owner,"edit",**first)=={"ok":True,"revision":1,"duplicate":False},"first_edit")
    await both(1)
    for seat in SEATS:
        await report.shot(pages[seat],"moved-"+seat)
    stale=await post(peer,"edit",id="move-b",base=0,x=420)
    require(stale=={"ok":False,"error":"revision_conflict"},"stale_edit_accepted")
    require(await post(peer,"edit",id="move-b",base=1,x=420)=={"ok":True,"revision":2,"duplicate":False},"second_edit")
    await both(2)
    duplicate=await post(owner,"edit",**first)
    require(duplicate=={"ok":True,"revision":1,"duplicate":True},"duplicate_changed_state")
    report.record("stale-and-duplicate",stale=stale,duplicate=duplicate)
    await test_tools(owner,origins["owner"],report)
    await both(2, "unchanged-after-retry-and-inspection")
    for seat in SEATS:
        await report.shot(pages[seat],"final-"+seat)
    await peer.evaluate("TestLobby.leave()")
    await peer.context.close()
    report.record("peer-disconnected")
    await open_editor(browsers["peer"],"peer",origins["peer"],pages,report,recovered=True)
    recovered=await observe(pages["peer"],2)
    await report.shot(pages["peer"],"replayed-peer")
    report.record("restored-from-journal",**recovered)
    denied=await post(pages["peer"],"checkpoint",revision=2)
    require(denied=={"ok":False,"error":"owner_only"},"unexpected_checkpoint_access")
    final=await observe(owner,2)
    accepted=await post(owner,"checkpoint",revision=2)
    require(accepted["ok"] and accepted["x"]==final["state"]["x"] and accepted["scene_bytes_verified"],"checkpoint_failed")
    report.record("local-git-checkpoint",denied=denied,accepted=accepted)


async def run(args, report):
    with transient_workspace(HERE) as folder, ExitStack() as stack:
        scratch=Path(folder)
        binaries=engine_files(args.archive,scratch)
        repo=Workspace(scratch/"project",args.bridge/"project")
        lobby=Lobby(repo)
        report.record("fixture",base=repo.base,editor={n[1:]:digest(f) for n,f in binaries.items()},
                      files=sorted(repo.files))
        origins={s:stack.enter_context(serve(lobby,s,args.bridge,binaries,report.log,WorkletAccess())) for s in SEATS}
        stack.callback(lobby.stop)
        async with async_playwright() as pw:
            browsers, pages = {}, {}
            env = {k:v for k,v in os.environ.items() if k.upper() in
                   {"PATH","WINDIR","SYSTEMROOT","PATHEXT","COMSPEC","TMP","TEMP","TMPDIR","LANG","LD_LIBRARY_PATH"}}
            env["HOME"]=folder
            env["XDG_CONFIG_HOME"]=folder
            env["XDG_CACHE_HOME"]=folder
            try:
                for seat in SEATS:
                    browsers[seat]=await pw.chromium.launch(headless=True,env=env,args=[
                        "--enable-webgl","--use-gl=angle","--use-angle=swiftshader","--enable-unsafe-swiftshader",
                        "--disable-background-networking","--disable-background-timer-throttling",
                        "--disable-renderer-backgrounding","--disable-dev-shm-usage",
                        "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
                        "--proxy-server=http://127.0.0.1:9","--proxy-bypass-list=127.0.0.1"])
                report.record("two-browser-processes",chromium=browsers["owner"].version)
                await asyncio.wait_for(exercise(browsers,pages,origins,report),900)
                require(lobby.edits==EXPECTED and not lobby.opted and not lobby.pending,"unexpected_lobby_state")
            except Exception:
                await asyncio.gather(*(report.diagnose(s,p) for s,p in pages.items() if not p.is_closed()))
                raise
            finally:
                lobby.stop()
                await asyncio.gather(*(b.close() for b in browsers.values()),return_exceptions=True)


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--archive",type=Path,required=True)
    parser.add_argument("--bridge",type=Path,default=HERE.parent/"engine-bridge")
    parser.add_argument("--out",type=Path,default=HERE/"artifacts")
    args=parser.parse_args()
    report=Report(args.out)
    try:
        asyncio.run(run(args,report))
    except Exception as exc:
        report.data.update(status="failed",finished=now())
        detail=str(exc) if isinstance(exc,Refusal) else clean(str(exc).splitlines()[0]) if str(exc) else "timeout"
        report.record("failed",error=type(exc).__name__,detail=detail)
        print(type(exc).__name__,detail,flush=True)
        return 1
    lines=report.logfile.read_text(encoding="utf8")
    for seat,expected in (("owner",1),("peer",2)):
        for kind in ("audio","audio.position"):
            require(lines.count(f"{seat} accepted module /blazium.editor.{kind}.worklet.js")==expected,"worklet_requests")
    require("page error:" not in lines,"browser_error")
    report.data.update(status="passed",finished=now())
    report.record("passed")
    return 0


if __name__=="__main__":
    raise SystemExit(main())
