"""Record a scene with Movie Maker, stop from the editor and verify every AVI index entry."""
import os
from pathlib import Path
import struct
import subprocess
import tempfile

from PIL import Image


def record(editor, root, avi):
    plugin = root / "addons" / "test"
    plugin.mkdir(parents=True)
    (root / "project.godot").write_text(f'''config_version=5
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
    (root / "main.tscn").write_text('''[gd_scene load_steps=2 format=3]
[ext_resource type="Script" path="res://main.gd" id="1"]
[node name="Movie" type="Node2D"]
script = ExtResource("1")
''')
    (root / "main.gd").write_text("""extends Node2D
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
    cmd = [str(editor), "--path", str(root), "--audio-driver", "Dummy",
           "--rendering-method", "gl_compatibility"]
    subprocess.run(cmd + ["--headless", "--import"], check=True, timeout=60)
    (plugin / "plugin.cfg").write_text('[plugin]\nname="Record"\ndescription="Test"\nauthor="QA"\nversion="1"\nscript="driver.gd"\n')
    (plugin / "driver.gd").write_text("""@tool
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
    with (root / "project.godot").open("a") as f:
        f.write('\n[editor_plugins]\nenabled=PackedStringArray("res://addons/test/plugin.cfg")\n')
    proc = subprocess.run(cmd + ["--editor"], stdout=subprocess.PIPE,
                          stderr=subprocess.STDOUT, timeout=95)
    if proc.returncode or b"EDITOR_STOP" not in proc.stdout:
        print(proc.stdout.decode(errors="replace")[-4000:])
        raise RuntimeError("The editor did not stop the recording cleanly")
    print("EDITOR_STOP")


def check_index(data):
    def u32(offset):
        return struct.unpack_from("<I", data, offset)[0]

    assert data[:4] == b"RIFF" and data[8:12] == b"AVI " and len(data) == u32(4) + 8
    movi = data.index(b"movi")
    idx = data.rindex(b"idx1")
    frames = u32(data.index(b"avih") + 24)
    assert movi + u32(movi - 4) == idx and idx + 8 + u32(idx + 4) == len(data)
    assert frames >= 45 and u32(idx + 4) == frames * 32
    cursor = movi + 4
    odd = 0
    for i in range(frames * 2):
        tag, _, offset, size = struct.unpack_from("<4sIII", data, idx + 8 + 16 * i)
        assert movi + offset == cursor, ("offset", i, offset, cursor - movi)
        assert tag == data[cursor:cursor + 4] == (b"00db", b"01wb")[i % 2], ("tag", i, tag)
        payload = u32(cursor + 4)
        assert size == payload, ("size", i, size, payload)
        odd += payload & 1
        cursor += 8 + payload + (payload & 1)
    assert cursor == idx and odd > 0
    print("AVI_BYTES", len(data), "ODD_PAYLOADS", odd, "PADDED_INDEX_ENTRIES", 0)
    return frames


def decode(avi, frames, output):
    raw = subprocess.check_output(["ffmpeg", "-v", "error", "-xerror", "-i", str(avi),
                                   "-map", "0:v:0", "-pix_fmt", "rgb24", "-f", "rawvideo", "-"],
                                  timeout=60)
    stride = 320 * 180 * 3
    assert len(raw) == frames * stride
    assert raw[:stride] != raw[-stride:]
    film = Image.new("RGB", (640, 180))
    for x, frame in enumerate((raw[:stride], raw[-stride:])):
        film.paste(Image.frombytes("RGB", (320, 180), frame), (320 * x, 0))
    film.save(output, "JPEG", quality=90)
    print("AVI_DECODED", frames, "frames", frames * 2, "index entries")


def main():
    if not __debug__:
        raise RuntimeError("Run without Python optimization to enable validation")
    editor = max((p for p in Path("editor").rglob("*") if p.is_file()
                  and p.name.lower().startswith("blaziumeditor")), key=lambda p: p.stat().st_size).resolve()
    editor.chmod(0o755)
    output = Path("movie-results")
    output.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        os.environ["HOME"] = tmp
        avi = work / "recording.avi"
        record(editor, work / "fixture", avi)
        decode(avi, check_index(avi.read_bytes()), output / "frames.jpg")


if __name__ == "__main__":
    main()
