"""Single-run, private HTTPS trial of a synthetic project. No account or external Git access."""
from hashlib import sha256
from hmac import compare_digest
from pathlib import Path
from tempfile import TemporaryDirectory
from threading import Lock, Timer
import gzip
import json
import os
import re
import secrets
import shutil
import time
import zipfile

from lobby import Lobby, Refusal, SEATS, Workspace, require
from server import engine_files, digest

ARCHIVE = "9a54850ae0460fed8aa830ed610baf025bc47859469b22d446a5ec580bfc32dc"
HASHES = {
    "/blazium.editor.wasm":"a4260ce9e3185bc8c28d7af20c63e24051ef7e1846f63ba36ffe68b4fcaeceda",
    "/blazium.editor.js":"bc5aba163ec274abf1fd78b3f59259ecda11560ffc41d7e345bd2155563437db",
    "/blazium.editor.audio.position.worklet.js":"9563a71ccf01e408b2ca37f5a0c9945a49f03c24971c3c7b88bc0c8f047a74a9",
    "/blazium.editor.audio.worklet.js":"5b476a9c9ce642c0ee4256436d1bc31d9c38f868aca0f9a8e2a57c18d2dec2a3",
}
COMMON = [
    ("Cache-Control","private, no-store, no-transform"),
    ("Referrer-Policy","no-referrer"),
    ("Cross-Origin-Opener-Policy","same-origin"),
    ("Cross-Origin-Embedder-Policy","require-corp"),
    ("Cross-Origin-Resource-Policy","same-origin"),
    ("X-Content-Type-Options","nosniff"),
    ("Content-Security-Policy","default-src 'none'; connect-src 'self'; worker-src 'self' blob:; "
     "script-src 'self' blob: 'unsafe-eval'; img-src 'self' blob: data:; "
     "style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"),
]

def chunks(file):
    with file.open("rb") as src:
        while data := src.read(262144):
            yield data

def verified_editor(stream, folder):
    archive = folder / "input.zip"
    with archive.open("xb") as dest:
        remaining = 55877254
        while remaining:
            data = stream.read(min(remaining, 262144))
            require(bool(data), "empty")
            remaining -= len(data)
            dest.write(data)
    require(digest(archive)==ARCHIVE, "wrong_bundle")
    target = folder / "editor.zip"
    with zipfile.ZipFile(archive) as outer, target.open("xb") as dest:
        entry, = outer.infolist()
        require(entry.filename.endswith(".zip") and entry.file_size < 70000000, "wrong_input")
        with outer.open(entry) as source:
            shutil.copyfileobj(source,dest,262144)
    files = engine_files(target,folder)
    require({k:digest(v) for k,v in files.items()} == HASHES, "wrong_build")
    wasm = folder / "editor.gz"
    with files["/blazium.editor.wasm"].open("rb") as src, gzip.open(wasm,"xb",compresslevel=3) as dest:
        shutil.copyfileobj(src,dest,262144)
    files["/blazium.editor.wasm"] = wasm
    return files

class WorkletAccess:
    def __init__(self):
        self.lock = Lock()
        self.tickets = {}

    def issue(self,seat):
        require(seat in SEATS,"invalid_seat")
        token=secrets.token_hex(32)
        with self.lock:
            self.tickets[seat]=(sha256(token.encode()).hexdigest(),time.time()+240)
        return "__Host-EditorAudio="+token+"; Path=/; Max-Age=240; Secure; HttpOnly; SameSite=Strict"

    def accepts(self,cookie):
        for field in cookie.split(";"):
            match=re.fullmatch(r"__Host-EditorAudio=([a-f0-9]{64})",field.strip())
            if match:
                ticket=sha256(match[1].encode()).hexdigest()
                with self.lock:
                    return any(compare_digest(ticket,code) and time.time()<until for code,until in self.tickets.values())
        return False

