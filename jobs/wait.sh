editor; L=$(prog linux_release.x86_64.zip); cd t/wait
printf '[gd_scene load_steps=2 format=3]\n[ext_resource type="Script" path="res://main.gd" id="1"]\n[node name="Main" type="Node"]\nscript = ExtResource("1")\n' > game/main.tscn
printf '[preset.0]\nname="linux"\nplatform="Linux"\nrunnable=true\nexport_filter="all_resources"\nexport_path=""\n[preset.0.options]\ncustom_template/release="%s"\nbinary_format/architecture="x86_64"\n' "$L" > game/export_presets.cfg
mkdir -p ex; import game; timeout 120 "$X" --headless --path game > editor.txt 2>&1; timeout 300 "$X" --headless --path game --export-release linux "$PWD/ex/game" > ex.txt 2>&1; mv game moved; (cd ex; timeout 90 ./game --headless > ../exported.txt 2>&1)
bad=0; for n in editor exported; do echo "== $n"; grep -aE 'RESULT|rror' $n.txt | sort -u | head -20; grep -ao 'RESULT.*' $n.txt | tr -d '\r' | LC_ALL=C sort -u | diff - want.txt || bad=1; done
[ -s exported.txt ] || { errs ex.txt; exit; }
pf $bad 1056 "wait() and await() work in script methods, in the editor and in an exported game" "$(grep -aihE 'yield|attempt|rror' editor.txt exported.txt | grep 'call_method' | sort -u | head -1)"
