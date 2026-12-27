package stores

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestViverse(t *testing.T) {
	dir := gameDir(t, map[string]string{"index.html": "x"})
	in := ViverseInput{Dir: dir, App: "app-1", Progress: io.Discard}
	calls := toolCase{
		run: func(tool string, dry bool, secret string) (*ToolResult, error) {
			in := in
			in.Tool, in.DryRun, in.Password = tool, dry, secret
			if secret != "" {
				in.Email = "dev@example.test"
			}
			return Viverse(context.Background(), in)
		},
		answers: []string{"signed in", "uploaded"},
		args:    []string{"app", "publish", dir, "--app-id", "app-1"},
		refused: []string{"signed in", "!no such app"},
	}.test(t)
	if !slices.Equal(calls[0].Args, []string{"auth", "login", "-e", "dev@example.test", "-p", testSecret}) || calls[1].Env["npm_config_ignore_scripts"] != "true" {
		t.Fatal(calls[0].Args)
	}
	// With a kept sign-in, there is one start.
	tool, got := newTool(t, "uploaded")
	in.Tool = tool
	if _, err := Viverse(context.Background(), in); err != nil || len(got()) != 1 {
		t.Fatal(err)
	}
	tool, got = newTool(t, "!wrong password")
	in.Tool, in.Email, in.Password = tool, "dev@example.test", testSecret
	res, err := Viverse(context.Background(), in)
	if shown(t, res, err); err == nil || !strings.HasPrefix(err.Error(), "not_ready:") || len(got()) != 1 {
		t.Fatal(err)
	}
	in.Email = ""
	if _, err := Viverse(context.Background(), in); err == nil || !strings.Contains(err.Error(), "BLAZIUM_VIVERSE_EMAIL") {
		t.Fatal(err)
	}
	if _, err := Viverse(context.Background(), ViverseInput{Dir: t.TempDir(), App: "a"}); err == nil || !strings.Contains(err.Error(), "index.html") {
		t.Fatal(err)
	}
	if _, err := Viverse(context.Background(), ViverseInput{Dir: dir, App: "--x"}); err == nil {
		t.Fatal("an option is accepted as an app")
	}
}

func TestReddit(t *testing.T) {
	dir := gameDir(t, map[string]string{"devvit.json": "{}"})
	in := RedditInput{Dir: dir, Bump: "minor", Progress: io.Discard}
	calls := toolCase{
		run: func(tool string, dry bool, secret string) (*ToolResult, error) {
			in := in
			in.Tool, in.DryRun, in.Token = tool, dry, secret
			return Reddit(context.Background(), in)
		},
		answers: []string{"u/dev", "uploaded"},
		args:    []string{"upload", "--bump", "minor"},
		refused: []string{"u/dev", "!no such app"},
	}.test(t)
	if last := calls[1]; !slices.Equal(calls[0].Args, []string{"whoami"}) || last.Env["DEVVIT_AUTH_TOKEN"] != testSecret || last.Files["devvit.json"] != "{}" || last.Env["DEVVIT_ALLOW_SOURCE_UPLOAD"] != "" {
		t.Fatal(calls)
	}
	// Without a sign-in the tool would open a browser, so nothing may follow.
	tool, got := newTool(t, "!Not logged in")
	in.Tool = tool
	if _, err := Reddit(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "not_ready:") || !strings.Contains(err.Error(), "BLAZIUM_REDDIT_TOKEN") || len(got()) != 1 {
		t.Fatal(err)
	}
	tool, got = newTool(t, "u/dev", "sent")
	in.Tool, in.Bump, in.Version, in.Publish, in.Public = tool, "", "1.2.0", true, true
	if _, err := Reddit(context.Background(), in); err != nil || !slices.Equal(got()[1].Args, []string{"publish", "--version", "1.2.0", "--public"}) || got()[1].Env["DEVVIT_ALLOW_SOURCE_UPLOAD"] != "1" {
		t.Fatal(err, got())
	}
	for _, bad := range []RedditInput{{Dir: t.TempDir()}, {Dir: gameDir(t, map[string]string{"index.html": "x"})}, {Dir: dir, Version: "1"}, {Dir: dir, Bump: "x"}, {Dir: dir, Bump: "major", Version: "1.0.0"}, {Dir: dir, Public: true}} {
		if _, err := Reddit(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Error(bad, err)
		}
	}
}

