package stores

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// AndroidTargets are the stores `deploy check` knows the rules of.
var AndroidTargets = []string{"meta", "pico", "android-tv", "google-play"}

// AndroidCheck says what a store will refuse in an APK or AAB.
type AndroidCheck struct {
	File        string   `json:"file"`
	For         string   `json:"for"`
	Package     string   `json:"package"`
	Version     string   `json:"version"`
	VersionCode string   `json:"version_code"`
	MinSDK      int      `json:"min_sdk"`
	TargetSDK   int      `json:"target_sdk"`
	ABIs        []string `json:"abis"`
	Bytes       int64    `json:"bytes"`
	OK          bool     `json:"ok"`
	Problems    []string `json:"problems"`
	Warnings    []string `json:"warnings"`
}

func (c *AndroidCheck) problem(format string, args ...any) {
	c.Problems = append(c.Problems, fmt.Sprintf(format, args...))
}

func (c *AndroidCheck) warn(format string, args ...any) {
	c.Warnings = append(c.Warnings, fmt.Sprintf(format, args...))
}

const (
	manifestLimit = 16 << 20
	dexLimit      = 256 << 20
	pageSize      = 16 << 10
	metaAPKLimit  = 1 << 30
	leanback      = "android.intent.category.LEANBACK_LAUNCHER"
)

