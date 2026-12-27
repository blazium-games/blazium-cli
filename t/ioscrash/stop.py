# Stops the game for 8 seconds as soon as it writes a report: a very slow disk.
import glob, os, signal, subprocess, sys, time
folder, out = sys.argv[1:]
end = time.time() + 50; pid = 0
while time.time() < end:
    if not pid:
        # simctl names the process only after its end.
        m = subprocess.run(["pgrep", "-n", "-x", "IosCrash"], capture_output=True, text=True).stdout.strip()
        if m: pid = int(m)
        time.sleep(0.05); continue
    d = glob.glob(folder + "/*.dmp")
    if d:
        os.kill(pid, signal.SIGSTOP)
        print("stopped while writing" if open(d[0], "rb").read(4) != b"MDMP" else "stopped too late", os.path.getsize(d[0]), "bytes")
        time.sleep(8); os.kill(pid, signal.SIGCONT); sys.exit()
print("no report seen")
