package stores

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The test program is also the fake upload tool.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_TOOL_LOG") != "" {
		recordTool()
	}
	if os.Getenv("FAKE_STORE_TOOL") != "" {
		args, _ := json.Marshal(os.Args[1:])
		_ = os.WriteFile(os.Getenv("FAKE_STORE_TOOL"), args, 0o600)
		if i := slices.Index(os.Args, "--config"); i > 0 {
			config, _ := os.ReadFile(os.Args[i+1])
			_ = os.WriteFile(os.Getenv("FAKE_STORE_TOOL")+".config", config, 0o600)
		}
		fmt.Fprintln(os.Stderr, "uploading with "+strings.Join(os.Args[1:], " "))
		if os.Getenv("FAKE_STORE_FAIL") != "" {
			fmt.Println("refused " + strings.Join(os.Args[1:], " "))
			os.Exit(3)
		}
		if slices.Contains(os.Args, "versions") {
			fmt.Println(`{"data":{"id":"v1"}}`)
		} else {
			fmt.Println("Created Build ID: 4711")
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type fakePlay struct {
	*httptest.Server
	t        *testing.T
	key      *rsa.PrivateKey
	calls    []string
	bundle   []byte
	track    map[string]any
	breakPut int
	commit   int
	reason   string
}

func newFakePlay(t *testing.T) (*fakePlay, PlayInput) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakePlay{t: t, key: key, commit: 200}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	api, tokens, wait := playAPI, playTokens, playBackoff
	playAPI, playTokens, playBackoff = f.URL, f.URL+"/token", time.Millisecond
	t.Cleanup(func() { playAPI, playTokens, playBackoff = api, tokens, wait })
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	account, _ := json.Marshal(map[string]string{"type": "service_account", "client_email": "ci@example.test", "private_key_id": "k1",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))})
	return f, PlayInput{Bundle: bundle(t, "base/manifest/AndroidManifest.xml"), Package: "com.example.game",
		ServiceAccount: string(account), Track: "internal", Status: "draft"}
}

func bundle(t *testing.T, entry string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "game.aab")
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	w, _ := archive.Create(entry)
	_, _ = w.Write([]byte("x"))
	raw, _ := archive.CreateHeader(&zip.FileHeader{Name: "base/lib.bin"})
	noise := make([]byte, 300_000)
	_, _ = rand.Read(noise)
	_, _ = raw.Write(noise)
	_ = archive.Close()
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (f *fakePlay) serve(w http.ResponseWriter, r *http.Request) {
	const edits = "/androidpublisher/v3/applications/com.example.game/edits"
	if r.URL.Path == "/token" {
		_ = r.ParseForm()
		parts := strings.Split(r.PostForm.Get("assertion"), ".")
		signature, _ := base64.RawURLEncoding.DecodeString(parts[2])
		sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		if err := rsa.VerifyPKCS1v15(&f.key.PublicKey, crypto.SHA256, sum[:], signature); err != nil {
			f.t.Error(err)
		}
		raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
		var claims map[string]any
		_ = json.Unmarshal(raw, &claims)
		if claims["iss"] != "ci@example.test" || claims["scope"] != playScope || claims["aud"] != playTokens {
			f.t.Errorf("claims %v", claims)
		}
		_, _ = io.WriteString(w, `{"access_token":"secret-token"}`)
		return
	}
	if r.Header.Get("Authorization") != "Bearer secret-token" {
		w.WriteHeader(401)
		return
	}
	f.calls = append(f.calls, r.Method+" "+strings.TrimPrefix(r.URL.Path, edits))
	switch {
	case r.Method == "POST" && r.URL.Path == edits:
		_, _ = io.WriteString(w, `{"id":"e1"}`)
	case r.Method == "POST" && r.URL.Path == "/upload"+edits+"/e1/bundles":
		w.Header().Set("Location", f.URL+"/session")
	case r.Method == "PUT" && r.URL.Path == "/session":
		span := r.Header.Get("Content-Range")
		if strings.HasPrefix(span, "bytes */") {
			if len(f.bundle) > 0 {
				w.Header().Set("Range", fmt.Sprintf("bytes=0-%d", len(f.bundle)-1))
			}
			w.WriteHeader(308)
			return
		}
		if !strings.HasPrefix(span, fmt.Sprintf("bytes %d-", len(f.bundle))) {
			f.t.Errorf("range %q after %d bytes", span, len(f.bundle))
		}
		if f.breakPut > 0 {
			f.breakPut--
			part := make([]byte, 100_000)
			_, _ = io.ReadFull(r.Body, part)
			f.bundle = append(f.bundle, part...)
			w.WriteHeader(503)
			return
		}
		rest, _ := io.ReadAll(r.Body)
		f.bundle = append(f.bundle, rest...)
		_, _ = io.WriteString(w, `{"versionCode":42}`)
	case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, edits+"/e1/tracks/"):
		_ = json.NewDecoder(r.Body).Decode(&f.track)
		_, _ = io.WriteString(w, `{}`)
	case r.Method == "POST" && r.URL.Path == edits+"/e1:commit":
		f.calls[len(f.calls)-1] += "?" + r.URL.RawQuery
		w.WriteHeader(f.commit)
		_, _ = io.WriteString(w, `{"error":"`+f.reason+`"}`)
	case r.Method == "DELETE":
		w.WriteHeader(204)
	default:
		w.WriteHeader(404)
	}
}

