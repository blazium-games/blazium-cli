"""Exercise the shipped library with synthetic messages and a disposable HTTP receiver."""
import hashlib
import json
import os
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
import socket
import subprocess
import sys
from threading import Thread

proof = Path(sys.argv[1])
mode = sys.argv[2]
assert mode in ("old", "fixed")
assert os.getuid() != 0 and {name for _, name in socket.if_nameindex()} == {"lo"}
marker = Path.cwd() / "normal-session"
requests = []
summary = []
phase = ""
seed = ""


class Replies(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        payload = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        info = {
            "route": self.path,
            "expected_body": ("Synthetic offline menu feedback " + seed).encode() in payload,
            "key": self.headers.get("Idempotency-Key", ""),
            "guest": not self.headers.get("Authorization"),
            "ready": marker.exists(),
        }
        requests.append(info)
        if phase.startswith("seed"):
            # Lose the connection after receiving the request, before any response.
            self.close_connection = True
            self.connection.shutdown(socket.SHUT_RDWR)
            return
        data = b'{"success":true,"data":{"bug_uid":"local-example","status":"open"}}'
        self.send_response(201)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)


server = HTTPServer(("127.0.0.1", 0), Replies)
Thread(target=server.serve_forever, daemon=True).start()
url = f"http://127.0.0.1:{server.server_port}"
env = dict(os.environ, BLAZIUM_API_URL=url + "/api/v1", BLAZIUM_LOGIN_URL=url,
           EXPECTED_MODE=mode, EVIDENCE=str(proof), RELEASE_MARKER=str(marker))
editor = str(Path.cwd() / "engine")


def run(name, scenario="silent"):
    global phase, seed
    phase = name
    if name.startswith("seed"):
        seed = name
    marker.unlink(missing_ok=True)
    requests.clear()
    process_env = env.copy()
    if name in ("school", "old-school", "delete-running"):
        process_env["BLAZIUM_SCHOOL_PROJECT"] = "1"
    if name == "child":
        process_env["BLAZIUM_CHILD_SESSION"] = "1"
    print("Running", name, flush=True)
    run_args = [editor, "--rendering-method", "gl_compatibility", "--audio-driver", "Dummy",
                "--max-fps", "30", "--path", "project", "--script", "res://trial.gd", "--", name]
    p = subprocess.run(run_args, timeout=23, env=process_env, text=True, stdout=subprocess.PIPE,
                       stderr=subprocess.STDOUT)
    print(p.stdout, flush=True)
    assert p.returncode == 0 and "PASS " + name in p.stdout and "SCRIPT ERROR" not in p.stdout, name
    # A single SDK operation can retry an interrupted HTTP exchange. Neither
    # transport attempt during seeding gets an acknowledgement.
    assert all(req["route"] == "/api/v1/public/bugs" and req["expected_body"]
               and req["key"] and req["guest"] for req in requests), name
    keys = {req["key"] for req in requests}
    if scenario == "disconnect":
        assert len(keys) == 1, (name, len(requests))
    elif scenario == "retry":
        assert len(requests) == 1 and keys == original, (name, len(requests))
        if name == "switch":
            assert requests[0]["ready"], "retried before normal session"
    else:
        assert not requests, (name, len(requests))
    row = {"phase": name, "requests": len(requests), "result": scenario}
    if keys:
        row["report_id_fingerprint"] = hashlib.sha256(next(iter(keys)).encode()).hexdigest()[:16]
    print(json.dumps(row), flush=True)
    summary.append(row)
    (proof / "observations.json").write_text(json.dumps(summary, indent=2) + "\n")
    return keys


original = run("seed", "disconnect")
if mode == "old":
    run("old-school", "retry")
else:
    run("school")
    run("child")
    run("switch", "retry")
    run("empty")
    original = run("seed-restart", "disconnect")
    run("school")
    run("restart", "retry")
    run("empty")
    original = run("seed-delete", "disconnect")
    run("delete-running")
    run("empty")
    original = run("seed-deferred", "disconnect")
    run("delete-before")
    run("empty")
server.shutdown()
print("PASS", mode)