// CheckAndroid reads a build and compares it with the published rules of a store. It contacts nobody.
func CheckAndroid(file, target string) (*AndroidCheck, error) {
	if !slices.Contains(AndroidTargets, target) {
		return nil, fmt.Errorf("validation: --for must be one of %s", strings.Join(AndroidTargets, ", "))
	}
	size, err := checkPackage(file, ".apk", ".aab")
	if err != nil {
		return nil, err
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	archive, err := zip.NewReader(f, size)
	if err != nil {
		return nil, fmt.Errorf("validation: %s cannot be read: %w", file, err)
	}
	bundle := strings.EqualFold(filepath.Ext(file), ".aab")
	manifest, err := readManifest(archive, bundle)
	if err != nil {
		return nil, fmt.Errorf("validation: the manifest of %s cannot be read: %w", file, err)
	}
	app := manifest.child("application")
	if app == nil {
		return nil, fmt.Errorf("validation: the manifest of %s names no application", file)
	}

	c := &AndroidCheck{File: file, For: target, Bytes: size, Package: manifest.attrs["package"], ABIs: []string{},
		Version: manifest.attrs["versionName"], VersionCode: manifest.attrs["versionCode"], Problems: []string{}, Warnings: []string{}}
	c.MinSDK = 1
	if sdk := manifest.child("uses-sdk"); sdk != nil {
		if n, err := strconv.Atoi(sdk.attrs["minSdkVersion"]); err == nil {
			c.MinSDK = n
		}
		c.TargetSDK, _ = strconv.Atoi(sdk.attrs["targetSdkVersion"])
	}
	if c.TargetSDK == 0 {
		c.TargetSDK = c.MinSDK
	}

	unaligned, err := c.readLibraries(archive, f, bundle)
	if err != nil {
		return nil, fmt.Errorf("validation: the libraries of %s cannot be read: %w", file, err)
	}
	if !slices.Contains(c.ABIs, "arm64-v8a") {
		c.problem("The build has no arm64-v8a code. Turn on architectures/arm64-v8a in the export preset")
	}
	if app.attrs["debuggable"] == "true" {
		c.problem("This is a debug build. Export a release build")
	}
	if !bundle {
		signed, err := newSignature(f, size)
		if err != nil {
			return nil, err
		}
		if !signed {
			c.problem("The APK has no signature of scheme v2 or newer. Set the release keystore in the export preset")
		}
	}

	start := startActivities(app)
	if len(start) == 0 {
		c.problem("The manifest has no activity that a launcher can start")
	} else if err := c.checkStartClass(archive, manifest.attrs["package"], start, bundle); err != nil {
		return nil, fmt.Errorf("validation: the code of %s cannot be read: %w", file, err)
	}

	switch target {
	case "meta":
		c.checkMeta(manifest, app, start, bundle)
	case "pico":
		if bundle {
			c.problem("A headset installs an APK, not an AAB. Set gradle_build/export_format to APK")
		}
		if app.metadata("pvr.app.type") != "vr" {
			c.problem(`The application has no meta-data pvr.app.type with the value vr. PICO starts the game as a flat app without it`)
		}
	case "android-tv":
		c.checkTV(manifest, app, start, bundle)
	case "google-play":
		// Phone games: https://support.google.com/googleplay/android-developer/answer/11926878
		if c.TargetSDK < 36 {
			c.problem("The target SDK is %d. Set gradle_build/target_sdk to 36 or newer for Google Play phone games", c.TargetSDK)
		}
		if !bundle {
			c.warn("For a Google Play bundle, set gradle_build/export_format to AAB")
		}
	}
	if (target == "android-tv" || target == "google-play") && len(unaligned) > 0 {
		c.problem("These libraries do not work with memory pages of 16 KB: %s", strings.Join(unaligned, ", "))
	}
	c.OK = len(c.Problems) == 0
	return c, nil
}

// checkMeta follows https://developers.meta.com/horizon/resources/publish-mobile-manifest/ for a VR app.
func (c *AndroidCheck) checkMeta(manifest, app *xmlNode, start []*xmlNode, bundle bool) {
	if bundle {
		c.problem("Meta takes an APK, not an AAB. Set gradle_build/export_format to APK")
	}
	if c.Bytes >= metaAPKLimit {
		c.problem("The APK has %d MB. Meta takes less than 1 GB, the rest goes into an expansion file", c.Bytes>>20)
	}
	if c.TargetSDK != 34 {
		c.problem("The target SDK is %d, and Meta wants 34 for a VR app. Set gradle_build/target_sdk to 34", c.TargetSDK)
	}
	if c.MinSDK < 29 || c.MinSDK > 34 {
		c.problem("The min SDK is %d, and Meta takes 29 to 34. Set gradle_build/min_sdk to 32", c.MinSDK)
	} else if c.MinSDK < 32 {
		c.warn("The min SDK is %d. Meta recommends 32", c.MinSDK)
	}
	if v, ok := manifest.feature("android.hardware.vr.headtracking"); !ok || !v {
		c.problem("android.hardware.vr.headtracking is not required, so Meta takes the game for a flat app")
	}
	if !slices.ContainsFunc(start, func(a *xmlNode) bool { return a.hasCategory("com.oculus.intent.category.VR") }) {
		c.problem("The start activity has no category com.oculus.intent.category.VR")
	}
	if !slices.ContainsFunc(start, func(a *xmlNode) bool { return a.target(app).attrs["excludeFromRecents"] == "true" }) {
		c.problem("The start activity is not excluded from recents. Turn on package/exclude_from_recents")
	}
	if app.metadata("com.oculus.supportedDevices") == "" {
		c.problem("The application has no meta-data com.oculus.supportedDevices, such as quest2|quest3|quest3s")
	}
	if l := manifest.attrs["installLocation"]; l != "auto" && l != "0" {
		c.problem("installLocation is not auto")
	}
}

// tvMissing names hardware that no TV has. A permission can ask for it without a uses-feature line.
var tvMissing = []struct{ feature, permission string }{
	{"android.hardware.touchscreen", ""}, // Android assumes it unless the manifest says otherwise.
	{"android.hardware.faketouch", "-"},
	{"android.hardware.telephony", "-"},
	{"android.hardware.camera", "android.permission.CAMERA"},
	{"android.hardware.camera.autofocus", "android.permission.CAMERA"},
	{"android.hardware.nfc", "-"},
	{"android.hardware.location.gps", "-"},
	{"android.hardware.microphone", "android.permission.RECORD_AUDIO"},
	{"android.hardware.sensor", "-"},
	{"android.hardware.screen.portrait", "-"},
	{"android.hardware.wifi", "android.permission.ACCESS_WIFI_STATE"},
	{"android.hardware.wifi", "android.permission.CHANGE_WIFI_STATE"},
}

// checkTV follows https://developer.android.com/docs/quality-guidelines/tv-app-quality.
func (c *AndroidCheck) checkTV(manifest, app *xmlNode, start []*xmlNode, bundle bool) {
	if !bundle {
		c.warn("Google Play takes TV games only as AAB. Set gradle_build/export_format to AAB for the upload")
	}
	tv := slices.IndexFunc(start, func(a *xmlNode) bool { return a.hasCategory(leanback) })
	if tv < 0 {
		c.problem("The game does not show up on a TV. Turn on package/show_in_android_tv")
	}
	if app.attrs["banner"] == "" && (tv < 0 || start[tv].attrs["banner"] == "" && start[tv].target(app).attrs["banner"] == "") {
		c.problem("The manifest names no banner. A TV shows this picture of 320x180 pixels with the name of the game")
	}
	seen := map[string]bool{}
	for _, m := range tvMissing {
		required, declared := manifest.feature(m.feature)
		if !declared {
			required = m.permission == "" || manifest.uses(m.permission)
		}
		if required && !seen[m.feature] {
			seen[m.feature] = true
			c.problem("Google Play hides the game on TVs, because it asks for %s. Declare it as not required with uses-feature", m.feature)
		}
	}
	if c.TargetSDK < 34 {
		c.problem("The target SDK is %d, and Google Play wants 34 or newer for TV", c.TargetSDK)
	}
	if c.MinSDK > 31 {
		c.problem("The min SDK is %d, and Google Play wants 31 or lower for TV", c.MinSDK)
	}
	if !slices.Contains(c.ABIs, "armeabi-v7a") {
		c.problem("The build has no armeabi-v7a code, and Google Play wants 32 and 64 bit for TV. Turn on architectures/armeabi-v7a")
	}
	if app.attrs["isGame"] != "true" {
		c.warn("The manifest does not say that this is a game, so it is not in the row of games. Set package/app_category to Game")
	}
	for _, a := range start {
		if slices.Contains([]string{"1", "7", "9", "12", "portrait", "sensorPortrait", "reversePortrait", "userPortrait"}, a.target(app).attrs["screenOrientation"]) {
			c.problem("The game is in portrait. A TV needs landscape")
			break
		}
	}
}

// checkStartClass finds a start activity whose class is not in the build. Such a game closes at once.
func (c *AndroidCheck) checkStartClass(archive *zip.Reader, pkg string, start []*xmlNode, bundle bool) error {
	dir := "."
	if bundle {
		dir = "base/dex"
	}
	classes := map[string]bool{}
	for _, f := range archive.File {
		if path.Dir(f.Name) != dir || !strings.HasPrefix(path.Base(f.Name), "classes") || path.Ext(f.Name) != ".dex" {
			continue
		}
		data, err := readEntry(f, dexLimit)
		if err != nil {
			return err
		}
		if err := dexClasses(data, classes); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	var missing []string
	for _, a := range start {
		name := a.attrs["name"]
		if a.name == "activity-alias" {
			name = a.attrs["targetActivity"]
		}
		if strings.HasPrefix(name, ".") {
			name = pkg + name
		} else if !strings.Contains(name, ".") {
			name = pkg + "." + name
		}
		if !classes["L"+strings.ReplaceAll(name, ".", "/")+";"] && !slices.Contains(missing, name) {
			missing = append(missing, name)
		}
	}
	for _, name := range missing {
		c.problem("The game closes at start: the manifest starts %s, and the build has no such class", name)
	}
	return nil
}

// readLibraries lists the architectures, and the 64-bit libraries that fail on memory pages of 16 KB.
func (c *AndroidCheck) readLibraries(archive *zip.Reader, file io.ReaderAt, bundle bool) ([]string, error) {
	prefix := "lib/"
	if bundle {
		prefix = "base/lib/"
	}
	var unaligned []string
	for _, f := range archive.File {
		rest, ok := strings.CutPrefix(f.Name, prefix)
		abi, name, found := strings.Cut(rest, "/")
		if !ok || !found || !strings.HasSuffix(name, ".so") {
			continue
		}
		if !slices.Contains(c.ABIs, abi) {
			c.ABIs = append(c.ABIs, abi)
		}
		if abi != "arm64-v8a" && abi != "x86_64" {
			continue
		}
		good, err := bigPages(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		if f.Method == zip.Store && !bundle {
			at, err := f.DataOffset()
			if err != nil {
				return nil, err
			}
			good = good && at%pageSize == 0
		}
		if !good {
			unaligned = append(unaligned, abi+"/"+name)
		}
	}
	slices.Sort(c.ABIs)
	return unaligned, nil
}

// bigPages reads the program headers of a 64-bit library.
func bigPages(f *zip.File) (bool, error) {
	r, err := f.Open()
	if err != nil {
		return false, err
	}
	defer r.Close()
	head, err := io.ReadAll(io.LimitReader(r, 64<<10))
	if err != nil {
		return false, err
	}
	bad := fmt.Errorf("this is not a 64-bit library")
	if len(head) < 64 || string(head[:4]) != "\x7fELF" || head[4] != 2 || head[5] != 1 {
		return false, bad
	}
	le := binary.LittleEndian
	at, size, count := le.Uint64(head[32:]), uint64(le.Uint16(head[54:])), uint64(le.Uint16(head[56:]))
	if size < 56 || at > uint64(len(head)) || at+size*count > uint64(len(head)) {
		return false, bad
	}
	for i := range count {
		p := head[at+i*size:]
		if le.Uint32(p) == 1 && le.Uint64(p[48:]) < pageSize {
			return false, nil
		}
	}
	return true, nil
}

// newSignature looks for a v2 or v3 signature in the signing block, which sits before the directory of the ZIP.
func newSignature(f io.ReaderAt, size int64) (bool, error) {
	tail := make([]byte, min(size, 22+0xffff))
	if _, err := f.ReadAt(tail, size-int64(len(tail))); err != nil && err != io.EOF {
		return false, err
	}
	le := binary.LittleEndian
	end := bytes.LastIndex(tail, []byte("PK\x05\x06"))
	if end < 0 || len(tail)-end < 22 {
		return false, nil
	}
	dir := int64(le.Uint32(tail[end+16:]))
	foot := make([]byte, 24)
	if dir < 32 || dir > size {
		return false, nil
	}
	if _, err := f.ReadAt(foot, dir-24); err != nil {
		return false, err
	}
	if string(foot[8:]) != "APK Sig Block 42" {
		return false, nil
	}
	length := int64(le.Uint64(foot))
	if length < 24 || length > dir-8 || length > 64<<20 {
		return false, nil
	}
	block := make([]byte, length-24)
	if _, err := f.ReadAt(block, dir-length); err != nil {
		return false, err
	}
	for len(block) >= 12 {
		n := le.Uint64(block)
		if id := le.Uint32(block[8:]); id == 0x7109871a || id == 0xf05368c0 || id == 0x1b93ad61 {
			return true, nil
		}
		if n < 4 || n > uint64(len(block)-8) {
			break
		}
		block = block[8+n:]
	}
	return false, nil
}

// xmlNode is an element of a compiled manifest. The attributes have no namespace.
type xmlNode struct {
	name  string
	attrs map[string]string
	kids  []*xmlNode
}

func (n *xmlNode) child(name string) *xmlNode {
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
	}
	return nil
}

func (n *xmlNode) metadata(name string) string {
	for _, k := range n.kids {
		if k.name == "meta-data" && k.attrs["name"] == name {
			return k.attrs["value"]
		}
	}
	return ""
}

func (n *xmlNode) uses(permission string) bool {
	return slices.ContainsFunc(n.kids, func(k *xmlNode) bool {
		return strings.HasPrefix(k.name, "uses-permission") && k.attrs["name"] == permission
	})
}

func (n *xmlNode) feature(name string) (required, declared bool) {
	for _, k := range n.kids {
		if k.name == "uses-feature" && k.attrs["name"] == name {
			declared = true
			required = required || k.attrs["required"] != "false"
		}
	}
	return required, declared
}

func (n *xmlNode) hasCategory(name string) bool {
	return slices.ContainsFunc(n.kids, func(k *xmlNode) bool { return k.name == "intent-filter" && k.has("category", name) })
}

func (n *xmlNode) has(kind, name string) bool {
	return slices.ContainsFunc(n.kids, func(k *xmlNode) bool { return k.name == kind && k.attrs["name"] == name })
}

// target follows an alias to its activity.
func (n *xmlNode) target(app *xmlNode) *xmlNode {
	if n.name == "activity-alias" {
		for _, k := range app.kids {
			if k.name == "activity" && k.attrs["name"] == n.attrs["targetActivity"] {
				return k
			}
		}
	}
	return n
}

// startActivities returns what a launcher or a headset can start.
func startActivities(app *xmlNode) []*xmlNode {
	var out []*xmlNode
	for _, a := range app.kids {
		if a.name != "activity" && a.name != "activity-alias" || a.attrs["enabled"] == "false" {
			continue
		}
		if slices.ContainsFunc(a.kids, func(k *xmlNode) bool {
			return k.name == "intent-filter" && k.has("action", "android.intent.action.MAIN")
		}) {
			out = append(out, a)
		}
	}
	return out
}

func readManifest(archive *zip.Reader, bundle bool) (*xmlNode, error) {
	name, parse := "AndroidManifest.xml", binaryXML
	if bundle {
		name, parse = "base/manifest/AndroidManifest.xml", protoXML
	}
	for _, f := range archive.File {
		if f.Name == name {
			data, err := readEntry(f, manifestLimit)
			if err != nil {
				return nil, err
			}
			root, err := parse(data)
			if err == nil && (root == nil || root.name != "manifest") {
				err = fmt.Errorf("it has no manifest element")
			}
			return root, err
		}
	}
	return nil, fmt.Errorf("the file has none")
}

func readEntry(f *zip.File, limit int64) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(data)) > limit {
		err = fmt.Errorf("%s is too large", f.Name)
	}
	return data, err
}

