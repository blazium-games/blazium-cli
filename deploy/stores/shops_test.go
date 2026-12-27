package stores

import (
	"context"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSnap(t *testing.T) {
	file := filepath.Join(gameDir(t, map[string]string{"game.snap": "x"}), "game.snap")
	calls := toolCase{
		run: func(tool string, dry bool, secret string) (*ToolResult, error) {
			return Snap(context.Background(), SnapInput{File: file, Release: "edge", Credentials: secret, Tool: tool, DryRun: dry, Progress: io.Discard})
		},
		answers: []string{"Revision 12 created for 'game' and released to 'edge'"},
		args:    []string{"upload", "--release=edge", file},
		refused: []string{"!Store operation failed"},
	}.test(t)
	if calls[0].Env["SNAPCRAFT_STORE_CREDENTIALS"] != testSecret {
		t.Fatal(calls[0].Env)
	}
	tool, got := newTool(t, "Revision 13 created for 'game'")
	kept := filepath.Join(gameDir(t, map[string]string{"login": testSecret + "\n"}), "login")
	res, err := Snap(context.Background(), SnapInput{File: file, Credentials: kept, Tool: tool, Progress: io.Discard})
	if err != nil || res.BuildID != "13" || got()[0].Env["SNAPCRAFT_STORE_CREDENTIALS"] != testSecret || slices.Contains(got()[0].Args, "--release=") {
		t.Fatal(res, err)
	}
	for _, in := range []SnapInput{{File: apkFile(t)}, {File: file, Release: "edge --x"}} {
		if _, err := Snap(context.Background(), in); err == nil {
			t.Error("accepted", in)
		}
	}
	// Without credentials, the error says how to sign in.
	tool, _ = newTool(t, "!no credentials")
	if _, err := Snap(context.Background(), SnapInput{File: file, Tool: tool, Progress: io.Discard}); err == nil || !strings.Contains(err.Error(), "snapcraft login") {
		t.Fatal(err)
	}
}

func TestXbox(t *testing.T) {
	dir := gameDir(t, map[string]string{"game.msixvc": "x", "game.ekb": "k", "game.xml": "v"})
	file := func(name string) string { return filepath.Join(dir, name) }
	in := XboxInput{Package: file("game.msixvc"), Product: "9NBLGGH4R315", Branch: "Main", EKB: file("game.ekb"), SubVal: file("game.xml"), Tenant: "tenant", ClientID: "client", Progress: io.Discard}
	tool, calls := newTool(t, "done")
	in.Tool, in.DryRun = tool, true
	res, err := Xbox(context.Background(), in)
	if text := shown(t, res, err); err != nil || len(calls()) != 0 || !strings.Contains(text, `"bigId":"9NBLGGH4R315"`) {
		t.Fatal(text)
	}
	in.DryRun = false
	if _, err := Xbox(context.Background(), in); err == nil || !strings.Contains(err.Error(), "BLAZIUM_XBOX_CLIENT_SECRET") || len(calls()) != 0 {
		t.Fatal(err)
	}
	in.Secret = testSecret
	if res, err = Xbox(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	shown(t, res, err)
	call := calls()[0]
	config := call.Files[call.Args[2]]
	if !slices.Equal([]string{call.Args[0], call.Args[1], call.Args[3], call.Args[4]}, []string{"UploadXvcPackage", "-c", "-a", "Environment"}) ||
		call.Env["AZURE_CLIENT_SECRET"] != testSecret || call.Env["AZURE_TENANT_ID"] != "tenant" || call.Env["AZURE_CLIENT_ID"] != "client" {
		t.Fatal(call.Args)
	}
	for _, want := range []string{`"operationName":"UploadXvcPackage"`, `"branchFriendlyName":"Main"`, `"ekbFilePath":`, `"subValFilePath":`, `"packageFilePath":`} {
		if !strings.Contains(config, want) {
			t.Errorf("no %s in %s", want, config)
		}
	}
	if strings.Contains(config, testSecret) {
		t.Fatal("the secret is in the settings file")
	}
	if _, err := os.Stat(call.Args[2]); err == nil {
		t.Fatal("the settings file stays")
	}
	tool, _ = newTool(t, "!refused")
	in.Tool = tool
	res, err = Xbox(context.Background(), in)
	if shown(t, res, err); err == nil {
		t.Fatal("a refusal counts as success")
	}
	for _, change := range []func(*XboxInput){
		func(in *XboxInput) { in.Package = apkFile(t) }, func(in *XboxInput) { in.Product = "x" }, func(in *XboxInput) { in.Branch = "" },
		func(in *XboxInput) { in.Flight = "Beta" }, func(in *XboxInput) { in.SubVal = "" }, func(in *XboxInput) { in.Symbols = file("none.zip") },
	} {
		bad := in
		if change(&bad); bad.DryRun {
			continue
		}
		if _, err := Xbox(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Error(err)
		}
	}
}

func TestGumroad(t *testing.T) {
	web := zipFile(t, "web.zip", map[string]string{"index.html": "x"})
	calls := toolCase{
		run: func(tool string, dry bool, secret string) (*ToolResult, error) {
			return Gumroad(context.Background(), GumroadInput{Path: web, Product: "game", Token: secret, Tool: tool, DryRun: dry, Progress: io.Discard})
		},
		answers: []string{`{"success":true,"result":{"build":{"id":"b1","status":"ready"}}}`},
		args:    []string{"builds", "deploy", web, "--product", "game", "--json", "--no-input"},
		refused: []string{"!not your product"},
	}.test(t)
	if calls[0].Env["GUMROAD_ACCESS_TOKEN"] != testSecret {
		t.Fatal(calls[0].Env)
	}
	tool, got := newTool(t, `{"result":{"build":{"id":"b2"}}}`, "{}")
	in := GumroadInput{Path: web, Product: "game", Tool: tool, Promote: true, Progress: io.Discard}
	if res, err := Gumroad(context.Background(), in); err != nil || res.BuildID != "b2" || !slices.Contains(got()[0].Args, "--promote") {
		t.Fatal(res, err)
	}
	in.Promote, in.Download, in.Path = false, true, apkFile(t)
	if _, err := Gumroad(context.Background(), in); err != nil || !slices.Equal(got()[1].Args, []string{"products", "update", "game", "--file", in.Path, "--json", "--no-input"}) {
		t.Fatal(err, got())
	}
	for _, bad := range []GumroadInput{{Path: web, Product: "--x"}, {Path: apkFile(t), Product: "game"}, {Path: web, Product: "game", Promote: true, Download: true}, {Path: t.TempDir(), Product: "game", Download: true}, {Path: "none", Product: "game"}} {
		if _, err := Gumroad(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Error(bad, err)
		}
	}
}

func TestFourthwall(t *testing.T) {
	f := newFakeStore(t)
	swap(t, &fourthwallAPI, f.URL)
	in := FourthwallInput{File: zipFile(t, "game.zip", map[string]string{"game.exe": "x"}), Product: "p-1", DryRun: true}
	if res, err := Fourthwall(context.Background(), in); err != nil || !res.DryRun || len(f.calls) != 0 {
		t.Fatal(res, err)
	}
	in.DryRun = false
	if _, err := Fourthwall(context.Background(), in); err == nil || !strings.Contains(err.Error(), "BLAZIUM_FOURTHWALL_USERNAME") || len(f.calls) != 0 {
		t.Fatal(err)
	}
	in.Username, in.Password = "user", testSecret
	const files = "/products/p-1/digital-files"
	f.answers["POST "+files+"/upload-url"] = `201{"uploadUrl":"` + f.URL + `/put?sig=1","fileUrl":"https://files.example/game.zip"}`
	f.answers["PUT /put"] = ""
	f.answers["POST "+files] = `{"id":"p-1","access":{"type":"PUBLIC"}}`
	res, err := Fourthwall(context.Background(), in)
	shown(t, res, err)
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("user:"+testSecret))
	put := f.heads["PUT /put"]
	if err != nil || res.State != "public" || f.heads["POST "+files].Get("Authorization") != basic || put.Get("Authorization") != "" ||
		put.Get("Content-Type") != "application/zip" || !strings.HasPrefix(put.Get("x-goog-content-length-range"), "0,") {
		t.Fatal(res, err, put)
	}
	if body := f.bodies["POST "+files]; !strings.Contains(body, `"fileUrl":"https://files.example/game.zip"`) || !strings.Contains(body, `"fileName":"game.zip"`) {
		t.Fatal(body)
	}
	if body := f.bodies["POST "+files+"/upload-url"]; !strings.Contains(body, `"contentType":"application/zip"`) || !strings.Contains(body, `"size":`) {
		t.Fatal(body)
	}
	f.answers["POST "+files] = "502"
	if _, err = Fourthwall(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "outcome_unknown:") {
		t.Fatal(err)
	}
	f.answers["POST "+files+"/upload-url"] = "403no access for " + testSecret
	res, err = Fourthwall(context.Background(), in)
	if text := shown(t, res, err); err == nil || !strings.Contains(text, "403") {
		t.Fatal(text)
	}
	in.Product = "../x"
	if _, err := Fourthwall(context.Background(), in); err == nil {
		t.Fatal("a path is accepted as a product")
	}
}

func TestIndieGala(t *testing.T) {
	dir := gameDir(t, map[string]string{"game.exe": "x"})
	run := func(tool string, dry bool, secret string) (*ToolResult, error) {
		return IndieGala(context.Background(), IndieGalaInput{Dir: dir, Email: "dev@example.test", Token: secret, System: "win", Tool: tool, DryRun: dry, Progress: io.Discard})
	}
	toolCase{
		run: run, answers: []string{"done"}, refused: []string{"!wrong token"}, missing: "BLAZIUM_INDIEGALA_TOKEN",
		args: []string{"build_upload", "dev@example.test", testSecret, dir, "--os_selected", "win"},
	}.test(t)
	if _, err := IndieGala(context.Background(), IndieGalaInput{Dir: dir, System: "beos"}); err == nil {
		t.Fatal("a wrong system is accepted")
	}
	if _, err := IndieGala(context.Background(), IndieGalaInput{Dir: t.TempDir()}); err == nil {
		t.Fatal("an empty folder is accepted")
	}
}

func TestGameJolt(t *testing.T) {
	web := zipFile(t, "web.zip", map[string]string{"index.html": "x"})
	in := GameJoltInput{File: web, Game: "1", Package: "2", Version: "1.2.0", Browser: true, Progress: io.Discard}
	calls := toolCase{
		run: func(tool string, dry bool, secret string) (*ToolResult, error) {
			in := in
			in.Tool, in.DryRun, in.Token = tool, dry, secret
			return GameJolt(context.Background(), in)
		},
		answers: []string{"Upload complete :D"},
		args:    []string{"-g", "1", "-p", "2", "-r", "1.2.0", "-b", web},
		refused: []string{"!Invalid token"},
	}.test(t)
	if calls[0].Env["GJPUSH_TOKEN"] != testSecret {
		t.Fatal(calls[0].Env)
	}
	for _, change := range []func(*GameJoltInput){
		func(in *GameJoltInput) { in.File = apkFile(t) }, func(in *GameJoltInput) { in.Game = "" }, func(in *GameJoltInput) { in.Version = "1.2" }, func(in *GameJoltInput) { in.File = t.TempDir() },
	} {
		bad := in
		change(&bad)
		if _, err := GameJolt(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Error(err)
		}
	}
}
