package stores

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"howett.net/plist"
)

func zipOf(t *testing.T, name string, files map[string][]byte) string {
	t.Helper()
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	for name, content := range files {
		w, _ := archive.Create(name)
		_, _ = w.Write(content)
	}
	_ = archive.Close()
	file := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(file, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func newAptoide(t *testing.T) (*fakeStore, AptoideInput) {
	t.Helper()
	f := newFakeStore(t)
	swap(t, &aptoideAPI, f.URL+"/api")
	f.answers["POST /api"] = `{"applicationName":"Game","versionName":"1.2.0","versionCode":12,"status":"PENDING_DEVELOPER_APPROVAL"}`
	apk := zipOf(t, "game.apk", map[string][]byte{"AndroidManifest.xml": []byte("x")})
	return f, AptoideInput{APK: apk, Key: "very-secret"}
}

func TestAptoideUploads(t *testing.T) {
	f, in := newAptoide(t)
	obb := filepath.Join(t.TempDir(), "main.12.com.example.game.obb")
	if err := os.WriteFile(obb, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	in.OBBs, in.Notes = []string{obb}, []string{"en=New = better"}
	res, err := Aptoide(context.Background(), in)
	if err != nil || res.Version != "1.2.0" || res.Build != "12" || res.Submitted || res.Next == "" {
		t.Fatal(res, err)
	}
	head := f.heads["POST /api"]
	if head.Get("Api-Key") != "very-secret" {
		t.Fatal(head)
	}
	_, params, _ := mime.ParseMediaType(head.Get("Content-Type"))
	form, err := multipart.NewReader(strings.NewReader(f.bodies["POST /api"]), params["boundary"]).ReadForm(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"billingMethod": "none", "requiresDeveloperApproval": "true", "locales[en][news]": "New = better"} {
		if got := form.Value[name]; len(got) != 1 || got[0] != want {
			t.Error(name, got)
		}
	}
	apk, _ := os.ReadFile(in.APK)
	for name, want := range map[string]string{"apk": string(apk), "obbs[0]": "data"} {
		if len(form.File[name]) != 1 {
			t.Fatal(name, form.File)
		}
		r, _ := form.File[name][0].Open()
		if got, _ := io.ReadAll(r); string(got) != want {
			t.Error(name, "changed on the way")
		}
	}

	in.Submit = true
	if res, err := Aptoide(context.Background(), in); err != nil || !res.Submitted || !strings.Contains(f.bodies["POST /api"], "\r\n\r\nfalse\r\n") {
		t.Fatal(res, err)
	}
}

func TestAptoideRefusals(t *testing.T) {
	f, in := newAptoide(t)
	for name, change := range map[string]func(*AptoideInput){
		"bundle":  func(i *AptoideInput) { i.APK = bundle(t, "base/manifest/AndroidManifest.xml") },
		"notes":   func(i *AptoideInput) { i.Notes = []string{"New levels"} },
		"obb":     func(i *AptoideInput) { i.OBBs = []string{"data.obb"} },
		"billing": func(i *AptoideInput) { i.Billing = "google" },
		"key":     func(i *AptoideInput) { i.Key = "" },
	} {
		bad := in
		change(&bad)
		if _, err := Aptoide(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation: ") {
			t.Error(name, err)
		}
	}
	dry := in
	dry.DryRun, dry.Key = true, ""
	if _, err := Aptoide(context.Background(), dry); err != nil || len(f.calls) != 0 {
		t.Fatal(err, f.calls)
	}
	f.answers["POST /api"] = `409{"code":"APK-ALREADY-EXISTS"}`
	if _, err := Aptoide(context.Background(), in); err == nil || !strings.Contains(err.Error(), "APK-ALREADY-EXISTS") || strings.Contains(err.Error(), "outcome_unknown") {
		t.Fatal(err)
	}
	f.answers["POST /api"] = `500`
	if _, err := Aptoide(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "outcome_unknown: ") {
		t.Fatal(err)
	}
}

// signed is a program with entitlements in its signature.
func signed(t *testing.T, entitlements map[string]any) []byte {
	t.Helper()
	text, err := plist.Marshal(entitlements, plist.XMLFormat)
	if err != nil {
		t.Fatal(err)
	}
	blob := binary.BigEndian.AppendUint32([]byte("code\xfa\xde\x71\x71"), uint32(len(text)+8))
	return append(append(blob, text...), "\xfa\xde\x71\x71"...) // A mark at the end is no signature.
}

func ipa(t *testing.T, version, build string) string {
	t.Helper()
	info := func(more map[string]any) []byte {
		values := map[string]any{"CFBundleExecutable": "game", "CFBundleIdentifier": "com.example.game", "CFBundleName": "game", "CFBundleDisplayName": "My Game",
			"CFBundleShortVersionString": version, "CFBundleVersion": build, "MinimumOSVersion": "15.0", "NSCameraUsageDescription": "Takes <photos>"}
		for k, v := range more {
			values[k] = v
		}
		raw, err := plist.Marshal(values, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	return zipOf(t, "game.ipa", map[string][]byte{
		"Payload/game.app/Info.plist": info(nil),
		"Payload/game.app/game": signed(t, map[string]any{"application-identifier": "T.com.example.game", "com.apple.developer.team-identifier": "T",
			"get-task-allow": false}),
		"Payload/game.app/PlugIns/w.appex/Info.plist": info(map[string]any{"CFBundleIdentifier": "com.example.game.w", "CFBundleExecutable": "w",
			"CFBundleShortVersionString": "9", "NSCameraUsageDescription": "Other", "NSMicrophoneUsageDescription": "Talks"}),
		"Payload/game.app/PlugIns/w.appex/w":      signed(t, map[string]any{"com.apple.security.application-groups": []string{"g"}}),
		"Payload/game.app/Data.bundle/Info.plist": []byte("not read"),
	})
}

func TestAltStoreMakesAndUpdatesASource(t *testing.T) {
	file := filepath.Join(t.TempDir(), "source.json")
	in := AltStoreInput{IPA: ipa(t, "1.0", "1"), Source: file, URL: "https://example.test/1.ipa?a=1&b=2", Developer: "Studio", Description: "A game", Icon: "https://example.test/i.png"}
	res, err := AltStore(in)
	if err != nil || res.App != "com.example.game" || res.Version != "1.0" || res.Versions != 1 {
		t.Fatal(res, err)
	}
	if want := []string{"com.apple.security.application-groups", "get-task-allow"}; !slices.Equal(res.Entitlements, want) {
		t.Fatal(res.Entitlements)
	}
	if res.Privacy["NSCameraUsageDescription"] != "Takes <photos>" || res.Privacy["NSMicrophoneUsageDescription"] != "Talks" {
		t.Fatal(res.Privacy)
	}

	// What somebody added by hand stays.
	raw, _ := os.ReadFile(file)
	text := strings.Replace(string(raw), "{\n", "{\n  \"tintColor\": \"#F54F32\",\n  \"big\": 12345678901234567890,\n", 1)
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 { // The same version again takes the place of the first one.
		if res, err = AltStore(AltStoreInput{IPA: ipa(t, "1.1", "2"), Source: file, URL: "https://example.test/2.ipa", Notes: "New levels"}); err != nil || res.Versions != 2 {
			t.Fatal(res, err)
		}
	}
	raw, _ = os.ReadFile(file)
	for _, want := range []string{`"#F54F32"`, `12345678901234567890`, `1.ipa?a=1&b=2`, `"Takes <photos>"`} {
		if !strings.Contains(string(raw), want) {
			t.Error("lost", want)
		}
	}
	var source struct {
		Name string
		Apps []struct {
			Name, DeveloperName, IconURL, Category string
			Versions                               []struct {
				Version, BuildVersion, DownloadURL, MinOSVersion, LocalizedDescription string
				Size                                                                   int64
			}
		}
	}
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	app := source.Apps[0]
	if source.Name != "Studio" || len(source.Apps) != 1 || app.Name != "My Game" || app.DeveloperName != "Studio" || app.Category != "games" {
		t.Fatalf("%+v", source)
	}
	if v := app.Versions[0]; v.Version != "1.1" || v.BuildVersion != "2" || v.Size == 0 || v.MinOSVersion != "15.0" || v.LocalizedDescription != "New levels" {
		t.Fatalf("%+v", v)
	}
}

func TestAltStoreRefusals(t *testing.T) {
	in := AltStoreInput{IPA: ipa(t, "1.0", "1"), Source: filepath.Join(t.TempDir(), "source.json"), URL: "https://example.test/1.ipa",
		Developer: "Studio", Description: "A game", Icon: "https://example.test/i.png"}
	broken := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(broken, []byte(`{"apps":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*AltStoreInput){
		"no address":  func(i *AltStoreInput) { i.URL = "" },
		"http":        func(i *AltStoreInput) { i.URL = "http://example.test/1.ipa" },
		"no icon":     func(i *AltStoreInput) { i.Icon = "" },
		"no app":      func(i *AltStoreInput) { i.IPA = zipOf(t, "empty.ipa", nil) },
		"no source":   func(i *AltStoreInput) { i.Source = broken },
		"PAL no size": func(i *AltStoreInput) { i.MarketplaceID = "12" },
		"PAL no id":   func(i *AltStoreInput) { i.MarketplaceID, i.Size = "com.example", 5 },
	} {
		bad := in
		change(&bad)
		if _, err := AltStore(bad); err == nil || !strings.HasPrefix(err.Error(), "validation: ") {
			t.Error(name, err)
		}
	}
	in.DryRun = true
	if _, err := AltStore(in); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(in.Source); err == nil {
		t.Fatal("a dry run wrote the file")
	}
}