func TestGooglePlayUploadsAndCommitsOneEdit(t *testing.T) {
	f, in := newFakePlay(t)
	f.breakPut = 2
	in.Track, in.Status, in.UserFraction = "production", "inProgress", 0.1
	in.Notes = []string{"en-US=New levels = more fun"}
	res, err := GooglePlay(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(in.Bundle)
	if !bytes.Equal(f.bundle, want) || res.VersionCode != 42 || res.EditID != "e1" {
		t.Fatalf("%d of %d bytes, %+v", len(f.bundle), len(want), res)
	}
	release := f.track["releases"].([]any)[0].(map[string]any)
	if f.track["track"] != "production" || release["status"] != "inProgress" || release["userFraction"] != 0.1 ||
		fmt.Sprint(release["versionCodes"]) != "[42]" || fmt.Sprint(release["releaseNotes"]) != "[map[language:en-US text:New levels = more fun]]" {
		t.Fatalf("%v", f.track)
	}
	if last := f.calls[len(f.calls)-1]; last != "POST /e1:commit?changesInReviewBehavior=ERROR_IF_IN_REVIEW" {
		t.Fatal(last)
	}
}

func TestGooglePlayGivesUpTheEditWhenItIsRefused(t *testing.T) {
	f, in := newFakePlay(t)
	f.commit, f.reason = 400, "CHANGES_ALREADY_IN_REVIEW"
	_, err := GooglePlay(context.Background(), in)
	if err == nil || !strings.Contains(err.Error(), "--cancel-review") || strings.Contains(err.Error(), "secret-token") {
		t.Fatal(err)
	}
	if last := f.calls[len(f.calls)-1]; last != "DELETE /e1" {
		t.Fatal(last)
	}
}

func TestGooglePlaySaysWhenTheOutcomeIsUnknown(t *testing.T) {
	f, in := newFakePlay(t)
	f.commit = 503
	in.CancelReview, in.HoldReview = true, true
	_, err := GooglePlay(context.Background(), in)
	if err == nil || !strings.HasPrefix(err.Error(), "outcome_unknown:") {
		t.Fatal(err)
	}
	if last := f.calls[len(f.calls)-1]; last != "POST /e1:commit?changesInReviewBehavior=CANCEL_IN_REVIEW_AND_SUBMIT&changesNotSentForReview=true" {
		t.Fatal(last)
	}
}

func TestGooglePlayStopsRetrying(t *testing.T) {
	f, in := newFakePlay(t)
	f.breakPut = 1000
	if _, err := GooglePlay(context.Background(), in); err == nil {
		t.Fatal("no error")
	}
	if last := f.calls[len(f.calls)-1]; last != "DELETE /e1" {
		t.Fatal(last)
	}
}

func TestGooglePlayDryRunContactsNobody(t *testing.T) {
	f, in := newFakePlay(t)
	in.DryRun = true
	for _, account := range []string{in.ServiceAccount, ""} {
		in.ServiceAccount = account
		if res, err := GooglePlay(context.Background(), in); err != nil || !res.DryRun || res.Bytes == 0 {
			t.Fatal(res, err)
		}
	}
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
}

func TestGooglePlayRefusesBadInput(t *testing.T) {
	f, good := newFakePlay(t)
	for name, change := range map[string]func(*PlayInput){
		"package":  func(in *PlayInput) { in.Package = "../x" },
		"status":   func(in *PlayInput) { in.Status = "live" },
		"fraction": func(in *PlayInput) { in.Status = "inProgress" },
		"unused":   func(in *PlayInput) { in.UserFraction = 0.5 },
		"notes":    func(in *PlayInput) { in.Notes = []string{"New levels"} },
		"apk":      func(in *PlayInput) { in.Bundle = bundle(t, "AndroidManifest.xml") },
		"no key":   func(in *PlayInput) { in.ServiceAccount = "" },
		"bad key":  func(in *PlayInput) { in.ServiceAccount = `"private_key": "very-secret"` },
	} {
		in := good
		change(&in)
		_, err := GooglePlay(context.Background(), in)
		if err == nil || !strings.HasPrefix(err.Error(), "validation:") || strings.Contains(err.Error(), "very-secret") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
}

func fakeTool(t *testing.T) (tool string, args func() []string) {
	t.Helper()
	tool, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	said := filepath.Join(t.TempDir(), "args.json")
	t.Setenv("FAKE_STORE_TOOL", said)
	return tool, func() []string {
		raw, err := os.ReadFile(said)
		if err != nil {
			return nil
		}
		var got []string
		_ = json.Unmarshal(raw, &got)
		return got
	}
}

func TestMetaHidesTheSecret(t *testing.T) {
	tool, args := fakeTool(t)
	apk := filepath.Join(t.TempDir(), "game.apk")
	_ = os.WriteFile(apk, []byte("x"), 0o600)
	var progress bytes.Buffer
	in := MetaInput{APK: apk, AppID: "123", Secret: "app-secret-value", Channel: "alpha", AgeGroup: "MIXED_AGES",
		Notes: "a\nb", Tool: tool, DryRun: true, Progress: &progress}
	res, err := Meta(context.Background(), in)
	if err != nil || args() != nil || strings.Contains(fmt.Sprint(res), in.Secret) {
		t.Fatal(res, err, args())
	}
	in.DryRun = false
	res, err = Meta(context.Background(), in)
	if err != nil || res.BuildID != "4711" {
		t.Fatal(res, err)
	}
	want := []string{"upload-quest-build", "--app-id", "123", "--app-secret", in.Secret, "--apk", apk, "--channel", "alpha",
		"--age-group", "MIXED_AGES", "--disable-progress-bar", "--notes", `a\nb`}
	if !slices.Equal(args(), want) {
		t.Fatal(args())
	}
	t.Setenv("FAKE_STORE_FAIL", "1")
	_, err = Meta(context.Background(), in)
	if err == nil || !strings.Contains(err.Error(), "refused") || strings.Contains(fmt.Sprint(res, err, progress.String()), in.Secret) {
		t.Fatal(err, progress.String())
	}
}

func TestMetaRefusesBadInput(t *testing.T) {
	apk := filepath.Join(t.TempDir(), "game.apk")
	_ = os.WriteFile(apk, []byte("x"), 0o600)
	good := MetaInput{APK: apk, AppID: "123", Channel: "alpha", AgeGroup: "CHILDREN", DryRun: true}
	for name, change := range map[string]func(*MetaInput){
		"id":         func(in *MetaInput) { in.AppID = "x" },
		"channel":    func(in *MetaInput) { in.Channel = "" },
		"option":     func(in *MetaInput) { in.Channel = "--help" },
		"production": func(in *MetaInput) { in.Channel = "Store:quest3only" },
		"age":        func(in *MetaInput) { in.AgeGroup = "ALL" },
		"file":       func(in *MetaInput) { in.APK = apk + ".zip" },
		"secret":     func(in *MetaInput) { in.DryRun = false },
	} {
		in := good
		change(&in)
		if _, err := Meta(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Errorf("%s: %v", name, err)
		}
	}
	good.Channel, good.Store = "store", true
	if _, err := Meta(context.Background(), good); err != nil {
		t.Fatal(err)
	}
}

func TestPoki(t *testing.T) {
	tool, args := fakeTool(t)
	dir := filepath.Clean(t.TempDir())
	in := PokiInput{Dir: dir, Game: "abc-1", Label: "1.0", Wait: true, DryRun: true, Progress: io.Discard}
	if _, err := Poki(context.Background(), in); err == nil {
		t.Fatal("a folder without index.html was taken")
	}
	page := filepath.Join(dir, "index.html")
	_ = os.WriteFile(page, []byte(`<meta http-equiv="Content-Security-Policy" content="x">`), 0o600)
	if _, err := Poki(context.Background(), in); err == nil {
		t.Fatal("a page with its own policy was taken")
	}
	_ = os.WriteFile(page, []byte("<html>"), 0o600)
	want := []string{"versions", "upload", "--game", "abc-1", "--build-dir", dir, "--format", "json", "--label", "1.0", "--wait"}
	res, err := Poki(context.Background(), in)
	if err != nil || args() != nil || !slices.Equal(res.Command, append([]string{"npx", "--yes", PokiCLI}, want...)) {
		t.Fatal(res, err)
	}
	in.DryRun, in.Tool = false, tool
	res, err = Poki(context.Background(), in)
	if err != nil || !slices.Equal(args(), want) || fmt.Sprint(res.Answer) != "map[data:map[id:v1]]" {
		t.Fatal(res, err, args())
	}
	t.Setenv("FAKE_STORE_FAIL", "1")
	if _, err = Poki(context.Background(), in); err == nil || !strings.Contains(err.Error(), "auth login") {
		t.Fatal(err)
	}
	in.Game = "--game"
	if _, err = Poki(context.Background(), in); err == nil {
		t.Fatal("an option was taken as the game id")
	}
}

func TestSideQuest(t *testing.T) {
	status, seen, body := 200, "", ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		seen, body = r.Method+" "+r.URL.Path, string(raw)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "ok BIG_TOKEN")
	}))
	old := sideQuestAPI
	sideQuestAPI = server.URL
	defer func() { sideQuestAPI = old }()

	in := SideQuestInput{Webhook: "https://sdq.st/release-webhook/BIG_TOKEN", VersionCode: "12", URL: "https://example.com/game.apk", DryRun: true}
	if _, err := SideQuest(context.Background(), in); err != nil || seen != "" {
		t.Fatal(err, seen)
	}
	in.DryRun = false
	for _, webhook := range []string{in.Webhook, "https://sdq.st/version-webhook/VERSION_CODE/BIG_TOKEN"} {
		in.Webhook = webhook
		res, err := SideQuest(context.Background(), in)
		if err != nil || seen != "POST /version-webhook/12/BIG_TOKEN" || body != `{"url":"https://example.com/game.apk"}` || strings.Contains(fmt.Sprint(res), "BIG_TOKEN") {
			t.Fatal(res, err, seen, body)
		}
	}
	status = 500
	if _, err := SideQuest(context.Background(), in); err == nil || strings.Contains(err.Error(), "BIG_TOKEN") {
		t.Fatal(err)
	}
	server.Close()
	if _, err := SideQuest(context.Background(), in); err == nil || strings.Contains(err.Error(), "BIG_TOKEN") {
		t.Fatal(err)
	}
	for _, bad := range []SideQuestInput{
		{Webhook: "https://evil.test/release-webhook/BIG_TOKEN", VersionCode: "1"}, {VersionCode: "1"},
		{Webhook: in.Webhook, VersionCode: "1.0"}, {Webhook: in.Webhook, VersionCode: "1", URL: "http://example.com/a.apk"},
	} {
		if _, err := SideQuest(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") || strings.Contains(err.Error(), "BIG_TOKEN") {
			t.Error(bad.VersionCode, err)
		}
	}
}
