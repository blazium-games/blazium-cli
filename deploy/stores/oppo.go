package stores

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	oppoAPI     = "https://oop-openapi-cn.heytapmobi.com"
	oppoWait    = 10 * time.Second
	oppoPackage = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
	// Fields that OPPO wants for every kind of app. The rest depends on the kind, and OPPO names what is missing.
	oppoFields = []string{"app_name", "second_category_id", "third_category_id", "summary", "detail_desc", "update_desc",
		"privacy_source_url", "icon_url", "pic_url", "online_type", "test_desc", "business_username", "business_email",
		"business_mobile", "age_level", "adaptive_equipment"}
)

// OppoInput describes one APK for the OPPO App Market.
type OppoInput struct {
	APK          string
	Package      string
	VersionCode  string
	Details      string // JSON file with the fields of OPPO's page "Publish version". Needed for Submit.
	ClientID     string
	ClientSecret string // Secret.
	Submit       bool
	DryRun       bool
}

// Oppo uploads an APK. With Submit, it makes a new version from it, which OPPO reviews.
func Oppo(ctx context.Context, in OppoInput) (*UploadResult, error) {
	size, err := checkPackage(in.APK, ".apk")
	if err != nil {
		return nil, err
	}
	fields := map[string]string{}
	if in.Submit {
		if !oppoPackage.MatchString(in.Package) || !digits.MatchString(in.VersionCode) {
			return nil, fmt.Errorf("validation: --submit needs --package, such as com.example.game, and --version-code of the APK")
		}
		if fields, err = oppoDetails(in.Details); err != nil {
			return nil, err
		}
	}
	res := &UploadResult{Store: "oppo", App: in.Package, File: in.APK, Bytes: size, Build: in.VersionCode, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if strings.TrimSpace(in.ClientID) == "" || strings.TrimSpace(in.ClientSecret) == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_OPPO_CLIENT_ID and BLAZIUM_OPPO_CLIENT_SECRET to the values under My API on OPPO's platform")
	}
	o := &oppo{secret: in.ClientSecret}
	var token struct {
		Text string `json:"access_token"`
	}
	query := url.Values{"client_id": {in.ClientID}, "client_secret": {in.ClientSecret}}
	if err := o.read(ctx, http.MethodGet, "/developer/v1/token?"+query.Encode(), nil, &token); err != nil {
		return nil, fmt.Errorf("OPPO did not accept the client: %w", err)
	}
	if token.Text == "" {
		return nil, fmt.Errorf("OPPO sent no access token")
	}
	o.token = token.Text
	var up struct {
		URL  string `json:"upload_url"`
		Sign string `json:"sign"`
	}
	if err := o.read(ctx, http.MethodGet, "/resource/v1/upload/get-upload-url?"+o.sign(nil).Encode(), nil, &up); err != nil {
		return nil, fmt.Errorf("OPPO refused to start the upload: %w", err)
	}
	if !sameScheme(up.URL, oppoAPI) || up.Sign == "" {
		return nil, fmt.Errorf("OPPO sent an upload that cannot be used")
	}
	body, kind, length, done, err := formFiles([][2]string{{"type", "apk"}, {"sign", up.Sign}}, [][2]string{{"file", in.APK}})
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	defer done()
	var file struct {
		URL string `json:"url"`
		MD5 string `json:"md5"`
	}
	var answer oppoAnswer
	if _, err := send(ctx, http.MethodPost, up.URL, body, length, http.Header{"Content-Type": {kind}}, &answer); err != nil {
		return nil, fmt.Errorf("upload to OPPO: %w", o.clean(err))
	}
	if err := o.data(&answer, &file); err != nil {
		return nil, fmt.Errorf("OPPO refused the file: %w", err)
	}
	if file.URL == "" || file.MD5 == "" {
		return nil, fmt.Errorf("OPPO sent no address for the file")
	}
	res.State, res.Answer = "uploaded", map[string]string{"url": file.URL, "md5": file.MD5}
	if !in.Submit {
		res.Next = "The file is on OPPO's server, but no version uses it. OPPO's API has no draft. Send it to review with --submit and --details."
		return res, nil
	}
	apk, _ := json.Marshal([]map[string]any{{"url": file.URL, "md5": file.MD5, "cpu_code": 0}})
	fields["pkg_name"], fields["version_code"], fields["apk_url"] = in.Package, in.VersionCode, string(apk)
	if err := o.read(ctx, http.MethodPost, "/resource/v1/app/upd", o.sign(fields), nil); err != nil {
		if unclear(err) {
			return nil, fmt.Errorf("outcome_unknown: the version may be in review. Look at OPPO's platform before you try again: %w", err)
		}
		return nil, fmt.Errorf("OPPO refused the version: %w", err)
	}
	res.Submitted, res.State = true, "waiting"
	for try := 0; try < 30; try++ {
		if pause(ctx, oppoWait) != nil {
			break
		}
		var task struct {
			State any    `json:"task_state"`
			Error string `json:"err_msg"`
		}
		if o.read(ctx, http.MethodPost, "/resource/v1/app/task-state", o.sign(map[string]string{"pkg_name": in.Package, "version_code": in.VersionCode}), &task) != nil {
			continue
		}
		switch fmt.Sprint(task.State) {
		case "2":
			res.State = "in review"
			return res, nil
		case "3":
			return nil, fmt.Errorf("OPPO refused the version: %s", hideAll(task.Error, []string{o.secret, o.token}))
		}
	}
	res.Next = "OPPO still reads the package. Look at the version on OPPO's platform."
	return res, nil
}

