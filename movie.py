import sys,subprocess as sp,socket,base64,struct,io,os
from pathlib import Path
from PIL import Image
root=Path.cwd()/"fixture"
plugin=root/"addons"/"test"
plugin.mkdir(parents=True)
avi=root.parent/"test.avi"
exe=sys.argv[1]
(root/"project.godot").write_text(f'''config_version=5
[application]
config/name="Recording test"
run/main_scene="res://main.tscn"
[display]
window/size/viewport_width=320
window/size/viewport_height=180
[editor]
movie_writer/movie_file="{avi}"
movie_writer/fps=12
[rendering]
renderer/rendering_method="gl_compatibility"
''')
(root/"main.tscn").write_text('''[gd_scene load_steps=2 format=3]
[ext_resource type="Script" path="res://main.gd" id="1"]
[node name="Movie" type="Node2D"]
script = ExtResource("1")
''')
(root/"main.gd").write_text("""extends Node2D
var n := 0
func _process(_dt):
    n += 1
    queue_redraw()
    if n == 48:
        var f = FileAccess.open("res://stop.flag", FileAccess.WRITE)
        f.store_line("ready")
func _draw():
    draw_rect(Rect2(0,0,320,180),Color("#0d2845"))
    draw_circle(Vector2(30+n%260,90),20,Color("#35ebcb"))
    draw_string(ThemeDB.fallback_font,Vector2(18,36),"Recording frame %d" % n,HORIZONTAL_ALIGNMENT_LEFT,-1,18)
""")
(root/"irc.gd").write_text("""extends SceneTree
var irc = IRCClient.new()
func _initialize():
    irc.enable_sasl_plain("Tést玩家", "sample🌊")
    irc.connect_to_server("127.0.0.1", int(OS.get_environment("PORT")), false, "local", "local", "Example")
func _process(_dt):
    irc.poll()
    return Time.get_ticks_msec() > 12000
""")
def irc():
    with socket.socket() as server:
        server.bind(("127.0.0.1",0))
        server.listen()
        server.settimeout(10)
        with sp.Popen([exe,"--headless","--path",root,"--script","res://irc.gd"],env=dict(os.environ,PORT=str(server.getsockname()[1]))) as game:
            conn,_=server.accept()
            with conn:
                conn.settimeout(8)
                stream=conn.makefile("rb")
                for i in range(15):
                    line=stream.readline(1024).strip()
                    print("Loopback",line.split(b" ",1)[0])
                    if line.startswith(b"CAP LS"): conn.sendall(b":test CAP * LS :sasl\r\n")
                    elif line.startswith(b"CAP REQ"):conn.sendall(b":test CAP * ACK :sasl\r\n")
                    elif line==b"AUTHENTICATE PLAIN":conn.sendall(b"AUTHENTICATE +\r\n")
                    elif line.startswith(b"AUTHENTICATE "):
                        raw=base64.b64decode(line.split()[1],validate=True)
                        assert raw=="Tést玩家\0Tést玩家\0sample🌊".encode()
                        print("IRC_PASS UTF8 bytes",len(raw),"separators",raw.count(b"\0"))
                        conn.sendall(b":test 903 local :success\r\n")
                        return
                    elif not line:break
                raise AssertionError("No authentication")
def movie():
    cmd=[exe,"--path",root,"--audio-driver","Dummy","--rendering-method","gl_compatibility"]
    sp.run(cmd+["--headless","--import"],timeout=60,check=True)
    (plugin/"plugin.cfg").write_text('[plugin]\nname="Record"\ndescription="Test"\nauthor="QA"\nversion="1"\nscript="driver.gd"\n')
    (plugin/"driver.gd").write_text("""@tool
extends EditorPlugin
func _enter_tree():
    call_deferred("record")
func record():
    await get_tree().create_timer(2).timeout
    EditorInterface.movie_maker_enabled = true
    EditorInterface.play_main_scene()
    for i in 200:
        await get_tree().create_timer(0.2).timeout
        if FileAccess.file_exists("res://stop.flag"):
            print("EDITOR_STOP")
            EditorInterface.stop_playing_scene()
            await get_tree().create_timer(1).timeout
            get_tree().quit()
            return
    get_tree().quit(2)
""")
    with (root/"project.godot").open("a") as f:f.write('\n[editor_plugins]\nenabled=PackedStringArray("res://addons/test/plugin.cfg")\n')
    proc=sp.run(cmd+["--editor"],stdout=sp.PIPE,stderr=sp.STDOUT,timeout=95)
    for l in proc.stdout.decode(errors="replace").splitlines():
        if any(w in l for w in ["ERROR","EDITOR_STOP","Movie","AVI","movie","Recording","frame"]):print(l[:220])
    assert proc.returncode==0 and b"EDITOR_STOP" in proc.stdout
    data=avi.read_bytes()
    def u(i):return struct.unpack_from("<I",data,i)[0]
    movi=data.index(b"movi")
    idx=data.rindex(b"idx1")
    frames=u(data.index(b"avih")+24)
    print("AVI",len(data),u(4)+8,movi,idx,u(movi-4),u(idx+4),frames)
    assert data[:4]==b"RIFF" and data[8:12]==b"AVI " and len(data)==u(4)+8
    assert movi+u(movi-4)==idx and idx+8+u(idx+4)==len(data)
    assert frames>=45 and u(idx+4)==frames*32
    mismatches=0
    cursor=movi+4
    odd=0
    for i in range(frames*2):
        tag,flags,offset,size=struct.unpack_from("<4sIII",data,idx+8+16*i)
        pos=movi+offset
        assert pos==cursor
        assert tag==data[pos:pos+4] and tag==[b"00db",b"01wb"][i%2]
        cursor+=8+u(pos+4)+(u(pos+4)&1)
        odd+=u(pos+4)&1
        if size!=u(pos+4):
            if not mismatches: print("INDEX_MISMATCH",i,tag,size,u(pos+4))
            assert size==u(pos+4)+1 and u(pos+4)%2==1 and tag==b"00db"
            mismatches+=1
    assert cursor==idx and odd>0
    print("ODD_PAYLOADS",odd,"PADDED_INDEX_ENTRIES",mismatches)
    decoded=sp.check_output(["ffmpeg","-v","error","-xerror","-i",avi,"-map","0:v:0","-pix_fmt","rgb24","-f","rawvideo","-"])
    stride=320*180*3
    assert len(decoded)==frames*stride
    film=Image.new("RGB",(640,180))
    for x,i in enumerate([0,frames-1]):film.paste(Image.frombytes("RGB",(320,180),decoded[i*stride:(i+1)*stride]),(320*x,0))
    assert decoded[:stride]!=decoded[-stride:]
    f=io.BytesIO()
    film.save(f,"JPEG",quality=90)
    code=base64.b64encode(f.getvalue()).decode()
    for start in range(0,len(code),3000):print("SHOT",code[start:start+3000])
    print("AVI_DECODED",frames,"frames",frames*2,"index entries")
    assert mismatches==0
import traceback
failed=False
for test in [irc,movie]:
    try:test()
    except Exception:
        failed=True
        traceback.print_exc()
sys.exit(failed)
