# Only the games see the test name server. The runner keeps its own, or it loses its connection to GitHub.
sudo python3 dns.py & sleep 2
echo "nameserver 127.0.0.1" > resolv.test; sed 's/^hosts:.*/hosts: files dns/' /etc/nsswitch.conf > nsswitch.test
sudo --preserve-env=ASAN_OPTIONS,LSAN_OPTIONS,UBSAN_OPTIONS unshare -m bash -c 'mount --bind resolv.test /etc/resolv.conf && mount --bind nsswitch.test /etc/nsswitch.conf && exec sudo --preserve-env=ASAN_OPTIONS,LSAN_OPTIONS,UBSAN_OPTIONS -u runner python3 run.py "$@"' x "$@"
