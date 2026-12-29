"""Capture only the two synthetic report IDs. The game handles its own uploads."""
import http.client
import http.server
import json
import os
import pathlib
from contextlib import closing
import subprocess
import tempfile
import threading
import uuid

route = "/api/v1/public/crashes"
receipts = []


class TestEndpoint(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        size = int(self.headers.get("Content-Length", 0))
        if self.path != route or not 0 < size <= 1048576 or len(receipts) >= 2:
            self.send_error(400)
            return
        data = self.rfile.read(size)
        if b"linux-release-198" not in data:
            self.send_error(400)
            return
        headers = {key: self.headers[key] for key in ("Content-Type", "User-Agent", "X-App-Id", "X-Build-Id")}
        if headers["X-App-Id"] != "ee5fb7bf-cdcf-40cb-9aed-e3e4fe7083ed" or headers["X-Build-Id"] != "4c15d966-6fac-4c8a-be3a-5fff6f5a748f":
            self.send_error(400)
            return
        with closing(http.client.HTTPSConnection("api.blazium.online", timeout=20)) as upstream:
            upstream.request("POST", route, data, headers)
            response = upstream.getresponse()
            body = response.read()
            if response.status == 201:
                receipt = str(uuid.UUID(json.loads(body)["id"]))
                receipts.append(receipt)
                print("Marked test receipt", len(receipts), receipt, flush=True)
            self.send_response(response.status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)


if __name__ == "__main__":
    assert os.environ["GITHUB_RUN_ATTEMPT"] == "1"
    with http.server.HTTPServer(("127.0.0.1", 18653), TestEndpoint) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        for i in (1, 2):
            with tempfile.TemporaryDirectory() as home:
                for mode in ("crash", "send"):
                    game = subprocess.run(
                        ["out/lin.x86_64", "--headless", "--", mode],
                        env={"HOME": home, "PATH": "/usr/bin:/bin", "LANG": "C.UTF-8"},
                        stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=85)
                    assert b"0.9.198" in game.stdout and b"FRAME_TEST start" in game.stdout
                    dumps = list(pathlib.Path(home).rglob("*.dmp"))
                    if mode == "crash":
                        assert len(dumps) == 1 and dumps[0].stat().st_size > 65536
                        print("Marked test", i, "dump length", dumps[0].stat().st_size, flush=True)
                    else:
                        assert game.returncode == 0 and b"FRAME_TEST sent" in game.stdout and len(receipts) == i
                        print("Marked test", i, "sent", flush=True)
        server.shutdown()
    assert len(set(receipts)) == 2

