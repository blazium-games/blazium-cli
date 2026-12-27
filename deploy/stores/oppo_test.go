package stores

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOppo(t *testing.T) {
	f := newFakeStore(t)
	swap(t, &oppoAPI, f.URL)
	swap(t, &oppoWait, time.Millisecond)
	in := OppoInput{APK: apkFile(t), DryRun: true}
	if res, err := Oppo(context.Background(), in); err != nil || !res.DryRun || len(f.calls) != 0 {
		t.Fatal(res, err)
	}
	in.DryRun = false
	if _, err := Oppo(context.Background(), in); err == nil || !strings.Contains(err.Error(), "BLAZIUM_OPPO_CLIENT_SECRET") || len(f.calls) != 0 {
		t.Fatal(err)
	}
	in.ClientID, in.ClientSecret = "client", testSecret
	const token, slot, upd, state = "GET /developer/v1/token", "GET /resource/v1/upload/get-upload-url", "POST /resource/v1/app/upd", "POST /resource/v1/app/task-state"
	f.answers[token] = `{"errno":0,"data":{"access_token":"token-of-oppo","expire_in":1}}`
	f.answers[slot] = `{"errno":0,"data":{"upload_url":"SERVER/put","sign":"signed"}}`
	f.answers["POST /put"] = `{"errno":0,"data":{"url":"https://files.example/a.apk","md5":"abc"}}`
	res, err := Oppo(context.Background(), in)
	shown(t, res, err)
	if err != nil || res.Submitted || res.State != "uploaded" || slices.Contains(f.calls, upd) || !strings.Contains(f.bodies["POST /put"], "signed") {
		t.Fatal(res, err)
	}

	// --submit makes a version.
	in.Submit, in.Package, in.VersionCode = true, "com.example.game", "12"
	if _, err := Oppo(context.Background(), in); err == nil || !strings.Contains(err.Error(), "--details") {
		t.Fatal(err)
	}
	details := map[string]any{"apk_url": "not used", "extra": []int{1}}
	for _, name := range oppoFields {
		details[name] = "a & b=c"
	}
	details["online_type"] = 1
	write := func() {
		raw, _ := json.Marshal(details)
		in.Details = filepath.Join(t.TempDir(), "details.json")
		_ = os.WriteFile(in.Details, raw, 0o600)
	}
	write()
	f.answers[upd] = `{"errno":0,"data":{"success":true}}`
	f.answers[state] = `{"errno":0,"data":{"task_state":"2","err_msg":""}}`
	res, err = Oppo(context.Background(), in)
	shown(t, res, err)
	if err != nil || !res.Submitted || res.State != "in review" {
		t.Fatal(res, err)
	}
	form, _ := url.ParseQuery(f.bodies[upd])
	if form.Get("online_type") != "1" || form.Get("extra") != "[1]" || form.Get("pkg_name") != "com.example.game" || form.Get("access_token") != "token-of-oppo" ||
		form.Get("apk_url") != `[{"cpu_code":0,"md5":"abc","url":"https://files.example/a.apk"}]` {
		t.Fatal(form)
	}
	var parts []string
	for name := range form {
		if name != "api_sign" {
			parts = append(parts, name+"="+form.Get(name))
		}
	}
	slices.Sort(parts)
	sum := hmac.New(sha256.New, []byte(testSecret))
	sum.Write([]byte(strings.Join(parts, "&")))
	if form.Get("api_sign") != hex.EncodeToString(sum.Sum(nil)) {
		t.Fatal("wrong signature")
	}

	for call, answer := range map[string]string{
		state: `{"errno":0,"data":{"task_state":3,"err_msg":"wrong signature key"}}`,
		upd:   `{"errno":911,"data":{"message":"bad ` + testSecret + `"}}`,
		slot:  `{"errno":10001,"data":{"message":"no access"}}`,
		token: `400no ` + testSecret,
	} {
		old := f.answers[call]
		f.answers[call] = answer
		res, err = Oppo(context.Background(), in)
		if text := shown(t, res, err); err == nil || strings.HasPrefix(text, "nulloutcome_unknown") {
			t.Error(call, text)
		}
		f.answers[call] = old
	}
	f.answers[upd] = "502"
	if _, err = Oppo(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "outcome_unknown:") {
		t.Fatal(err)
	}
	delete(details, "summary")
	write()
	if _, err = Oppo(context.Background(), in); err == nil || !strings.Contains(err.Error(), "summary") {
		t.Fatal(err)
	}
}
