package stores

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type miniRun func(context.Context, MiniGameInput) (*ToolResult, error)

// miniCase makes a toolCase from one input. wrap makes the secret that the platform wants.
func miniCase(upload miniRun, in MiniGameInput, wrap func(string) string) toolCase {
	return toolCase{run: func(tool string, dry bool, secret string) (*ToolResult, error) {
		in := in
		in.Tool, in.DryRun, in.Progress = tool, dry, io.Discard
		if in.Secret = secret; secret != "" && wrap != nil {
			in.Secret = wrap(secret)
		}
		return upload(context.Background(), in)
	}}
}

// refuses checks that wrong input stops before any tool starts.
func refuses(t *testing.T, upload miniRun, in MiniGameInput, changes ...func(*MiniGameInput)) {
	t.Helper()
	tool, calls := newTool(t)
	for i, change := range changes {
		bad := in
		bad.Tool, bad.Secret, bad.Progress = tool, testSecret, io.Discard
		change(&bad)
		if _, err := upload(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") || len(calls()) != 0 {
			t.Errorf("change %d: %v", i, err)
		}
	}
}

func emptyDir(t *testing.T) func(*MiniGameInput) {
	dir := t.TempDir()
	return func(in *MiniGameInput) { in.Dir = dir }
}

func noApp(in *MiniGameInput)      { in.App = "--app" }
func noVersion(in *MiniGameInput)  { in.Version = "1.2" }
func noNotes(in *MiniGameInput)    { in.Notes = "" }
func linesNotes(in *MiniGameInput) { in.Notes = "a\nb" }

func TestWeChat(t *testing.T) {
	dir := gameDir(t, map[string]string{"game.js": "x", "game.json": "{}", "project.config.json": "{}"})
	in := MiniGameInput{Dir: dir, App: "wx01", Version: "1.2.0", Notes: "New levels", Robot: 2}
	key := func(secret string) string { return `-----BEGIN KEY-----\n` + secret + `\n-----END KEY-----` }
	c := miniCase(WeChat, in, key)
	tool, calls := newTool(t, "done")
	if res, err := c.run(tool, true, ""); err != nil || len(calls()) != 0 || !strings.Contains(shown(t, res, err), "(key file)") {
		t.Fatal(res, err)
	}
	if _, err := c.run(tool, false, ""); err == nil || !strings.Contains(err.Error(), "BLAZIUM_WECHAT_KEY") || len(calls()) != 0 {
		t.Fatal(err)
	}
	res, err := c.run(tool, false, testSecret)
	if shown(t, res, err); err != nil {
		t.Fatal(err)
	}
	args := calls()[0].Args
	file := args[4]
	want := []string{"upload", "--pp", dir, "--pkp", file, "--appid", "wx01", "--uv", "1.2.0", "--ud", "New levels", "-r", "2", "--pt", "miniGame", "--use-project-config", "true"}
	if !slices.Equal(args, want) || calls()[0].Files[file] != "-----BEGIN KEY-----\n"+testSecret+"\n-----END KEY-----\n" {
		t.Fatal(args, calls()[0].Files)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("the key file stays")
	}
	tool, _ = newTool(t, "!invalid ip")
	res, err = c.run(tool, false, testSecret)
	if err == nil || res != nil {
		t.Fatal("a refusal counts as success")
	}
	refuses(t, WeChat, in, emptyDir(t), noApp, noVersion, noNotes, linesNotes, func(in *MiniGameInput) { in.Robot = 31 },
		func(in *MiniGameInput) { in.Secret = "no such file" })
}

func TestDouyin(t *testing.T) {
	dir := gameDir(t, map[string]string{"game.json": "{}", "project.config.json": `{"appid":"tt01"}`})
	in := MiniGameInput{Dir: dir, App: "tt01", Version: "1.2.0", Notes: "New levels", Channel: "1"}
	c := miniCase(Douyin, in, nil)
	c.answers = []string{"Set app config success", "Upload success"}
	c.args = []string{"upload", dir, "-v", "1.2.0", "-c", "New levels", "--channel", "1"}
	c.refused = []string{"Set app config success", "Upload failed " + testSecret} // It ends with 0.
	c.missing = "BLAZIUM_DOUYIN_TOKEN"
	calls := c.test(t)
	home := calls[0].Env["TMA_CLI_HOME"]
	if !slices.Equal(calls[0].Args, []string{"set-app-config", "tt01", "--token", testSecret}) || home == "" || calls[1].Env["TMA_CLI_HOME"] != home {
		t.Fatal(calls[0].Args, home)
	}
	if _, err := os.Stat(home); err == nil {
		t.Fatal("the folder with the token stays")
	}
	tool, got := newTool(t, "wrong token")
	if _, err := c.run(tool, false, testSecret); err == nil || len(got()) != 1 {
		t.Fatal(err)
	}
	refuses(t, Douyin, in, emptyDir(t), noApp, noVersion, noNotes, func(in *MiniGameInput) { in.App = "tt02" }, func(in *MiniGameInput) { in.Channel = "x" })
}

