package stores

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// el describes a manifest element: its name, attributes as name=value, and its children.
func el(name string, attrs string, kids ...*xmlNode) *xmlNode {
	n := &xmlNode{name: name, attrs: map[string]string{}, kids: kids}
	for _, a := range strings.Fields(attrs) {
		k, v, _ := strings.Cut(a, "=")
		n.attrs[k] = v
	}
	return n
}

func filter(names ...string) *xmlNode {
	n := el("intent-filter", "", el("action", "name=android.intent.action.MAIN"))
	for _, c := range names {
		n.kids = append(n.kids, el("category", "name="+c))
	}
	return n
}

// encodeBinary writes a manifest the way aapt2 stores it in an APK.
func encodeBinary(root *xmlNode, wide bool) []byte {
	le := binary.LittleEndian
	var pool []string
	id := func(s string) uint32 {
		i := slices.Index(pool, s)
		if i < 0 {
			i = len(pool)
			pool = append(pool, s)
		}
		return uint32(i)
	}
	u32 := func(b []byte, vs ...uint32) []byte {
		for _, v := range vs {
			b = le.AppendUint32(b, v)
		}
		return b
	}
	var body []byte
	var walk func(n *xmlNode)
	walk = func(n *xmlNode) {
		b := u32(nil, 0xffffffff, id(n.name))
		b = le.AppendUint16(b, 20)
		b = le.AppendUint16(b, 20)
		b = le.AppendUint16(b, uint16(len(n.attrs)))
		b = append(b, make([]byte, 6)...)
		for k, v := range n.attrs {
			kind, value := uint32(0x03), uint32(0)
			if num, err := strconv.Atoi(v); err == nil {
				kind, value = 0x10, uint32(num)
			} else if v == "true" || v == "false" {
				kind = 0x12
				if v == "true" {
					value = 0xffffffff
				}
			} else if strings.HasPrefix(v, "@") {
				kind, value = 0x01, 0x7f010000
			} else {
				value = id(v)
			}
			b = u32(b, 0xffffffff, id(k), 0xffffffff, 8|kind<<24, value)
		}
		body = u32(append(body, 0x02, 0x01, 16, 0), uint32(16+len(b)), 1, 0xffffffff)
		body = append(body, b...)
		for _, k := range n.kids {
			walk(k)
		}
		body = u32(append(body, 0x03, 0x01, 16, 0), 24, 1, 0xffffffff, 0xffffffff, id(n.name))
	}
	walk(root)
	var index, text []byte
	for _, s := range pool {
		index = u32(index, uint32(len(text)))
		if wide {
			units := utf16.Encode([]rune(s))
			text = le.AppendUint16(text, uint16(len(units)))
			for _, u := range units {
				text = le.AppendUint16(text, u)
			}
			text = append(text, 0, 0)
		} else {
			text = append(append(append(text, byte(len(s)), byte(len(s))), s...), 0)
		}
	}
	for len(text)%4 != 0 {
		text = append(text, 0)
	}
	flags := uint32(0x100)
	if wide {
		flags = 0
	}
	strs := u32([]byte{1, 0, 28, 0}, uint32(28+len(index)+len(text)), uint32(len(pool)), 0, flags, uint32(28+len(index)), 0)
	strs = append(append(strs, index...), text...)
	out := u32([]byte{3, 0, 8, 0}, uint32(8+len(strs)+len(body)))
	return append(append(out, strs...), body...)
}

func field(n int, value []byte) []byte {
	b := binary.AppendUvarint(nil, uint64(n<<3|2))
	return append(binary.AppendUvarint(b, uint64(len(value))), value...)
}

// encodeProto writes a manifest the way aapt2 stores it in an AAB.
func encodeProto(n *xmlNode) []byte {
	e := field(3, []byte(n.name))
	for k, v := range n.attrs {
		a := append(field(2, []byte(k)), field(3, []byte(v))...)
		e = append(e, field(4, append(a, 5<<3, 9))...)
	}
	for _, k := range n.kids {
		e = append(e, field(5, encodeProto(k))...)
	}
	return field(1, e)
}

