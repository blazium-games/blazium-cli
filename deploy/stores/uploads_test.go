package stores

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeStore answers "METHOD /path" with fixed texts and keeps what it got.
type fakeStore struct {
	*httptest.Server
	answers map[string]string // A text that starts with three digits is a status and its text.
	etag    bool
	calls   []string
	bodies  map[string]string
	heads   map[string]http.Header
}

func newFakeStore(t *testing.T) *fakeStore {
	t.Helper()
	f := &fakeStore{answers: map[string]string{}, bodies: map[string]string{}, heads: map[string]http.Header{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		call := r.Method + " " + r.URL.Path
		f.calls = append(f.calls, call)
		f.bodies[call] = string(raw)
		f.heads[call] = r.Header.Clone()
		f.heads[call].Set("X-Query", r.URL.RawQuery)
		answer, ok := f.answers[call]
		if !ok {
			w.WriteHeader(404)
			return
		}
		if f.etag {
			w.Header().Set("ETag", `"tag"`)
		}
		if len(answer) >= 3 {
			if status, err := strconv.Atoi(answer[:3]); err == nil {
				w.WriteHeader(status)
				_, _ = io.WriteString(w, answer[3:])
				return
			}
		}
		_, _ = io.WriteString(w, strings.ReplaceAll(answer, "SERVER", f.URL))
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeStore) last() string { return f.calls[len(f.calls)-1] }

func swap[T any](t *testing.T, target *T, value T) {
	t.Helper()
	old := *target
	*target = value
	t.Cleanup(func() { *target = old })
}

func pemKey(t *testing.T, key any) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func rsaKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key, pemKey(t, key)
}

// readToken checks the signature of a token and returns its parts.
func readToken(t *testing.T, header string, public any) (head, claims map[string]any) {
	t.Helper()
	parts := strings.Split(strings.TrimPrefix(header, "Bearer "), ".")
	if len(parts) != 3 {
		t.Fatal("not a token")
	}
	for i, into := range []*map[string]any{&head, &claims} {
		raw, err := base64.RawURLEncoding.DecodeString(parts[i])
		if err != nil || json.Unmarshal(raw, into) != nil {
			t.Fatal(err)
		}
	}
	signature, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	ok := false
	switch key := public.(type) {
	case *ecdsa.PublicKey:
		ok = head["alg"] == "ES256" && len(signature) == 64 &&
			ecdsa.Verify(key, sum[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:]))
	case *rsa.PublicKey:
		if head["alg"] == "PS256" {
			ok = rsa.VerifyPSS(key, crypto.SHA256, sum[:], signature, &rsa.PSSOptions{SaltLength: 32}) == nil
		} else {
			ok = head["alg"] == "RS256" && rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], signature) == nil
		}
	}
	if !ok {
		t.Fatalf("the signature is wrong: %v", head)
	}
	return head, claims
}