func oppoDetails(path string) (map[string]string, error) {
	if path == "" {
		return nil, fmt.Errorf("validation: --submit needs --details with a JSON file. OPPO wants all texts, pictures and contacts again with each version: https://open.oppomobile.com/documentation/page/info?id=10999")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("validation: %s cannot be read", path)
	}
	var values map[string]any
	read := json.NewDecoder(strings.NewReader(string(raw)))
	read.UseNumber()
	if err := read.Decode(&values); err != nil {
		return nil, fmt.Errorf("validation: %s is not a JSON object: %w", path, err)
	}
	fields := map[string]string{}
	for name, value := range values {
		switch v := value.(type) {
		case nil:
		case string:
			fields[name] = v
		case json.Number:
			fields[name] = v.String()
		default: // OPPO wants objects and lists as JSON text.
			text, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			fields[name] = string(text)
		}
	}
	for _, name := range []string{"access_token", "timestamp", "api_sign", "pkg_name", "version_code", "apk_url"} {
		delete(fields, name)
	}
	var missing []string
	for _, name := range oppoFields {
		if strings.TrimSpace(fields[name]) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("validation: %s has no %s", path, strings.Join(missing, ", "))
	}
	return fields, nil
}

type oppo struct{ secret, token string }

type oppoAnswer struct {
	Code int             `json:"errno"`
	Data json.RawMessage `json:"data"`
}

// sign adds the common parameters: HMAC-SHA256 over all of them, sorted by name.
func (o *oppo) sign(fields map[string]string) url.Values {
	all := url.Values{"access_token": {o.token}, "timestamp": {strconv.FormatInt(time.Now().Unix(), 10)}}
	for name, value := range fields {
		all.Set(name, value)
	}
	var parts []string
	for name := range all {
		parts = append(parts, name)
	}
	slices.Sort(parts)
	for i, name := range parts {
		parts[i] = name + "=" + all.Get(name)
	}
	sum := hmac.New(sha256.New, []byte(o.secret))
	sum.Write([]byte(strings.Join(parts, "&")))
	all.Set("api_sign", hex.EncodeToString(sum.Sum(nil)))
	return all
}

func (o *oppo) clean(err error) error { return hideIn(err, o.secret, o.token) }

// data reads the answer. OPPO answers with 200 and an error number when it refuses.
func (o *oppo) data(answer *oppoAnswer, into any) error {
	if answer.Code != 0 {
		var said struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(answer.Data, &said)
		return &httpError{200, fmt.Sprintf("error %d: %s", answer.Code, hideAll(said.Message, []string{o.secret, o.token}))}
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(answer.Data, into)
}

func (o *oppo) read(ctx context.Context, method, path string, form url.Values, into any) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var answer oppoAnswer
	header := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}
	if _, err := send(ctx, method, oppoAPI+path, strings.NewReader(form.Encode()), -1, header, &answer); err != nil {
		return o.clean(err)
	}
	return o.data(&answer, into)
}