func TestFacebook(t *testing.T) {
	f := newFakeStore(t)
	swap(t, &facebookAPI, f.URL)
	swap(t, &facebookUploads, f.URL)
	const token = "EAA" + testSecret
	in := FacebookInput{Zip: zipFile(t, "game.zip", map[string]string{"index.html": "x", "fbapp-config.json": "{}"}), App: "123", Comment: "Version 1.2.0", DryRun: true}
	if res, err := Facebook(context.Background(), in); err != nil || !res.DryRun || len(f.calls) != 0 {
		t.Fatal(res, err)
	}
	in.DryRun = false
	for _, wrong := range []string{"", testSecret} {
		in.Token = wrong
		res, err := Facebook(context.Background(), in)
		if shown(t, res, err); err == nil || !strings.Contains(err.Error(), "BLAZIUM_FACEBOOK_TOKEN") || len(f.calls) != 0 {
			t.Fatal(err)
		}
	}
	in.Token = token
	f.answers["POST /123/uploads"] = `{"id":"upload:abc?sig=ARb"}`
	const upload = "POST /fb_game_bundle/upload:abc"
	f.answers[upload] = `{"success":true,"bundle_instance_id":12345678901234567890}`
	res, err := Facebook(context.Background(), in)
	shown(t, res, err)
	if err != nil || res.ID != "12345678901234567890" || res.State != "uploaded" {
		t.Fatal(res, err)
	}
	head := f.heads[upload]
	if head.Get("Authorization") != "OAuth "+token || head.Get("Offset") != "0" || head.Get("Type") != "BUNDLE" || head.Get("Name") != "game.zip" ||
		head.Get("Comment") != "Version 1.2.0" || head.Get("X-Entity-Length") == "" || head.Get("X-Query") != "sig=ARb" {
		t.Fatal(head)
	}
	if q := f.heads["POST /123/uploads"].Get("X-Query"); !strings.Contains(q, "file_type=application%2Fzip") || !strings.Contains(q, "file_name=game.zip") {
		t.Fatal(q)
	}
	for answer, want := range map[string]string{"400bad token " + token: "HTTP 400", "500": "outcome_unknown:", `{"error":{"message":"bad"}}`: "refused", `{"success":false}`: "refused"} {
		f.answers[upload] = answer
		res, err := Facebook(context.Background(), in)
		if text := shown(t, res, err); err == nil || !strings.Contains(text, want) {
			t.Error(answer, text)
		}
	}
	f.answers["POST /123/uploads"] = "400wrong " + token
	res, err = Facebook(context.Background(), in)
	if shown(t, res, err); err == nil {
		t.Fatal("a refusal counts as success")
	}
	f.answers["POST /123/uploads"] = `{"id":"upload:x\r\ny"}`
	if _, err = Facebook(context.Background(), in); err == nil {
		t.Fatal("a wrong upload id is used")
	}
	in.Zip = zipFile(t, "game.zip", map[string]string{"index.html": "x"})
	if _, err = Facebook(context.Background(), in); err == nil || !strings.Contains(err.Error(), "fbapp-config.json") {
		t.Fatal(err)
	}
}

