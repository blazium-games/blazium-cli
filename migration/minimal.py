from prepare import *
import soundfile as sf, numpy as np
BASE.mkdir()
EVIDENCE.mkdir()
editor,t=release('0.9.155',False)
os.environ.pop('GH_TOKEN',None)
p=BASE/'minimal'
p.mkdir()
sf.write(p/'silence.ogg',np.zeros(44100*8),44100,format='OGG',subtype='VORBIS')
(p/'main.gd').write_text(Path('migration/minimal.gd').read_text())
(p/'main.tscn').write_text('[gd_scene load_steps=2 format=3]\n[ext_resource type="Script" path="res://main.gd" id="1"]\n[node name="Probe" type="Node"]\nscript=ExtResource("1")\n')
(p/'project.godot').write_text('config_version=5\n[application]\nrun/main_scene="res://main.tscn"\n')
platform='Windows Desktop' if WIN else 'Linux'
(p/'export_presets.cfg').write_text(f'''[preset.0]
name="Smoke"
platform="{platform}"
runnable=true
export_filter="all_resources"
[preset.0.options]
custom_template/release="{Path(t).as_posix()}"
binary_format/architecture="x86_64"
application/modify_resources=false
debug/export_console_wrapper=0
''')
game=BASE/('game.exe' if WIN else 'game')
for args in [['--import'],['--export-release','Smoke',str(game)]]:
    sp.run([editor,'--headless','--path',p,*args],timeout=180,check=True)
game.chmod(0o755)
for n in range(3):
    for mode in ['idle','active','stop','drain']:
        log=EVIDENCE/f'{mode}-{n}.txt'
        cmd=[game,'--headless','--verbose','--log-file',log]
        proc=sp.run(cmd,env=dict(os.environ,MODE=mode),timeout=30,capture_output=True)
        text=log.read_text(errors='ignore')+'\n'+proc.stdout.decode(errors='ignore')+proc.stderr.decode(errors='ignore')
        assert not proc.returncode and f'MODE {mode} playing '+('false' if mode=='idle' else 'true') in text,text[-1000:]
        print('OBSERVED',mode,n,'audio_leak',('AudioStreamPlaybackOggVorbis:' in text),'resources',('resources still in use' in text))
