import http.server, socket, ssl, sys, threading, time
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self): self.send_response(200); self.send_header("Content-Length", "2"); self.end_headers(); self.wfile.write(b"ok")
    def log_message(self, *a): pass
class S6(http.server.ThreadingHTTPServer): address_family = socket.AF_INET6
class Q(http.server.ThreadingHTTPServer): pass
S6.handle_error = Q.handle_error = lambda *a: None
for port, name in (8443, "good"), (8444, "wronghost"), (8445, "unknown"):
    c = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); c.load_cert_chain(name + ".crt", name + ".key")
    for kind, address in (Q, "127.0.0.1"), (S6, "::1"):
        s = kind((address, port), H); s.socket = c.wrap_socket(s.socket, server_side=True, do_handshake_on_connect=False)
        threading.Thread(target=s.serve_forever, daemon=True).start()
print("servers ready", flush=True); time.sleep(3000)