// reader reads numbers and remembers when the data was too short, so a broken file never panics.
type reader struct {
	data []byte
	bad  bool
}

func (r *reader) bytes(at, n uint64) []byte {
	if at > uint64(len(r.data)) || n > uint64(len(r.data))-at {
		r.bad = true
		return make([]byte, min(n, 8))
	}
	return r.data[at : at+n]
}

func (r *reader) u16(at uint64) uint64 { return uint64(binary.LittleEndian.Uint16(r.bytes(at, 2))) }
func (r *reader) u32(at uint64) uint64 { return uint64(binary.LittleEndian.Uint32(r.bytes(at, 4))) }

func (r *reader) uvarint(at uint64) (value, next uint64) {
	if at >= uint64(len(r.data)) {
		r.bad = true
		return 0, at
	}
	v, n := binary.Uvarint(r.data[at:])
	if n <= 0 {
		r.bad = true
		return 0, at
	}
	return v, at + uint64(n)
}

var errShort = fmt.Errorf("the data is damaged")

// binaryXML reads the manifest of an APK.
func binaryXML(data []byte) (*xmlNode, error) {
	r := &reader{data: data}
	const none = 0xffffffff
	var texts func(uint64) string
	root := &xmlNode{}
	stack := []*xmlNode{root}
	for at := r.u16(2); at < uint64(len(data)) && !r.bad; {
		kind, size := r.u16(at), r.u32(at+4)
		if size < 8 || r.bad {
			return nil, errShort
		}
		switch kind {
		case 0x0001:
			texts = stringPool(r, at)
		case 0x0102:
			if texts == nil || len(stack) > 100 {
				return nil, errShort
			}
			body := at + r.u16(at+2)
			n := &xmlNode{name: texts(r.u32(body + 4)), attrs: map[string]string{}}
			first, step, count := body+r.u16(body+8), r.u16(body+10), r.u16(body+12)
			for i := uint64(0); i < count && !r.bad; i++ {
				a := first + i*step
				value := r.u32(a + 16)
				var text string
				switch r.bytes(a+15, 1)[0] {
				case 0x03:
					text = texts(value)
				case 0x01:
					text = fmt.Sprintf("@0x%08x", value)
				case 0x12:
					text = strconv.FormatBool(value != 0)
				case 0x10, 0x11:
					text = strconv.Itoa(int(int32(value)))
				default:
					if raw := r.u32(a + 8); raw != none {
						text = texts(raw)
					}
				}
				n.attrs[texts(r.u32(a+4))] = text
			}
			top := stack[len(stack)-1]
			top.kids = append(top.kids, n)
			stack = append(stack, n)
		case 0x0103:
			if len(stack) == 1 {
				return nil, errShort
			}
			stack = stack[:len(stack)-1]
		}
		at += size
	}
	if r.bad || len(root.kids) == 0 {
		return nil, errShort
	}
	return root.kids[0], nil
}