func TestTikTok(t *testing.T) {
	dir := gameDir(t, map[string]string{"game.js": "x", "game.json": "{}"})
	in := MiniGameInput{Dir: dir, App: "key1", Notes: "New levels"}
	c := miniCase(func(ctx context.Context, in MiniGameInput) (*ToolResult, error) {
		if in.Secret != "" {
			in.Email = "dev@example.test"
		}
		return TikTok(ctx, in)
	}, in, nil)
	c.answers = []string{`{"status":"authenticated"}`, `{"status":"ready","versionId":12345678901234567890}`}
	c.args = []string{"upload", "--client-key", "key1", "--dir", dir, "--note", "New levels", "--format", "json"}
	c.refused = []string{"{}", `!{"status":"failed","errorCode":"X","platformWrite":false}`}
	calls := c.test(t)
	if !slices.Equal(calls[0].Args, []string{"login", "--implicit"}) || calls[0].Env["TTMG_LOGIN_PASSWORD"] != testSecret || calls[1].Env["TTMG_LOGIN_PASSWORD"] != "" || calls[1].Env["TTMG_TELEMETRY_DISABLED"] != "1" {
		t.Fatal(calls)
	}
	tool, _ := newTool(t, `{"status":"ready","versionId":12345678901234567890}`)
	if res, err := c.run(tool, false, ""); err != nil || res.BuildID != "12345678901234567890" {
		t.Fatal(res, err)
	}
	tool, _ = newTool(t, `!{"status": "failed", "platformWrite": true}`)
	if _, err := c.run(tool, false, ""); err == nil || !strings.HasPrefix(err.Error(), "outcome_unknown:") {
		t.Fatal(err)
	}
	tool, _ = newTool(t, `{"status":"failed"}`)
	if _, err := c.run(tool, false, ""); err == nil {
		t.Fatal("a failed upload counts as success")
	}
	refuses(t, TikTok, in, emptyDir(t), noApp, noNotes, func(in *MiniGameInput) { in.Email = "" })
}

func TestMeituan(t *testing.T) {
	dir := gameDir(t, map[string]string{"game.js": "x", "game.json": "{}"})
	in := MiniGameInput{Dir: dir, App: "mgc01", Notes: "New levels"}
	c := miniCase(Meituan, in, nil)
	c.answers = []string{"done"}
	c.args = []string{"publish", "--remark", "New levels"}
	c.refused = []string{"!wrong secret"}
	c.missing = "BLAZIUM_MEITUAN_APP_SECRET"
	call := c.test(t)[0]
	config := call.Files["mgc.config.js"]
	if call.Env["BLAZIUM_MGC_APP"] != "mgc01" || call.Env["BLAZIUM_MGC_SECRET"] != testSecret || call.Env["BLAZIUM_MGC_DIR"] != dir ||
		!strings.Contains(config, "process.env.BLAZIUM_MGC_SECRET") || strings.Contains(config, testSecret) {
		t.Fatal(config)
	}
	if _, err := os.Stat(call.Dir); err == nil {
		t.Fatal("the work folder stays")
	}
	refuses(t, Meituan, in, emptyDir(t), noApp, noNotes)
}

