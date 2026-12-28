"""Two local HTTP origins, one fixed seat per origin, and no other services."""
from contextlib import contextmanager
from hashlib import sha256
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import re
import shutil
import threading
import zipfile

from lobby import Refusal, require


def digest(path):
    h = sha256()
    with path.open("rb") as src:
        for block in iter(lambda: src.read(1024*1024), b""):
            h.update(block)
    return h.hexdigest()


def engine_files(archive, scratch):
    allowed = re.compile(r"blazium\.editor(?:\.[a-z0-9_-]+)*\.(?:js|wasm)")
    files = {}
    if archive.is_dir():
        for f in archive.iterdir():
            if allowed.fullmatch(f.name) and f.is_file() and not f.is_symlink():
                files["/"+f.name] = f
    else:
        with zipfile.ZipFile(archive) as z:
            for info in z.infolist():
                if allowed.fullmatch(info.filename):
                    target = scratch / info.filename
                    require(not target.exists() and info.file_size < 1024**3, "invalid_editor_archive")
                    with z.open(info) as source, target.open("xb") as dest:
                        shutil.copyfileobj(source,dest,1024*1024)
                    files["/"+target.name] = target
    require({"/blazium.editor.js","/blazium.editor.wasm"} <= files.keys(), "missing_editor")
    with files["/blazium.editor.wasm"].open("rb") as source:
        require(source.read(8) == b"\x00asm\x01\x00\x00\x00", "invalid_wasm")
    return files


def handler(lobby, seat, assets, log, audio):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def start(self, status, mime, length=None):
            self.send_response(status)
            self.send_header("Content-Type",mime)
            if status==200 and self.path=="/engine-bridge/index.html":
                self.send_header("Set-Cookie",audio.issue(seat))
            self.send_header("Cache-Control","no-store")
            self.send_header("Cross-Origin-Opener-Policy","same-origin")
            self.send_header("Cross-Origin-Embedder-Policy","require-corp")
            self.send_header("Cross-Origin-Resource-Policy","same-origin")
            self.send_header("X-Content-Type-Options","nosniff")
            self.send_header("Content-Security-Policy",
                "default-src 'self'; connect-src 'self'; worker-src 'self' blob:; "
                "script-src 'self' blob: 'unsafe-eval'; img-src 'self' blob: data:; "
                "style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; object-src 'none'")
            if length is not None:
                self.send_header("Content-Length",str(length))
            self.end_headers()

        def send_data(self, data, mime="application/json", status=200):
            if type(data) is dict:
                data=json.dumps(data).encode()
            self.start(status,mime,len(data))
            self.wfile.write(data)

        def allowed(self, write=False):
            host = "127.0.0.1:"+str(self.server.server_port)
            return (self.headers.get("Host")==host and
                    self.headers.get("Origin") in (["http://"+host] if write else [None,"http://"+host]))

        def do_POST(self):
            if not self.allowed(True) or self.headers.get_content_type() != "application/json":
                return self.send_data({},status=403)
            try:
                size=int(self.headers.get("Content-Length","0"))
                require(0 < size <= 2048, "bad_request")
                body=json.loads(self.rfile.read(size))
                if self.path=="/mcp":
                    return self.send_data(lobby.rpc(seat,body))
                require(self.path.startswith("/room/"),"bad_request")
                result=lobby.post(seat,self.path[6:],body)
                log(f"{seat} accepted {self.path[6:]}")
                self.send_data({"ok":True,**result})
            except (Refusal, ValueError) as e:
                reason=str(e) if isinstance(e,Refusal) else "invalid_json"
                log(f"{seat} refused {reason}")
                self.send_data({"ok":False,"error":reason})

        def do_GET(self):
            if not self.allowed():
                return self.send_data({},status=403)
            try:
                stream=re.fullmatch(r"/events/([0-9]{1,6})",self.path)
                if stream:
                    return self.events(int(stream[1]))
                if self.path=="/favicon.ico":
                    return self.send_data(b"",status=204)
                if self.path.endswith(".worklet.js"):
                    if not audio.accepts(self.headers.get("Cookie","")):
                        return self.send_data({},status=404)
                    log(f"{seat} accepted module {self.path}")
                asset=assets.get(self.path)
                if asset is None:
                    log(f"{seat} missing resource {Path(self.path).suffix[:12]}")
                    return self.send_data({},status=404)
                mime={".wasm":"application/wasm",".js":"application/javascript",
                      ".html":"text/html; charset=utf-8"}.get(Path(self.path).suffix,"text/plain")
                if isinstance(asset,bytes):
                    return self.send_data(asset,mime)
                self.start(200,mime,asset.stat().st_size)
                with asset.open("rb") as src:
                    shutil.copyfileobj(src,self.wfile,256*1024)
            except (ConnectionError, TimeoutError, Refusal):
                return

        def events(self, session):
            self.start(200,"text/event-stream")
            self.connection.settimeout(10)
            self.wfile.write(b": connected\n\n")
            self.wfile.flush()
            after = lobby.ack.get(seat,0)
            last_rpc = 0
            while True:
                batch = lobby.events(seat,session,after,last_rpc)
                if not batch:
                    self.wfile.write(b": keepalive\n\n")
                for message in batch:
                    self.wfile.write(b"data: "+json.dumps(message).encode()+b"\n\n")
                    after = message.get("revision",after)
                    last_rpc = message.get("serial",last_rpc)
                self.wfile.flush()
    return Handler


@contextmanager
def serve(lobby, seat, bridge, binaries, log, audio):
    assets = dict(binaries)
    for name in ("index.html","bridge.js"):
        assets["/engine-bridge/"+name]=(bridge/name).read_bytes()
    for name, data in lobby.workspace.files.items():
        assets["/engine-bridge/project/"+name]=data
    server=ThreadingHTTPServer(("127.0.0.1",0),handler(lobby,seat,assets,log,audio))
    worker=threading.Thread(target=server.serve_forever,kwargs={"poll_interval":0.1},daemon=True)
    worker.start()
    try:
        yield "http://127.0.0.1:"+str(server.server_port)
    finally:
        server.shutdown()
        server.server_close()
        worker.join(2)