func dexWith(class string) []byte {
	b := make([]byte, 112+4+4+32)
	copy(b, "dex\n035\x00")
	for at, v := range map[int]uint32{60: 112, 68: 116, 96: 1, 100: 120, 112: uint32(len(b))} {
		binary.LittleEndian.PutUint32(b[at:], v)
	}
	b = append(b, byte(len(class)))
	return append(append(b, class...), 0)
}

func library(align uint64) []byte {
	b := make([]byte, 64+56)
	copy(b, "\x7fELF\x02\x01")
	binary.LittleEndian.PutUint64(b[32:], 64)
	binary.LittleEndian.PutUint16(b[54:], 56)
	binary.LittleEndian.PutUint16(b[56:], 1)
	binary.LittleEndian.PutUint32(b[64:], 1)
	binary.LittleEndian.PutUint64(b[64+48:], align)
	return b
}

type androidBuild struct {
	manifest *xmlNode
	class    string
	align    uint64
	abis     []string
	signed   bool
	wide     bool
}

func (b androidBuild) write(t *testing.T, name string) string {
	t.Helper()
	files := map[string][]byte{}
	if strings.HasSuffix(name, ".aab") {
		files["base/manifest/AndroidManifest.xml"] = encodeProto(b.manifest)
		files["base/dex/classes2.dex"] = dexWith(b.class)
		for _, abi := range b.abis {
			files["base/lib/"+abi+"/libgame.so"] = library(b.align)
		}
	} else {
		files["AndroidManifest.xml"] = encodeBinary(b.manifest, b.wide)
		files["classes.dex"] = dexWith(b.class)
		for _, abi := range b.abis {
			files["lib/"+abi+"/libgame.so"] = library(b.align)
		}
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for n, data := range files {
		part, _ := w.Create(n)
		_, _ = part.Write(data)
	}
	_ = w.Close()
	data := buf.Bytes()
	if b.signed {
		at := bytes.LastIndex(data, []byte("PK\x05\x06"))
		dir := binary.LittleEndian.Uint32(data[at+16:])
		le := binary.LittleEndian
		pair := append(le.AppendUint32(le.AppendUint64(nil, 8), 0x7109871a), 1, 2, 3, 4)
		block := append(le.AppendUint64(nil, uint64(len(pair)+24)), pair...)
		block = append(le.AppendUint64(block, uint64(len(pair)+24)), "APK Sig Block 42"...)
		le.PutUint32(data[at+16:], dir+uint32(len(block)))
		data = slices.Concat(data[:dir], block, data[dir:])
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func headsetBuild() androidBuild {
	return androidBuild{class: "Lcom/example/App;", align: 16384, abis: []string{"arm64-v8a"}, signed: true,
		manifest: el("manifest", "package=com.example.game versionName=1.2 versionCode=7 installLocation=0",
			el("uses-sdk", "minSdkVersion=32 targetSdkVersion=34"),
			el("uses-feature", "name=android.hardware.vr.headtracking required=true"),
			el("application", "",
				el("meta-data", "name=com.oculus.supportedDevices value=quest3|quest3s"),
				el("meta-data", "name=pvr.app.type value=vr"),
				el("activity", "name=com.example.App excludeFromRecents=true"),
				el("activity-alias", "name=com.example.Launcher targetActivity=com.example.App", filter("com.oculus.intent.category.VR"))))}
}

func phoneBuild() androidBuild {
	return androidBuild{class: "Lcom/example/App;", align: 16384, abis: []string{"arm64-v8a"}, signed: true,
		manifest: el("manifest", "package=com.example.game versionName=1.2 versionCode=7",
			el("uses-sdk", "minSdkVersion=32 targetSdkVersion=36"),
			el("application", "",
				el("activity", "name=com.example.App screenOrientation=portrait", filter("android.intent.category.LAUNCHER"))))}
}

func tvBuild() androidBuild {
	return androidBuild{class: "Lcom/example/App;", align: 16384, abis: []string{"armeabi-v7a", "arm64-v8a"}, signed: true,
		manifest: el("manifest", "package=com.example.game versionName=1.2 versionCode=7",
			el("uses-sdk", "minSdkVersion=24 targetSdkVersion=36"),
			el("uses-feature", "name=android.hardware.touchscreen required=false"),
			el("application", "isGame=true banner=@drawable/banner",
				el("activity", "name=com.example.App", filter(leanback))))}
}

func TestCheckAndroidAccepts(t *testing.T) {
	for _, c := range []struct {
		file, target string
		build        androidBuild
	}{
		{"game.apk", "meta", headsetBuild()}, {"game.apk", "pico", headsetBuild()},
		{"game.aab", "google-play", phoneBuild()}, {"game.apk", "google-play", phoneBuild()},
		{"game.aab", "android-tv", tvBuild()}, {"game.apk", "android-tv", tvBuild()},
	} {
		for _, wide := range []bool{false, true} {
			c.build.wide = wide
			got, err := CheckAndroid(c.build.write(t, c.file), c.target)
			if err != nil {
				t.Fatalf("%s for %s: %v", c.file, c.target, err)
			}
			if c.target == "google-play" && (got.For != c.target || (len(got.Warnings) > 0) != (c.file == "game.apk")) {
				t.Errorf("unexpected Google Play result for %s: %+v", c.file, got)
			}
			if !got.OK || got.Package != "com.example.game" || got.Version != "1.2" || got.VersionCode != "7" || got.TargetSDK < 34 {
				t.Errorf("%s for %s: %+v", c.file, c.target, got)
			}
		}
	}
}

func TestCheckAndroidFinds(t *testing.T) {
	app := func(b *androidBuild) *xmlNode { return b.manifest.child("application") }
	for name, c := range map[string]struct {
		file, target, want string
		build              androidBuild
		change             func(*androidBuild)
	}{
		"start class":  {"game.apk", "meta", "no such class", headsetBuild(), func(b *androidBuild) { b.class = "Lcom/example/Other;" }},
		"start in aab": {"game.aab", "android-tv", "no such class", tvBuild(), func(b *androidBuild) { b.class = "Lcom/example/Other;" }},
		"no start":     {"game.apk", "pico", "no activity", headsetBuild(), func(b *androidBuild) { app(b).kids = app(b).kids[:3] }},
		"debug":        {"game.apk", "pico", "debug build", headsetBuild(), func(b *androidBuild) { app(b).attrs["debuggable"] = "true" }},
		"signature":    {"game.apk", "pico", "scheme v2", headsetBuild(), func(b *androidBuild) { b.signed = false }},
		"32 bit only":  {"game.apk", "pico", "arm64-v8a", headsetBuild(), func(b *androidBuild) { b.abis = []string{"armeabi-v7a"} }},
		"pico type":    {"game.apk", "pico", "pvr.app.type", headsetBuild(), func(b *androidBuild) { app(b).kids[1].attrs["value"] = "2d" }},
		"target":       {"game.apk", "meta", "target SDK is 36", headsetBuild(), func(b *androidBuild) { b.manifest.kids[0].attrs["targetSdkVersion"] = "36" }},
		"min":          {"game.apk", "meta", "min SDK is 24", headsetBuild(), func(b *androidBuild) { b.manifest.kids[0].attrs["minSdkVersion"] = "24" }},
		"headtracking": {"game.apk", "meta", "flat app", headsetBuild(), func(b *androidBuild) { b.manifest.kids[1].attrs["required"] = "false" }},
		"category":     {"game.apk", "meta", "category.VR", headsetBuild(), func(b *androidBuild) { app(b).kids[3].kids[0] = filter() }},
		"recents":      {"game.apk", "meta", "recents", headsetBuild(), func(b *androidBuild) { delete(app(b).kids[2].attrs, "excludeFromRecents") }},
		"devices":      {"game.apk", "meta", "supportedDevices", headsetBuild(), func(b *androidBuild) { app(b).kids = app(b).kids[1:] }},
		"location":     {"game.apk", "meta", "installLocation", headsetBuild(), func(b *androidBuild) { b.manifest.attrs["installLocation"] = "2" }},
		"leanback":     {"game.aab", "android-tv", "show_in_android_tv", tvBuild(), func(b *androidBuild) { app(b).kids[0].kids[0] = filter() }},
		"banner":       {"game.aab", "android-tv", "banner", tvBuild(), func(b *androidBuild) { delete(app(b).attrs, "banner") }},
		"touchscreen":  {"game.aab", "android-tv", "touchscreen", tvBuild(), func(b *androidBuild) { b.manifest.kids[1].attrs["name"] = "other" }},
		"microphone": {"game.aab", "android-tv", "hardware.microphone", tvBuild(), func(b *androidBuild) {
			b.manifest.kids = append(b.manifest.kids, el("uses-permission", "name=android.permission.RECORD_AUDIO"))
		}},
		"phone sdk":   {"game.aab", "google-play", "target SDK is 35", phoneBuild(), func(b *androidBuild) { b.manifest.kids[0].attrs["targetSdkVersion"] = "35" }},
		"phone pages": {"game.aab", "google-play", "16 KB: arm64-v8a/libgame.so", phoneBuild(), func(b *androidBuild) { b.align = 4096 }},
		"phone debug": {"game.aab", "google-play", "debug build", phoneBuild(), func(b *androidBuild) { app(b).attrs["debuggable"] = "true" }},
		"tv min":      {"game.aab", "android-tv", "31 or lower", tvBuild(), func(b *androidBuild) { b.manifest.kids[0].attrs["minSdkVersion"] = "32" }},
		"tv 32":       {"game.aab", "android-tv", "armeabi-v7a", tvBuild(), func(b *androidBuild) { b.abis = []string{"arm64-v8a"} }},
		"pages":       {"game.aab", "android-tv", "16 KB: arm64-v8a/libgame.so", tvBuild(), func(b *androidBuild) { b.align = 4096 }},
		"portrait":    {"game.aab", "android-tv", "portrait", tvBuild(), func(b *androidBuild) { app(b).kids[0].attrs["screenOrientation"] = "1" }},
	} {
		c.change(&c.build)
		got, err := CheckAndroid(c.build.write(t, c.file), c.target)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got.OK || len(got.Problems) != 1 || !strings.Contains(got.Problems[0], c.want) {
			t.Errorf("%s: want one problem with %q, got %q", name, c.want, got.Problems)
		}
	}
}

// A damaged file gives an error and never a crash.
func TestCheckAndroidDamaged(t *testing.T) {
	if _, err := CheckAndroid("game.apk", "quest"); err == nil || !strings.Contains(err.Error(), "--for") {
		t.Errorf("unknown target: %v", err)
	}
	if _, err := CheckAndroid(apkFile(t), "meta"); err == nil {
		t.Error("an APK without a manifest passed")
	}
	b := tvBuild()
	for name, data := range map[string][]byte{"binary": encodeBinary(b.manifest, false), "proto": encodeProto(b.manifest), "dex": dexWith("La/B;")} {
		parse := map[string]func([]byte){
			"binary": func(d []byte) { _, _ = binaryXML(d) },
			"proto":  func(d []byte) { _, _ = protoXML(d) },
			"dex":    func(d []byte) { _ = dexClasses(d, map[string]bool{}) },
		}[name]
		for i := range data {
			parse(data[:i])
			for _, v := range []byte{0, 0x7f, 0xff} {
				broken := slices.Clone(data)
				broken[i] = v
				parse(broken)
			}
		}
	}
}
