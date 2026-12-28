"""One disposable synthetic scene. Only the runner assigns seats."""
from contextlib import contextmanager
import json
import os
import re
import subprocess
import threading
import time
import tempfile
from pathlib import Path

FILES = ("project.blazium", "main.tscn", "addons/fixture/plugin.cfg", "addons/fixture/fixture.gd")
SEATS = ("owner", "peer")
TOOL = "scene_get_current"
SCENE = {"scene": "res://main.tscn", "root_name": "SharedScene", "root_type": "Node2D"}
TOOL_INFO = {
    "name": TOOL, "description": "Read the active editor scene root and path.",
    "inputSchema": {"type": "object", "properties": {}, "additionalProperties": False},
    "annotations": {"readOnlyHint": True, "destructiveHint": False},
}


class Refusal(Exception):
    pass


def require(condition, reason):
    if not condition:
        raise Refusal(reason)


def integer(value, upper):
    return type(value) is int and 0 <= value <= upper


@contextmanager
def scratch(parent):
    tmp = tempfile.TemporaryDirectory(dir=parent)
    try:
        yield tmp.name
    finally:
        # A just-exited Git process can hold a Windows directory handle briefly.
        for attempt in range(10):
            try:
                tmp.cleanup()
                break
            except PermissionError:
                if os.name != "nt" or attempt == 9:
                    raise
                time.sleep(0.2)


class Workspace:
    """Create a fresh local repository and expose only selected committed fixture bytes."""
    def __init__(self, directory, fixture):
        self.root = Path(directory)
        self.root.mkdir()
        self.git("init", "-q", "-b", "main", "--template=")
        for name in FILES:
            source = Path(fixture) / name
            require(source.is_file() and not source.is_symlink() and source.stat().st_size < 32768, "bad_fixture")
            target = self.root / name
            target.parent.mkdir(exist_ok=True, parents=True)
            target.write_bytes(source.read_bytes())
        self.git("add", "--", *FILES)
        self.git("commit", "-q", "-m", "Seed synthetic scene")
        self.base = self.git("rev-parse", "HEAD").decode().strip()
        self.files = {n: self.git("show", self.base + ":" + n) for n in FILES}
        require(set(self.git("ls-tree", "-r", "--name-only", "HEAD").decode().splitlines()) == set(FILES), "unexpected_file")
        require(self.files["main.tscn"].count(b"position = Vector2(64, 112)") == 1, "unexpected_scene")

    def git(self, *args):
        env = {k:v for k,v in os.environ.items() if k.upper() in
               {"PATH", "SYSTEMROOT", "WINDIR", "COMSPEC", "PATHEXT", "TMPDIR", "TMP", "TEMP"}}
        env.update(GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull,
                   GIT_TERMINAL_PROMPT="0", GIT_ALLOW_PROTOCOL="", HOME=str(self.root))
        cmd = ["git", "-C", str(self.root), "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "user.name=Fixture", "-c", "user.email=fixture@loopback.invalid",
               "-c", "core.autocrlf=false", "-c", "commit.gpgSign=false", *args]
        result = subprocess.run(cmd, cwd=self.root.parent.parent, env=env, capture_output=True, timeout=15)
        require(result.returncode == 0, "local_git_failed")
        return result.stdout

    def checkpoint(self, x):
        require(integer(x, 640), "bad_coordinate")
        require(self.git("rev-parse", "HEAD").decode().strip() == self.base, "head_changed")
        require(not self.git("status", "--porcelain"), "dirty_tree")
        scene = self.files["main.tscn"].replace(b"position = Vector2(64, 112)", f"position = Vector2({x}, 112)".encode())
        (self.root / "main.tscn").write_bytes(scene)
        self.git("add", "--", "main.tscn")
        self.git("commit", "-q", "-m", "Checkpoint shared marker")
        head = self.git("rev-parse", "HEAD").decode().strip()
        require(head != self.base and self.git("rev-parse", "HEAD^").decode().strip() == self.base, "wrong_parent")
        require(self.git("diff", "--name-only", self.base, head).strip() == b"main.tscn", "wrong_files")
        require(self.git("show", head + ":main.tscn") == scene and not self.git("status", "--porcelain"), "wrong_bytes")
        return {"base":self.base, "commit":head, "x":x, "scene_bytes_verified":True}