func TestAlipay(t *testing.T) {
	dir := gameDir(t, map[string]string{"game.js": "x", "game.json": "{}"})
	in := MiniGameInput{Dir: dir, App: "2021", Version: "1.2.0", Notes: "New levels"}
	key := func(secret string) string {
		raw, _ := json.Marshal(map[string]any{"alipay": map[string]any{"authentication": map[string]string{"privateKey": secret, "toolId": "t1"}}})
		return string(raw)
	}
	c := miniCase(Alipay, in, key)
	tool, calls := newTool(t, "本次上传版本: 1.2.0")
	if res, err := c.run(tool, true, ""); err != nil || len(calls()) != 0 || !strings.Contains(shown(t, res, err), "(key file)") {
		t.Fatal(res, err)
	}
	if _, err := c.run(tool, false, ""); err == nil || !strings.Contains(err.Error(), "BLAZIUM_ALIPAY_IDENTITY_KEY") || len(calls()) != 0 {
		t.Fatal(err)
	}
	res, err := c.run(tool, false, testSecret)
	if shown(t, res, err); err != nil {
		t.Fatal(err)
	}
	args := calls()[0].Args
	file := args[slices.Index(args, "--identity-key-path")+1]
	want := []string{"upload", "--project", dir, "--app-id", "2021", "--version", "1.2.0", "--game", "--identity-key-path", file, "--version-description", "New levels"}
	if !slices.Equal(args, want) || calls()[0].Files[file] != key(testSecret) {
		t.Fatal(args)
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("the key file stays")
	}
	for _, answer := range []string{"!refused", "something went wrong " + testSecret} { // The second one ends with 0.
		tool, _ = newTool(t, answer)
		res, err = c.run(tool, false, testSecret)
		if shown(t, res, err); err == nil {
			t.Fatal("a refusal counts as success")
		}
	}
	refuses(t, Alipay, in, emptyDir(t), noApp, noVersion, linesNotes, func(in *MiniGameInput) { in.Secret = `{"alipay":{}}` })
}

func TestBilibili(t *testing.T) {
	t.Setenv("FAKE_TOOL_STDIN", "1")
	dir := gameDir(t, map[string]string{"game.js": "x", "game.json": `{"appId":"biligame01","version":"1.2.0"}`})
	in := MiniGameInput{Dir: dir, App: "42", Notes: "New levels"}
	c := miniCase(Bilibili, in, nil)
	c.answers = []string{"ok", "[cli console]|2|https://example.test/v|"}
	c.args = []string{"upload", "42", "New levels"}
	c.refused = []string{"ok", "[cli console]|1|no " + testSecret + "|"} // It ends with 0.
	c.missing = "BLAZIUM_BILIBILI_TOKEN"
	calls := c.test(t)
	if !slices.Equal(calls[0].Args, []string{"login"}) || calls[0].Stdin != "42\nbiligame01\n"+testSecret+"\n" || calls[1].Files["game.js"] != "x" {
		t.Fatal(calls)
	}
	noVersionDir := gameDir(t, map[string]string{"game.js": "x", "game.json": `{"appId":"biligame01"}`})
	refuses(t, Bilibili, in, emptyDir(t), noApp, noNotes, func(in *MiniGameInput) { in.Dir = noVersionDir }, func(in *MiniGameInput) { in.Secret = "a\nb" })
}

func TestZalo(t *testing.T) {
	dir := gameDir(t, map[string]string{"index.html": "x", "app-config.json": "{}", "app.js": "y"})
	_ = os.Mkdir(filepath.Join(dir, "img"), 0o700)
	in := MiniGameInput{Dir: dir, App: "123", Notes: "New levels"}
	c := miniCase(Zalo, in, nil)
	c.answers = []string{"Login Success!", "Deploy Done!"}
	c.args = []string{"deploy", "-p", "-e", "-o", "www", "-m", "New levels"}
	c.refused = []string{"Login failed " + testSecret} // It ends with 0.
	c.missing = "BLAZIUM_ZALO_TOKEN"
	calls := c.test(t)
	if !slices.Equal(calls[0].Args, []string{"login", "--app-id", "123", "--token", testSecret}) || calls[1].Files["app-config.json"] != "{}" || calls[0].Dir != calls[1].Dir || calls[0].Dir == dir {
		t.Fatal(calls)
	}
	if _, err := os.Stat(calls[0].Dir); err == nil {
		t.Fatal("the copy with the token stays")
	}
	tool, _ := newTool(t, "Login Success!", "!too large")
	if _, err := c.run(tool, false, testSecret); err == nil {
		t.Fatal("a refusal counts as success")
	}
	large := gameDir(t, map[string]string{"index.html": "x", "app-config.json": "{}", "engine.wasm": strings.Repeat("x", zaloFile+1)})
	refuses(t, Zalo, in, emptyDir(t), noApp, noNotes, func(in *MiniGameInput) { in.Dir = large })
}
