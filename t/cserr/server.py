import http.server, json, sys
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        with open(sys.argv[1], "a") as f: f.write(json.dumps({"path": self.path, "body": raw.decode()}) + "\n")
        try: n = len(json.loads(raw).get("errors", [])) or 1
        except Exception: n = 1
        out = json.dumps({"accepted": n, "rejected": []}).encode()
        self.send_response(202); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(out))); self.end_headers(); self.wfile.write(out)
    def log_message(self, *a): pass
http.server.ThreadingHTTPServer(("127.0.0.1", 8099), H).serve_forever()