func stringPool(r *reader, at uint64) func(uint64) string {
	count, utf8Text := r.u32(at+8), r.u32(at+16)&0x100 != 0
	index, start := at+r.u16(at+2), at+r.u32(at+20)
	return func(i uint64) string {
		if i >= count {
			return ""
		}
		p := start + r.u32(index+i*4)
		if utf8Text {
			// Two lengths: in characters, then in bytes. Each has one or two bytes.
			length := func() uint64 {
				n := uint64(r.bytes(p, 1)[0])
				p++
				if n&0x80 != 0 {
					n = n&0x7f<<8 | uint64(r.bytes(p, 1)[0])
					p++
				}
				return n
			}
			length()
			n := length()
			return string(r.bytes(p, n))
		}
		n := r.u16(p)
		p += 2
		if n&0x8000 != 0 {
			n = n&0x7fff<<16 | r.u16(p)
			p += 2
		}
		raw := r.bytes(p, n*2)
		units := make([]uint16, len(raw)/2)
		for k := range units {
			units[k] = binary.LittleEndian.Uint16(raw[k*2:])
		}
		return string(utf16.Decode(units))
	}
}

// protoXML reads the manifest of an AAB, a message XmlNode of aapt2.
func protoXML(data []byte) (*xmlNode, error) {
	root := &xmlNode{}
	if err := protoNode(data, root, 0); err != nil {
		return nil, err
	}
	return root.child("manifest"), nil
}