func TestTelegram(t *testing.T) {
	f := newFakeStore(t)
	swap(t, &telegramAPI, f.URL)
	const token = "123:" + testSecret
	in := TelegramInput{URL: "https://games.example/play?v=2", Text: "Play", DryRun: true}
	if res, err := Telegram(context.Background(), in); err != nil || !res.DryRun || len(f.calls) != 0 {
		t.Fatal(res, err)
	}
	in.DryRun, in.Token = false, token
	if _, err := Telegram(context.Background(), in); err == nil || !strings.Contains(err.Error(), "--production") {
		t.Fatal(err)
	}
	in.Live, in.Token = true, ""
	if _, err := Telegram(context.Background(), in); err == nil || !strings.Contains(err.Error(), "BLAZIUM_TELEGRAM_BOT_TOKEN") || len(f.calls) != 0 {
		t.Fatal(err)
	}
	in.Token = token
	call := "POST /bot" + token + "/setChatMenuButton"
	f.answers[call] = `{"ok":true,"result":true}`
	res, err := Telegram(context.Background(), in)
	shown(t, res, err)
	if want := `{"menu_button":{"text":"Play","type":"web_app","web_app":{"url":"https://games.example/play?v=2"}}}`; err != nil || !res.Live || strings.TrimSpace(f.bodies[call]) != want {
		t.Fatal(res, err, f.bodies[call])
	}
	in.Live, in.Chat = false, "42"
	if res, err = Telegram(context.Background(), in); err != nil || res.Live || !strings.Contains(f.bodies[call], `"chat_id":42`) {
		t.Fatal(res, err, f.bodies[call])
	}
	for _, answer := range []string{`401{"ok":false,"description":"Unauthorized ` + token + `"}`, `{"ok":false,"description":"no ` + token + `"}`} {
		f.answers[call] = answer
		res, err = Telegram(context.Background(), in)
		if shown(t, res, err); err == nil {
			t.Fatal("a refusal counts as success")
		}
	}
	f.Close() // The address holds the token, so a broken connection must not show it.
	res, err = Telegram(context.Background(), in)
	if shown(t, res, err); err == nil {
		t.Fatal("no connection counts as success")
	}
	for _, address := range []string{"http://games.example", "https://", "https://a:b@games.example", "https://games.example/#x"} {
		in.URL = address
		if _, err := Telegram(context.Background(), in); err == nil || !strings.Contains(err.Error(), "https://") {
			t.Error(address, err)
		}
	}
}

func TestLine(t *testing.T) {
	f := newFakeStore(t)
	swap(t, &lineAPI, f.URL)
	in := LineInput{URL: "https://games.example/play", App: "1234567890-AbcdEfgh", DryRun: true}
	if res, err := Line(context.Background(), in); err != nil || !res.DryRun || len(f.calls) != 0 {
		t.Fatal(res, err)
	}
	in.DryRun = false
	if _, err := Line(context.Background(), in); err == nil || !strings.Contains(err.Error(), "--production") {
		t.Fatal(err)
	}
	in.Live = true
	if _, err := Line(context.Background(), in); err == nil || !strings.Contains(err.Error(), "BLAZIUM_LINE_CHANNEL_SECRET") || len(f.calls) != 0 {
		t.Fatal(err)
	}
	in.ChannelID, in.ChannelSecret = "1234567890", testSecret
	f.answers["POST /oauth2/v3/token"] = `{"access_token":"token-of-line","expires_in":900}`
	const put = "PUT /liff/v1/apps/1234567890-AbcdEfgh"
	f.answers[put] = ""
	res, err := Line(context.Background(), in)
	shown(t, res, err)
	if err != nil || f.heads[put].Get("Authorization") != "Bearer token-of-line" || strings.TrimSpace(f.bodies[put]) != `{"view":{"url":"https://games.example/play"}}` ||
		f.bodies["POST /oauth2/v3/token"] != "client_id=1234567890&client_secret="+testSecret+"&grant_type=client_credentials" {
		t.Fatal(res, err, f.bodies)
	}
	for _, call := range []string{put, "POST /oauth2/v3/token"} {
		f.answers[call] = "400wrong " + testSecret
		res, err = Line(context.Background(), in)
		if shown(t, res, err); err == nil || !strings.Contains(err.Error(), "400") {
			t.Fatal(err)
		}
	}
	in.App = "../x"
	if _, err := Line(context.Background(), in); err == nil {
		t.Fatal("a path is accepted as a LIFF ID")
	}
}
