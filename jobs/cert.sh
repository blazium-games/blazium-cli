# HTTPS of the editor and of an exported game on a computer with a very large root certificate.
# Only for a GitHub machine: it changes the certificates that the computer trusts.
editor; cd t/cert; mkdir -p g
if [ "$RUNNER_OS" = Windows ]; then cdn windows_release_x86_64.exe; T=$(cygpath -m "$ROOT/tpl/windows_release_x86_64.exe"); P="Windows Desktop"; G=g/game.exe; else T=$(prog linux_release.x86_64.zip); P=Linux; G=g/game.x86_64; fi
printf '[preset.0]\nname="probe"\nplatform="%s"\nrunnable=true\nexport_filter="all_resources"\ninclude_filter=""\nexclude_filter=""\nexport_path=""\n[preset.0.options]\ncustom_template/release="%s"\nbinary_format/architecture="x86_64"\nbinary_format/embed_pck=false\napplication/modify_resources=false\n' "$P" "$T" > probe/export_presets.cfg
import probe; "$X" --headless --path probe --export-release probe "../$G" > ex.txt 2>&1; [ -f $G ] || { errs ex.txt; r 1166 ERROR "$RUNNER_OS: the test game was not exported"; exit; }
make() { python - $1 $2 > $1.cnf <<'P'
import sys
print("[req]\ndistinguished_name=d\nx509_extensions=x\nprompt=no\n[d]\nCN=Blazium size test %s\n[x]\nbasicConstraints=critical,CA:TRUE\nkeyUsage=critical,keyCertSign\nsubjectAltName=%s" % (sys.argv[1], ",".join("DNS:name-number-%04d.size-test.invalid" % i for i in range(int(sys.argv[2])))))
P
  openssl req -x509 -newkey rsa:2048 -nodes -days 30 -config $1.cnf -keyout $1.key -out $1.crt 2>/dev/null; echo "$1: $(openssl x509 -in $1.crt -outform DER | wc -c) bytes"; }
leaf() { printf 'subjectAltName=DNS:%s\n' $2 > l.ext; MSYS_NO_PATHCONV=1 openssl req -newkey rsa:2048 -nodes -subj /CN=$2 -keyout $1.key -out l.csr 2>/dev/null; openssl x509 -req -in l.csr -CA $3.crt -CAkey $3.key -CAcreateserial -days 20 -extfile l.ext -out $1.crt 2>/dev/null; }
make small 45; make large 70; make huge 200; make other 1; leaf good localhost large; leaf wronghost elsewhere.invalid large; leaf unknown localhost other
python serve.py & S=$!; sleep 3
if [ "$RUNNER_OS" = Windows ]; then
  powershell -NoProfile -Command 'Get-ChildItem Cert:\LocalMachine\Root | Where-Object { $_.RawData.Length -gt 2900 } | Remove-Item' # GitHub's computers have large ones of their own
  add() { MSYS_NO_PATHCONV=1 certutil -addstore -f Root $1.crt | tail -1; }
else add() { sudo cp $1.crt /usr/local/share/ca-certificates/$1.crt; sudo update-ca-certificates | head -2; }; fi
# look WHAT PROGRAM...: n_ok connections that worked, for the internet and for our own server. sure is empty when a wrong certificate was accepted.
look() { local w=$1; shift; timeout 200 "$@" < /dev/null > out.txt 2>&1; echo "-- $w"; grep -aE 'PROBE|saving the certificate|cannot be read' out.txt | cut -c1-200 | sort | uniq -c; c() { grep -acE "PROBE $1: $2" out.txt; }
  end=$(grep -ac 'PROBE end' out.txt); net=$(c internet 'connected, http 200'); own=$(c 'signed by the large root' 'connected, http 200'); no=$(( $(c 'wrong host name' refused) + $(c 'unknown certificate' refused) )); }
for w in editor game; do [ $w = editor ] && p=("$X" --headless --path probe) || p=("$G" --headless); eval "p_$w=(\"\${p[@]}\")"; done
add small; dead=; for w in editor game; do eval "look $w \"\${p_$w[@]}\""; [ "$end $net" = "1 2" ] || { tail -5 out.txt; dead="$dead $w"; }; done; [ -z "$dead" ] || { r 1166 ERROR "$RUNNER_OS: no HTTPS already without a large certificate:$dead"; kill $S; exit; }
for k in large huge; do echo "=== plus the $k one"; add $k; for w in editor game; do eval "look $w \"\${p_$w[@]}\""; [ "$net $own $no" = "2 2 4" ]; pf $? 1166 "$RUNNER_OS, $w: HTTPS works with a $k root certificate, wrong certificates are refused" "$RUNNER_OS, $w, with a $k root certificate: $net of 2 connections to the internet, $own of 2 to its own server, $no of 4 wrong certificates refused"; done; done
kill $S