func protoNode(data []byte, parent *xmlNode, depth int) error {
	if depth > 100 {
		return errShort
	}
	return protoFields(data, func(field uint64, element []byte) error {
		if field != 1 {
			return nil
		}
		n := &xmlNode{attrs: map[string]string{}}
		parent.kids = append(parent.kids, n)
		return protoFields(element, func(field uint64, value []byte) error {
			switch field {
			case 3:
				n.name = string(value)
			case 4:
				var name, text string
				err := protoFields(value, func(field uint64, part []byte) error {
					switch field {
					case 2:
						name = string(part)
					case 3:
						text = string(part)
					}
					return nil
				})
				n.attrs[name] = text
				return err
			case 5:
				return protoNode(value, n, depth+1)
			}
			return nil
		})
	})
}

// protoFields calls each for every field that holds text or a message.
func protoFields(data []byte, each func(field uint64, value []byte) error) error {
	r := &reader{data: data}
	for at := uint64(0); at < uint64(len(data)); {
		var tag, n uint64
		tag, at = r.uvarint(at)
		switch tag & 7 {
		case 0:
			_, at = r.uvarint(at)
		case 1:
			at += 8
		case 2:
			n, at = r.uvarint(at)
			value := r.bytes(at, n)
			if r.bad {
				return errShort
			}
			if err := each(tag>>3, value); err != nil {
				return err
			}
			at += n
		case 5:
			at += 4
		default:
			return errShort
		}
		if r.bad {
			return errShort
		}
	}
	return nil
}

// dexClasses adds the classes that a file of Android code defines.
func dexClasses(data []byte, classes map[string]bool) error {
	r := &reader{data: data}
	if !bytes.HasPrefix(data, []byte("dex\n")) {
		return fmt.Errorf("this is not Android code")
	}
	texts, types, count, defs := r.u32(60), r.u32(68), r.u32(96), r.u32(100)
	for i := uint64(0); i < count && !r.bad; i++ {
		_, at := r.uvarint(r.u32(texts + 4*r.u32(types+4*r.u32(defs+32*i))))
		if r.bad {
			break
		}
		n := bytes.IndexByte(data[at:], 0)
		if n < 0 {
			return errShort
		}
		classes[string(data[at:at+uint64(n)])] = true
	}
	if r.bad {
		return errShort
	}
	return nil
}
