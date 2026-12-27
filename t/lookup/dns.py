# Name server for the test: d<ms>.slow.test is answered after <ms>, never.slow.test is not answered.
import re, socket, struct, threading, time
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.bind(("127.0.0.1", 53))
def answer(q, who):
    i, labels = 12, []
    while q[i]: labels.append(q[i + 1:i + 1 + q[i]].decode("latin1").lower()); i += q[i] + 1
    kind = struct.unpack(">H", q[i + 1:i + 3])[0]; name = ".".join(labels)
    m = re.search(r"d(\d+)\.slow\.test$", name)
    if name.endswith("never.slow.test"): return
    if m: time.sleep(int(m[1]) / 1000)
    found = bool(m) and kind == 1
    head = q[:2] + struct.pack(">HHHHH", 0x8580 if m else 0x8583, 1, int(found), 0, 0)
    s.sendto(head + q[12:i + 5] + (b"\xc0\x0c" + struct.pack(">HHIH", 1, 1, 0, 4) + bytes([127, 0, 0, 9]) if found else b""), who)
while True:
    try: q, who = s.recvfrom(2048)
    except OSError: continue
    threading.Thread(target=answer, args=(q, who), daemon=True).start()
