import http.server,sys,json
n=0
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(s):
        global n
        l=s.headers.get('Content-Length'); b=b''
        if l: b=s.rfile.read(int(l))
        else:
            while True:
                k=int(s.rfile.readline().strip() or b'0',16)
                if not k: s.rfile.readline(); break
                b+=s.rfile.read(k); s.rfile.readline()
        n+=1; open(f'{sys.argv[1]}/up{n}.bin','wb').write(b)
        import re
        print('POST',s.path,len(b),re.findall(rb'name="([^"]+)"',b),b.count(b'MDMP'),flush=True)
        for part in b.split(b'Content-Disposition')[1:]:
            if b'name="log"' in part[:200]: print('log', 'complete' if b'last line before the end' in part else 'WITHOUT its last line', flush=True)
        s.send_response(201); s.send_header('Content-Type','application/json'); s.end_headers(); s.wfile.write(b'{"id":"x"}')
    def log_message(s,*a): pass
http.server.HTTPServer(('127.0.0.1',8099),H).serve_forever()
