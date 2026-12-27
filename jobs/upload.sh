editor; cd t/upload; MSYS_NO_PATHCONV=1 openssl req -x509 -newkey rsa:2048 -nodes -keyout k.pem -out c.pem -days 2 -subj "/CN=localhost" 2>/dev/null
python server.py & P=$!; sleep 2; timeout 400 "$X" --headless --path g > log 2>&1; kill $P; grep -aE "UPLOAD|SCRIPT" log
grep -q "UPLOAD end" log || { r 994 FAIL "the upload test did not end in 400 seconds"; exit; }
n=$(grep -c FAILS log); [ $n = 0 ]; pf $? 994 "$RUNNER_OS: uploads of 60 KB to 3 MB over HTTPS arrive complete in all three modes" "$RUNNER_OS: $n of 12 uploads fail, first: $(grep FAILS log | head -1)"