class Lobby:
    def __init__(self, workspace):
        self.workspace = workspace
        self.lock = threading.Condition()
        self.edits = []
        self.receipts = {}
        self.sessions = {}
        self.ack = {}
        self.opted = set()
        self.pending = {}
        self.serial = 0
        self.closed = False

    def stop(self):
        with self.lock:
            self.closed = True
            self.lock.notify_all()

    def _active(self, seat, session):
        return not self.closed and seat in SEATS and type(session) is int and self.sessions.get(seat) == session

    def post(self, seat, action, body):
        with self.lock:
            require(not self.closed and seat in SEATS and type(body) is dict, "invalid_seat")
            if action == "join":
                require(body == {"schema": "blazium_" + TOOL}, "schema_unverified")
                self.sessions[seat] = self.sessions.get(seat, 0) + 1
                self.ack[seat] = 0
                self.opted.discard(seat)
                self.lock.notify_all()
                return {"session": self.sessions[seat], "head": len(self.edits)}
            require(self._active(seat, body.get("session")), "stale_session")
            data = {k:v for k,v in body.items() if k!="session"}
            if action == "edit":
                require(set(data)=={"id", "base", "x"} and isinstance(data["id"], str)
                        and re.fullmatch(r"[a-z0-9-]{1,32}",data["id"])
                        and integer(data["base"], 1000) and integer(data["x"], 640), "invalid_operation")
                key = (seat, data["id"])
                if key in self.receipts:
                    old, revision = self.receipts[key]
                    require(old == data, "retry_mismatch")
                    return {"revision":revision, "duplicate":True}
                require(len(self.edits) < 1000 and data["base"] == len(self.edits), "revision_conflict")
                require(self.ack[seat] == data["base"], "catch_up_first")
                revision = len(self.edits) + 1
                self.edits.append({"revision": revision, "x": data["x"]})
                self.receipts[key] = (data, revision)
                self.lock.notify_all()
                return {"revision":revision, "duplicate":False}
            if action == "ack":
                n = self.ack[seat] + 1
                require(n <= len(self.edits) and integer(data.get("revision"),1000)
                        and integer(data.get("x"),640) and data == self.edits[n-1], "bad_ack")
                self.ack[seat] = n
                return {"revision":n}
            if action == "checkpoint":
                require(seat == "owner", "owner_only")
                require(set(data)=={"revision"} and integer(data["revision"],1000)
                        and data["revision"] == len(self.edits) > 0
                        and all(self.ack.get(s)==len(self.edits) for s in SEATS), "unconfirmed_revision")
                return self.workspace.checkpoint(self.edits[-1]["x"])
            if action == "opt":
                require(set(data)=={"enabled"} and type(data["enabled"]) is bool, "bad_setting")
                (self.opted.add if data["enabled"] else self.opted.discard)(seat)
                if not data["enabled"]:
                    self.pending.pop(seat,None)
                self.lock.notify_all()
                return data
            if action == "answer":
                job = self.pending.get(seat)
                require(seat in self.opted and job and job["session"] == body["session"]
                        and set(data)=={"serial","scene"} and data["serial"] == job["serial"]
                        and data["scene"] == SCENE, "unexpected_result")
                scene = data["scene"]
                job["result"] = {"path":scene["scene"], "root_name":scene["root_name"], "root_type":scene["root_type"]}
                self.lock.notify_all()
                return {"received":True}
            raise Refusal("unsupported_action")

    def events(self, seat, session, after, last_rpc, timeout=2):
        """Wait for the next accepted revision or the sole allowed tool request."""
        def ready():
            return (not self._active(seat,session) or after < len(self.edits)
                    or self.pending.get(seat,{}).get("serial",0)>last_rpc)
        with self.lock:
            self.lock.wait_for(ready,timeout)
            require(self._active(seat,session), "stale_session")
            result = [{"type":"edit", **edit} for edit in self.edits[after:]]
            job = self.pending.get(seat)
            if job and job["session"] == session and job["serial"] > last_rpc and seat in self.opted:
                result.append({"type":"inspect","serial":job["serial"]})
            return result

    def rpc(self, seat, body, timeout=35):
        """JSON-RPC subset for this loopback test. The editor supplies the scene identity."""
        ident = body.get("id") if type(body) is dict else None
        def response(value):
            return {"jsonrpc":"2.0","id":ident,"result":value}
        def error(code, message):
            return {"jsonrpc":"2.0","id":ident,"error":{"code":code,"message":message}}
        with self.lock:
            if not integer(ident,1000) or body.get("jsonrpc") != "2.0":
                return error(-32600,"Invalid request")
            if self.closed or seat not in self.opted:
                return error(-32001,"Editor tools are off")
            if body.get("method") == "tools/list":
                return response({"tools":[TOOL_INFO]})
            if body.get("method") != "tools/call":
                return error(-32601, "Unknown method")
            if body.get("params") != {"name":TOOL,"arguments":{}}:
                return error(-32602,"Only the current scene may be read")
            if seat in self.pending:
                return error(-32002,"Call pending")
            self.serial += 1
            session = self.sessions[seat]
            job = self.pending[seat] = {"serial":self.serial, "session":session}
            self.lock.notify_all()
            try:
                def revoked():
                    return not self._active(seat,session) or seat not in self.opted or self.pending.get(seat) is not job
                self.lock.wait_for(lambda: revoked() or "result" in job, timeout)
                if revoked():
                    return error(-32001, "Editor access ended")
                if "result" not in job:
                    return error(-32003, "Editor timeout")
                data = job["result"]
                return response({"content":[{"type":"text","text":json.dumps(data)}],
                                 "structuredContent":data,"isError":False})
            finally:
                if self.pending.get(seat) is job:
                    del self.pending[seat]