class Trial:
    def __init__(self, folder, settings):
        self.folder = folder
        self.host = settings["TEST_HOST"]
        require(bool(re.fullmatch(r"[a-z0-9-]+\.[a-z0-9.-]+",self.host)), "domain")
        self.end = int(settings["TEST_DEADLINE"])
        require(self.end <= time.time()+3600, "deadline")
        self.permits = {k:settings["TEST_"+k.upper()] for k in (*SEATS,"upload")}
        require(len(set(self.permits.values()))==3 and all(re.fullmatch("[a-f0-9]{64}",v)
                for v in self.permits.values()),"test_permits")
        self.lock = Lock()
        self.ready = self.received = False
        self.remaining = 320*1024*1024
        self.requests = 500
        self.bridge = Path(__file__).resolve().parent.parent / "engine-bridge"
        self.room = Lobby(Workspace(folder/"project", self.bridge/"project"))
        self.assets = {"/engine-bridge/project/"+name:data for name,data in self.room.workspace.files.items()}
        self.assets["/engine-bridge/index.html"] = (self.bridge/"index.html").read_bytes()
        self.assets["/engine-bridge/bridge.js"] = (self.bridge/"bridge.js").read_bytes().replace(
            b"if (!['localhost', '127.0.0.1', '[::1]'].includes(location.hostname))",
            b"if (location.origin !== 'https://"+self.host.encode()+b"')")
        require(b"loopback_required" in self.assets["/engine-bridge/bridge.js"] and
                self.host.encode() in self.assets["/engine-bridge/bridge.js"], "origin")
        self.streams = set()
        self.audio = WorkletAccess()
        shutdown = Timer(max(0,self.end-time.time()), self.room.stop)
        shutdown.daemon = True
        shutdown.start()

    def authorize(self, env):
        if time.time()>=self.end or self.room.closed or env.get("HTTP_HOST")!=self.host:
            return
        method = env["REQUEST_METHOD"]
        origin = "https://"+self.host
        if env.get("HTTP_ORIGIN") not in ([origin] if method=="POST" else [origin,None]):
            return
        # AudioWorklet fetches run outside the main page's request headers.
        # A browser gets a brief same-origin ticket for these two static files
        # only. It never conveys room access, the upload grant or the seat.
        if method=="GET" and env["PATH_INFO"] in HASHES and env["PATH_INFO"].endswith(".worklet.js"):
            if self.audio.accepts(env.get("HTTP_COOKIE","")):
                return "audio"
            return
        value = env.get("HTTP_AUTHORIZATION","")
        if not re.fullmatch(r"Bearer [a-f0-9]{64}",value):
            return
        supplied = sha256(value[7:].encode()).hexdigest()
        for seat, allowed in self.permits.items():
            if compare_digest(allowed,supplied):
                return seat

    def reserve(self, count):
        with self.lock:
            require(self.requests>0 and 0 <= count <= self.remaining, "limit")
            self.remaining -= count
            self.requests -= 1

    def events(self, seat, session):
        key = seat,session
        with self.lock:
            require(key not in self.streams and not any(s==seat and n>session for s,n in self.streams),"duplicate")
            self.streams.add(key)
        try:
            yield b": open\n\n"
            after,serial = self.room.ack.get(seat,0),0
            while time.time()<self.end:
                batch=self.room.events(seat,session,after,serial)
                if not batch:
                    yield b": keepalive\n\n"
                for event in batch:
                    yield b"data: "+json.dumps(event).encode()+b"\n\n"
                    after,serial=event.get("revision",after),event.get("serial",serial)
        except Refusal:
            return
        finally:
            with self.lock:
                self.streams.discard(key)
            with self.room.lock:
                if self.room.sessions.get(seat)==session:
                    self.room.opted.discard(seat)
                    self.room.pending.pop(seat,None)
                    self.room.lock.notify_all()

    def __call__(self,env,send):
        def emit(data=b"",status="200 OK",mime="application/json",extra=()):
            if isinstance(data,dict):
                data=json.dumps(data).encode()
            send(status, COMMON+list(extra)+[("Content-Type",mime),("Content-Length",str(len(data)))])
            return [data]
        def denied():
            return emit(status="404 Not Found")
        path, method = env["PATH_INFO"], env["REQUEST_METHOD"]
        if method=="GET" and path=="/ready":
            return emit(b"ok",mime="text/plain")
        seat = self.authorize(env)
        if not seat or env.get("QUERY_STRING"):
            return denied()
        try:
            self.reserve(4096)
            if seat=="upload":
                if path!="/editor" or method!="POST" or env.get("CONTENT_LENGTH")!="55877254":
                    return denied()
                with self.lock:
                    if self.received:
                        return denied()
                    self.received = True
                files=verified_editor(env["wsgi.input"],self.folder)
                self.assets.update(files)
                self.ready = True
                return emit({"ok":True,"verified":len(files)})
            if not self.ready:
                return denied()
            if method=="GET":
                stream=re.fullmatch(r"/events/([1-9][0-9]?)",path)
                if stream and self.room.sessions.get(seat)==int(stream[1]):
                    send("200 OK",COMMON+[("Content-Type","text/event-stream"),("X-Accel-Buffering","no")])
                    return self.events(seat,int(stream[1]))
                item=self.assets.get(path)
                if item is None:
                    return denied()
                mime={".wasm":"application/wasm",".js":"application/javascript",".html":"text/html; charset=utf-8"}.get(Path(path).suffix,"text/plain")
                if type(item) is bytes:
                    self.reserve(len(item))
                    if path=="/engine-bridge/index.html" and seat in SEATS:
                        value=self.audio.issue(seat)
                        return emit(item,mime=mime,extra=[("Set-Cookie",value)])
                    return emit(item,mime=mime)
                size=item.stat().st_size
                self.reserve(size)
                extra=[]
                if path.endswith(".wasm"):
                    if "gzip" not in env.get("HTTP_ACCEPT_ENCODING",""):
                        return denied()
                    extra=[("Content-Encoding","gzip")]
                send("200 OK",COMMON+[("Content-Type",mime),("Content-Length",str(size))]+extra)
                return chunks(item)
            if method!="POST" or env.get("CONTENT_TYPE")!="application/json":
                return denied()
            size=int(env.get("CONTENT_LENGTH","0"))
            if not 0<size<=2048:
                return denied()
            req=json.loads(env["wsgi.input"].read(size))
            if path=="/mcp":
                return emit(self.room.rpc(seat,req))
            if not path.startswith("/room/"):
                return denied()
            action=path[6:]
            if action=="finish" and seat=="owner" and req=={"stop":True}:
                self.room.stop()
                return emit({"stopped":True,"remaining":self.remaining})
            if action=="opt" and isinstance(req,dict) and req.get("enabled") is True:
                require(type(req.get("session")) is int and (seat,req["session"]) in self.streams,"offline")
            try:
                return emit({"ok":True,**self.room.post(seat,action,req)})
            except Refusal as exc:
                return emit({"ok":False,"error":str(exc)})
        except (ValueError,Refusal,RecursionError,zipfile.BadZipFile,OSError):
            return denied()

def application():
    directory = TemporaryDirectory()
    app = Trial(Path(directory.name),os.environ)
    app.scratch = directory
    return app
