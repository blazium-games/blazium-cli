import http.server, json, socket, ssl, sys, gzip
class S(http.server.ThreadingHTTPServer): address_family = socket.AF_INET6
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(s):
        b = s.rfile.read(int(s.headers.get('Content-Length') or 0))
        if s.headers.get('Content-Encoding') == 'gzip': b = gzip.decompress(b)
        open('got.jsonl', 'a').write(json.dumps({"path": s.path, "body": json.loads(b)}) + "\n")
        if s.path.endswith('/crashes'): code, a = 201, {"ok": True, "id": "x", "repeated": True, "uploads": {}}
        else: n = len(json.loads(b).get("events", [])); code, a = 202, {"ok": True, "count": n, "inserted": n, "rejected": []}
        a = json.dumps(a).encode(); s.send_response(code); s.send_header('Content-Type', 'application/json'); s.send_header('Content-Length', str(len(a))); s.end_headers(); s.wfile.write(a)
    def log_message(s, *a): pass
c = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); c.load_cert_chain('c.pem', 'k.pem')
v = S(('::', 443), H); v.socket = c.wrap_socket(v.socket, server_side=True); v.serve_forever()
