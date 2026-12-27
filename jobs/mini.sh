editor; cdn blazium_host_release.zip; (cd t/mini; npm install --no-save --prefix . playwright-core@1.49.1 > /dev/null 2>&1)
node t/mini/start.test.mjs "$X" tpl/blazium_host_release.zip > out/mini.txt 2>&1; c=$?; cut -c1-400 out/mini.txt | head -150
grep -q '^\(ok\|FAILED\): ' out/mini.txt || exit
for w in WeChat:312 Douyin:313 TikTok:314; do p=${w%:*}
  if grep -q "^ok: $p" out/mini.txt; then r ${w#*:} PASS "$p: exports, starts, draws, reacts to a touch, module equal to the template"
  else r ${w#*:} FAIL "$p: $(sed -n "/^FAILED: $p/,/^\(ok\|FAILED: [^$(echo $p | cut -c1)]\)/p" out/mini.txt | grep -E 'ERROR|rror:|did not happen|export ended' | head -2 | tr '\n' ' ')"; fi; done
for t in 1025 1106; do pf $c $t "the three mini games start$([ $t = 1106 ] && echo '. Sound, saves, network and keyboard are not checked')" "a mini game does not export or start, see 312 to 314"; done