func zipFile(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for n, text := range files {
		part, _ := w.Create(n)
		_, _ = io.WriteString(part, text)
	}
	_ = w.Close()
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func apkFile(t *testing.T) string {
	return zipFile(t, "game.apk", map[string]string{"AndroidManifest.xml": "x", "classes.dex": "y"})
}

func ipaFile(t *testing.T, system string) string {
	return zipFile(t, "game.ipa", map[string]string{"Payload/Game.app/Info.plist": `<?xml version="1.0"?><plist version="1.0"><dict>
<key>CFBundleShortVersionString</key><string>1.2.0</string><key>CFBundleVersion</key><string>34</string>
<key>CFBundleSupportedPlatforms</key><array><string>` + system + `</string></array></dict></plist>`})
}

func newApple(t *testing.T) (*fakeStore, *ecdsa.PrivateKey, AppStoreInput) {
	t.Helper()
	f := newFakeStore(t)
	swap(t, &appleAPI, f.URL)
	swap(t, &applePoll, time.Millisecond)
	swap(t, &playBackoff, time.Millisecond)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	in := AppStoreInput{File: ipaFile(t, "iPhoneOS"), AppID: "123", Key: pemKey(t, key), KeyID: "K1", IssuerID: "I1", Progress: io.Discard}
	info, _ := os.Stat(in.File)
	f.answers["POST /v1/buildUploads"] = `{"data":{"id":"u1"}}`
	f.answers["POST /v1/buildUploadFiles"] = fmt.Sprintf(`{"data":{"id":"f1","attributes":{"uploadOperations":[
		{"method":"PUT","url":"SERVER/part1?sig=signed-secret","offset":0,"length":100,"requestHeaders":[{"name":"X-Part","value":"one"}]},
		{"method":"PUT","url":"SERVER/part2?sig=signed-secret","offset":100,"length":%d}]}}}`, info.Size()-100)
	f.answers["PUT /part1"], f.answers["PUT /part2"] = "", ""
	f.answers["PATCH /v1/buildUploadFiles/f1"] = `{}`
	f.answers["GET /v1/buildUploads/u1"] = `{"data":{"attributes":{"state":{"state":"COMPLETE"}}}}`
	f.answers["DELETE /v1/buildUploads/u1"] = "204"
	return f, key, in
}

func TestAppStoreUploadsTheParts(t *testing.T) {
	f, key, in := newApple(t)
	in.Wait = true
	res, err := AppStore(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(in.File)
	if f.bodies["PUT /part1"]+f.bodies["PUT /part2"] != string(want) {
		t.Fatal("the parts are not the file")
	}
	if res.Version != "1.2.0" || res.Build != "34" || res.State != "COMPLETE" || res.Submitted {
		t.Fatalf("%+v", res)
	}
	head, claims := readToken(t, f.heads["POST /v1/buildUploads"].Get("Authorization"), &key.PublicKey)
	if head["kid"] != "K1" || claims["iss"] != "I1" || claims["aud"] != "appstoreconnect-v1" || claims["exp"].(float64)-claims["iat"].(float64) > 1200 {
		t.Fatal(head, claims)
	}
	if f.heads["PUT /part1"].Get("Authorization") != "" || f.heads["PUT /part1"].Get("X-Part") != "one" {
		t.Fatal("the upload address got the token, or not its own headers")
	}
	if body := f.bodies["POST /v1/buildUploads"]; !strings.Contains(body, `"platform":"IOS"`) || !strings.Contains(body, `"id":"123"`) {
		t.Fatal(body)
	}
}

func TestAppStoreFailures(t *testing.T) {
	f, _, in := newApple(t)
	f.answers["PUT /part2"] = "403no"
	_, err := AppStore(context.Background(), in)
	if err == nil || f.last() != "DELETE /v1/buildUploads/u1" || strings.Contains(err.Error(), "signed-secret") {
		t.Fatal(err, f.calls)
	}
	f, _, in = newApple(t)
	f.answers["PATCH /v1/buildUploadFiles/f1"] = "503"
	if _, err = AppStore(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "outcome_unknown:") || slices.Contains(f.calls, "DELETE /v1/buildUploads/u1") {
		t.Fatal(err, f.calls)
	}
	f, _, in = newApple(t)
	in.Wait = true
	f.answers["GET /v1/buildUploads/u1"] = `{"data":{"attributes":{"state":{"state":"FAILED","errors":[{"code":"90062","description":"used version"}]}}}}`
	if _, err = AppStore(context.Background(), in); err == nil || !strings.Contains(err.Error(), "90062 used version") {
		t.Fatal(err)
	}
}

func TestAppStoreRefusesBadInput(t *testing.T) {
	f, _, good := newApple(t)
	_, rsaText := rsaKey(t)
	pkg := filepath.Join(t.TempDir(), "game.pkg")
	_ = os.WriteFile(pkg, []byte("x"), 0o600)
	for name, change := range map[string]func(*AppStoreInput){
		"id":        func(in *AppStoreInput) { in.AppID = "com.example" },
		"file":      func(in *AppStoreInput) { in.File = "missing.ipa" },
		"simulator": func(in *AppStoreInput) { in.File = ipaFile(t, "iPhoneSimulator") },
		"version":   func(in *AppStoreInput) { in.Version = "9" },
		"pkg":       func(in *AppStoreInput) { in.File = pkg },
		"no key":    func(in *AppStoreInput) { in.Key = "" },
		"key id":    func(in *AppStoreInput) { in.KeyID = "" },
		"rsa":       func(in *AppStoreInput) { in.Key = rsaText },
		"pasted":    func(in *AppStoreInput) { in.Key = "very-secret" },
	} {
		in := good
		change(&in)
		_, err := AppStore(context.Background(), in)
		if err == nil || !strings.HasPrefix(err.Error(), "validation:") || strings.Contains(err.Error(), "very-secret") {
			t.Errorf("%s: %v", name, err)
		}
	}
	good.DryRun, good.Key = true, ""
	if res, err := AppStore(context.Background(), good); err != nil || !res.DryRun || len(f.calls) != 0 {
		t.Fatal(res, err, f.calls)
	}
}

func newGalaxy(t *testing.T) (*fakeStore, *rsa.PrivateKey, GalaxyInput) {
	t.Helper()
	f := newFakeStore(t)
	swap(t, &galaxyAPI, f.URL)
	swap(t, &galaxyUpload, f.URL+"/upload")
	key, text := rsaKey(t)
	f.answers["POST /auth/accessToken"] = `{"ok":true,"createdItem":{"accessToken":"secret-access"}}`
	f.answers["GET /seller/contentInfo"] = `[{"contentId":"000012345678","contentStatus":"FOR_SALE","appTitle":"Hat","defaultLanguageCode":"ENG","paid":"N",
		"publicationType":"01","screenshots":[{"a":1}],"binaryList":[{"binarySeq":"1","gms":"N"},{"binarySeq":"2","gms":"Y"}]}]`
	f.answers["POST /seller/createUploadSessionId"] = `{"url":"x","sessionId":"s1"}`
	f.answers["POST /upload"] = `{"fileKey":"k1","errorCode":null}`
	f.answers["POST /seller/contentUpdate"] = `{"contentStatus":"REGISTERING"}`
	f.answers["POST /seller/v2/content/binary"] = `{"resultCode":"0000","data":{"binarySeq":"3"}}`
	f.answers["POST /seller/contentSubmit"] = "204"
	return f, key, GalaxyInput{File: apkFile(t), ContentID: "000012345678", AccountID: "acc", Key: text}
}

func TestGalaxyStore(t *testing.T) {
	f, key, in := newGalaxy(t)
	res, err := GalaxyStore(context.Background(), in)
	if err != nil || res.ID != "3" || res.Submitted || slices.Contains(f.calls, "POST /seller/contentSubmit") {
		t.Fatal(res, err, f.calls)
	}
	_, claims := readToken(t, f.heads["POST /auth/accessToken"].Get("Authorization"), &key.PublicKey)
	if claims["iss"] != "acc" || fmt.Sprint(claims["scopes"]) != "[publishing]" {
		t.Fatal(claims)
	}
	if h := f.heads["POST /upload"]; h.Get("Service-Account-Id") != "acc" || h.Get("Authorization") != "Bearer secret-access" {
		t.Fatal(h)
	}
	want, _ := os.ReadFile(in.File)
	if body := f.bodies["POST /upload"]; !strings.Contains(body, string(want)) || !strings.Contains(body, "\r\n\r\ns1\r\n") {
		t.Fatal("the upload form is wrong")
	}
	var update, binary map[string]any
	_ = json.Unmarshal([]byte(f.bodies["POST /seller/contentUpdate"]), &update)
	_ = json.Unmarshal([]byte(f.bodies["POST /seller/v2/content/binary"]), &binary)
	if v, there := update["screenshots"]; !there || v != nil || update["paid"] != "N" || update["binaryList"] != nil {
		t.Fatal(update)
	}
	if binary["gms"] != "Y" || binary["binarySeqForDeviceInfo"] != "2" || binary["filekey"] != "k1" {
		t.Fatal(binary)
	}

	in.Submit = true
	if res, err = GalaxyStore(context.Background(), in); err != nil || !res.Submitted {
		t.Fatal(res, err)
	}
	f.answers["POST /seller/contentSubmit"] = "502"
	if _, err = GalaxyStore(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "outcome_unknown:") {
		t.Fatal(err)
	}
	f.answers["POST /seller/v2/content/binary"] = `{"resultCode":"4000","resultMessage":"same version"}`
	if _, err = GalaxyStore(context.Background(), in); err == nil || !strings.Contains(err.Error(), "same version") || strings.Contains(err.Error(), "secret-access") {
		t.Fatal(err)
	}
}

func TestGalaxyStoreKeepsAnOpenUpdateAndStopsInReview(t *testing.T) {
	f, _, in := newGalaxy(t)
	f.answers["GET /seller/contentInfo"] = `[{"contentStatus":"FOR_SALE"},{"contentStatus":"REGISTERING","binaryList":[]}]`
	if _, err := GalaxyStore(context.Background(), in); err != nil || slices.Contains(f.calls, "POST /seller/contentUpdate") {
		t.Fatal(err, f.calls)
	}
	f.calls = nil
	f.answers["GET /seller/contentInfo"] = `[{"contentStatus":"UNDER_REVIEW"}]`
	if _, err := GalaxyStore(context.Background(), in); err == nil || slices.Contains(f.calls, "POST /upload") {
		t.Fatal(err, f.calls)
	}
}

func newHuawei(t *testing.T) (*fakeStore, *rsa.PrivateKey, AppGalleryInput) {
	t.Helper()
	f := newFakeStore(t)
	swap(t, &huaweiAPI, f.URL)
	swap(t, &huaweiParse, time.Millisecond)
	key, text := rsaKey(t)
	account, _ := json.Marshal(map[string]string{"key_id": "k1", "private_key": text, "sub_account": "sub"})
	f.answers["GET /publish/v2/upload-url/for-obs"] = `{"ret":{"code":0},"urlInfo":{"objectId":"obj","url":"SERVER/obs?sig=signed-secret","method":"PUT","headers":{"x-amz":"a"}}}`
	f.answers["PUT /obs"] = ""
	f.answers["PUT /publish/v2/app-file-info"] = `{"ret":{"code":0},"pkgVersion":["p1"]}`
	f.answers["POST /publish/v2/app-submit"] = `{"ret":{"code":0}}`
	return f, key, AppGalleryInput{File: apkFile(t), AppID: "99", ServiceAccount: string(account), Progress: io.Discard}
}

func TestAppGallery(t *testing.T) {
	f, key, in := newHuawei(t)
	res, err := AppGallery(context.Background(), in)
	if err != nil || res.ID != "p1" || res.Submitted || f.last() != "PUT /publish/v2/app-file-info" {
		t.Fatal(res, err, f.calls)
	}
	want, _ := os.ReadFile(in.File)
	if f.bodies["PUT /obs"] != string(want) || f.heads["PUT /obs"].Get("X-Amz") != "a" || f.heads["PUT /obs"].Get("Authorization") != "" {
		t.Fatal(f.heads["PUT /obs"])
	}
	head, claims := readToken(t, f.heads["PUT /publish/v2/app-file-info"].Get("Authorization"), &key.PublicKey)
	if head["kid"] != "k1" || head["alg"] != "PS256" || claims["iss"] != "sub" || claims["aud"] != huaweiAudience {
		t.Fatal(head, claims)
	}
	if q := f.heads["GET /publish/v2/upload-url/for-obs"].Get("X-Query"); !strings.Contains(q, "chineseMainlandFlag=0") || !strings.Contains(q, fmt.Sprintf("contentLength=%d", len(want))) {
		t.Fatal(q)
	}
	in.Submit = true
	if res, err = AppGallery(context.Background(), in); err != nil || !res.Submitted {
		t.Fatal(res, err)
	}
	f.calls = nil
	f.answers["POST /publish/v2/app-submit"] = `{"ret":{"code":204144660,"msg":"The software package is being compiled"}}`
	if _, err = AppGallery(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "the build is uploaded") || len(f.calls) != 3+huaweiTries {
		t.Fatal(err, f.calls)
	}
	f.answers["PUT /obs"] = "403"
	if _, err = AppGallery(context.Background(), in); err == nil || strings.Contains(err.Error(), "signed-secret") {
		t.Fatal(err)
	}
	f.answers["GET /publish/v2/upload-url/for-obs"] = `{"ret":{"code":1,"msg":"no permission"}}`
	if _, err = AppGallery(context.Background(), in); err == nil || !strings.Contains(err.Error(), "no permission") {
		t.Fatal(err)
	}
}

const amazonEdits = "/v1/applications/com.example.game/edits"

func newAmazon(t *testing.T) (*fakeStore, AmazonInput) {
	t.Helper()
	f := newFakeStore(t)
	f.etag = true
	swap(t, &amazonAPI, f.URL)
	swap(t, &amazonTokens, f.URL+"/token")
	f.answers["POST /token"] = `{"access_token":"secret-access"}`
	f.answers["GET "+amazonEdits] = `{}`
	f.answers["POST "+amazonEdits] = `{"id":"e1"}`
	f.answers["GET "+amazonEdits+"/e1"] = `{"id":"e1"}`
	f.answers["GET "+amazonEdits+"/e1/apks"] = `[{"id":"a1","versionCode":3,"name":"old"}]`
	f.answers["GET "+amazonEdits+"/e1/apks/a1"] = `{"id":"a1"}`
	f.answers["PUT "+amazonEdits+"/e1/apks/a1/replace"] = `{}`
	f.answers["POST "+amazonEdits+"/e1/validate"] = `{}`
	f.answers["POST "+amazonEdits+"/e1/commit"] = `{}`
	f.answers["DELETE "+amazonEdits+"/e1"] = "204"
	return f, AmazonInput{File: apkFile(t), AppID: "com.example.game", ClientID: "cid", ClientSecret: "client-secret-value"}
}

func TestAmazon(t *testing.T) {
	f, in := newAmazon(t)
	res, err := Amazon(context.Background(), in)
	if err != nil || res.State != "DRAFT" || res.Submitted || f.last() != "POST "+amazonEdits+"/e1/validate" {
		t.Fatal(res, err, f.calls)
	}
	want, _ := os.ReadFile(in.File)
	put := "PUT " + amazonEdits + "/e1/apks/a1/replace"
	if f.bodies[put] != string(want) || f.heads[put].Get("If-Match") != `"tag"` || f.heads[put].Get("Filename") != "game.apk" {
		t.Fatal(f.heads[put])
	}
	in.Submit = true
	if res, err = Amazon(context.Background(), in); err != nil || !res.Submitted || f.heads["POST "+amazonEdits+"/e1/commit"].Get("If-Match") != `"tag"` {
		t.Fatal(res, err)
	}
	f.answers["POST "+amazonEdits+"/e1/commit"] = "500"
	if _, err = Amazon(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "outcome_unknown:") || f.last() != "POST "+amazonEdits+"/e1/commit" {
		t.Fatal(err, f.last())
	}
	in.Submit = false
	f.answers["POST "+amazonEdits+"/e1/validate"] = "403release notes are missing"
	if res, err = Amazon(context.Background(), in); err != nil || res.State != "INCOMPLETE" || !strings.Contains(res.Next, "release notes") {
		t.Fatal(res, err)
	}
	f.answers[put] = "400bad apk"
	if _, err = Amazon(context.Background(), in); err == nil || f.last() != "DELETE "+amazonEdits+"/e1" || strings.Contains(err.Error(), "secret") {
		t.Fatal(err, f.last())
	}
}

func TestAmazonLeavesAnOpenVersionAlone(t *testing.T) {
	f, in := newAmazon(t)
	f.answers["GET "+amazonEdits] = `{"id":"e1"}`
	if _, err := Amazon(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "conflict:") || f.last() != "GET "+amazonEdits {
		t.Fatal(err, f.calls)
	}
	in.UseOpen = true
	f.answers["GET "+amazonEdits+"/e1/apks"] = `[{"id":"a1"},{"id":"a2"}]`
	if _, err := Amazon(context.Background(), in); err == nil || !strings.Contains(err.Error(), "--apk") || slices.Contains(f.calls, "DELETE "+amazonEdits+"/e1") {
		t.Fatal(err, f.calls)
	}
	in.APK = "a1"
	if _, err := Amazon(context.Background(), in); err != nil {
		t.Fatal(err)
	}
}

func TestAmazonLargeFile(t *testing.T) {
	f, in := newAmazon(t)
	swap(t, &amazonLarge, 10)
	f.answers["POST "+amazonEdits+"/e1/apks/large/upload"] = `{"fileId":"big"}`
	f.answers["DELETE "+amazonEdits+"/e1/apks/a1"] = "204"
	f.answers["POST "+amazonEdits+"/e1/apks/attach"] = `{}`
	if _, err := Amazon(context.Background(), in); err != nil || f.bodies["POST "+amazonEdits+"/e1/apks/attach"] != `{"fileId":"big"}` {
		t.Fatal(err, f.calls)
	}
}

func TestAndroidStoresRefuseBadInputAndDryRun(t *testing.T) {
	g, _, galaxy := newGalaxy(t)
	h, _, huawei := newHuawei(t)
	a, amazon := newAmazon(t)
	notAPK := zipFile(t, "game.apk", map[string]string{"x": "y"})
	ctx := context.Background()
	for name, change := range map[string]func(*GalaxyInput, *AppGalleryInput, *AmazonInput){
		"id": func(g *GalaxyInput, h *AppGalleryInput, a *AmazonInput) {
			g.ContentID, h.AppID, a.AppID = "1", "x", "../x"
		},
		"key": func(g *GalaxyInput, h *AppGalleryInput, a *AmazonInput) {
			g.Key, h.ServiceAccount, a.ClientSecret = "very-secret", `{"private_key":"very-secret"}`, ""
		},
		"file": func(g *GalaxyInput, h *AppGalleryInput, a *AmazonInput) {
			g.File, h.File, a.File = notAPK, notAPK, "game.aab"
		},
	} {
		gin, hin, ain := galaxy, huawei, amazon
		change(&gin, &hin, &ain)
		_, e1 := GalaxyStore(ctx, gin)
		_, e2 := AppGallery(ctx, hin)
		_, e3 := Amazon(ctx, ain)
		for i, err := range []error{e1, e2, e3} {
			if err == nil || !strings.HasPrefix(err.Error(), "validation:") || strings.Contains(err.Error(), "very-secret") {
				t.Errorf("%s %d: %v", name, i, err)
			}
		}
	}
	galaxy.DryRun, huawei.DryRun, amazon.DryRun = true, true, true
	galaxy.Key, huawei.ServiceAccount, amazon.ClientSecret = "", "", ""
	r1, e1 := GalaxyStore(ctx, galaxy)
	r2, e2 := AppGallery(ctx, huawei)
	r3, e3 := Amazon(ctx, amazon)
	if e1 != nil || e2 != nil || e3 != nil || !r1.DryRun || !r2.DryRun || !r3.DryRun || r3.Bytes == 0 {
		t.Fatal(e1, e2, e3)
	}
	if n := len(g.calls) + len(h.calls) + len(a.calls); n != 0 {
		t.Fatal("a store was contacted")
	}
}

func TestMicrosoft(t *testing.T) {
	tool, args := fakeTool(t)
	pack := filepath.Join(t.TempDir(), "game.msix")
	_ = os.WriteFile(pack, []byte("x"), 0o600)
	in := MicrosoftInput{Package: pack, AppID: "9NBLGGH4R315", Tool: tool, DryRun: true, Progress: io.Discard}
	want := []string{"publish", pack, "--appId", in.AppID, "--noCommit"}
	res, err := Microsoft(context.Background(), in)
	if err != nil || args() != nil || !slices.Equal(res.Command[1:], want) {
		t.Fatal(res, err)
	}
	in.DryRun = false
	if _, err = Microsoft(context.Background(), in); err != nil || !slices.Equal(args(), want) {
		t.Fatal(err, args())
	}
	in.Submit, in.Rollout, in.Flight = true, 12.5, "f1"
	if _, err = Microsoft(context.Background(), in); err != nil ||
		!slices.Equal(args(), []string{"publish", pack, "--appId", in.AppID, "--flightId", "f1", "--packageRolloutPercentage", "12.5"}) {
		t.Fatal(err, args())
	}
	t.Setenv("FAKE_STORE_FAIL", "1")
	if _, err = Microsoft(context.Background(), in); err == nil || !strings.Contains(err.Error(), "msstore reconfigure") {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*MicrosoftInput){
		"exe":     func(in *MicrosoftInput) { in.Package = tool },
		"id":      func(in *MicrosoftInput) { in.AppID = "--help" },
		"rollout": func(in *MicrosoftInput) { in.Rollout = 101 },
		"flight":  func(in *MicrosoftInput) { in.Flight = "--help" },
	} {
		bad := in
		change(&bad)
		if _, err := Microsoft(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
