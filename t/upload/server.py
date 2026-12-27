# HTTPS receiver that reads slowly, so that the sender's network buffer gets full.
import socket, ssl, sys, threading, time
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); ctx.load_cert_chain("c.pem", "k.pem")
s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 16384); s.bind(("127.0.0.1", 8443)); s.listen(16)
def one(c):
    try:
        c = ctx.wrap_socket(c, server_side=True); b = b""
        while b"\r\n\r\n" not in b: b += c.recv(4096)
        h, r = b.split(b"\r\n\r\n", 1); n = [int(l.split(b":")[1]) for l in h.split(b"\r\n") if l.lower().startswith(b"content-length")][0]
        got = len(r); ok = r == b"\x07" * len(r)
        while got < n:
            d = c.recv(16384)
            if not d: break
            got += len(d); ok = ok and d == b"\x07" * len(d); time.sleep(0.002)
        a = f"{got} {ok}".encode(); c.sendall(b"HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s" % (len(a), a)); time.sleep(5); c.close()
    except Exception as e: print("server", type(e).__name__, e, flush=True)
while True: threading.Thread(target=one, args=(s.accept()[0],), daemon=True).start()
