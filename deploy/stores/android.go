package stores

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	galaxyAPI    = "https://devapi.samsungapps.com"
	galaxyUpload = "https://seller.samsungapps.com/galaxyapi/fileUpload"
	huaweiAPI    = "https://connect-api.cloud.huawei.com/api"
	huaweiParse  = 2 * time.Minute // Huawei asks to wait this long between the upload and the submission.
	amazonAPI    = "https://developer.amazon.com/api/appstore"
	amazonTokens = "https://api.amazon.com/auth/o2/token"

	amazonLarge = int64(300_000_000)

	galaxyID = regexp.MustCompile(`^[0-9]{12}$`)
	amazonID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

const (
	huaweiAudience = "https://oauth-login.cloud.huawei.com/oauth2/v3/token"
	huaweiTries    = 5
	draftNext      = "The update is a draft. Look at it in the developer console and send it to review there, or use --submit next time."
)

// lastStep names a submission that may have worked although no clear answer came.
func lastStep(console string, err error) error {
	if unclear(err) {
		return fmt.Errorf("outcome_unknown: the submission got no clear answer, look in %s before you try again: %w", console, err)
	}
	return fmt.Errorf("the build is uploaded, but %s refused the submission: %w", console, err)
}

// GalaxyInput describes an update of an app in the Samsung Galaxy Store.
type GalaxyInput struct {
	File      string
	ContentID string
	AccountID string
	Key       string // Private key of the service account, or its path.
	GMS       bool   // The app uses Google services.
	Submit    bool
	DryRun    bool
}

// GalaxyStore adds a build to the update of an app. The app has to exist in Seller Portal.
func GalaxyStore(ctx context.Context, in GalaxyInput) (*UploadResult, error) {
	if !galaxyID.MatchString(in.ContentID) {
		return nil, fmt.Errorf("validation: --content-id must be the 12 digits of the app in Seller Portal")
	}
	size, err := checkPackage(in.File, ".apk", ".aab")
	if err != nil {
		return nil, err
	}
	res := &UploadResult{Store: "galaxy-store", App: in.ContentID, File: in.File, Bytes: size, DryRun: in.DryRun}
	var key *rsa.PrivateKey
	if in.Key != "" || !in.DryRun {
		text, err := secretText(in.Key, "-----BEGIN", "BLAZIUM_GALAXY_STORE_KEY")
		if err != nil {
			return nil, err
		}
		if key, err = parseKey[*rsa.PrivateKey](text); err != nil {
			return nil, fmt.Errorf("validation: the key in BLAZIUM_GALAXY_STORE_KEY cannot be used: %w", err)
		}
		if strings.TrimSpace(in.AccountID) == "" {
			return nil, fmt.Errorf("validation: set BLAZIUM_GALAXY_STORE_ACCOUNT to the id of the service account")
		}
	}
	if in.DryRun {
		return res, nil
	}

	now := time.Now()
	token, err := signToken(key, "RS256", "", map[string]any{
		"iss": in.AccountID, "scopes": []string{"publishing"}, "iat": now.Unix(), "exp": now.Add(15 * time.Minute).Unix(),
	})
	if err != nil {
		return nil, err
	}
	var access struct {
		Item struct {
			Token string `json:"accessToken"`
		} `json:"createdItem"`
	}
	signIn := &storeAPI{base: galaxyAPI, header: bearer(token)}
	if _, err := signIn.call(ctx, http.MethodPost, "/auth/accessToken", map[string]any{}, &access); err != nil {
		return nil, fmt.Errorf("sign in with the service account: %w", err)
	}
	if access.Item.Token == "" {
		return nil, fmt.Errorf("denied: Samsung sent no access token")
	}
	api := &storeAPI{base: galaxyAPI, header: bearer(access.Item.Token, "service-account-id", in.AccountID)}

	// Read the app first, so nothing is uploaded for an app that cannot take a build.
	var apps []map[string]any
	if _, err := api.call(ctx, http.MethodGet, "/seller/contentInfo?contentId="+in.ContentID, nil, &apps); err != nil {
		return nil, fmt.Errorf("read the app: %w", err)
	}
	var app map[string]any
	open := false
	for _, a := range apps {
		switch a["contentStatus"] {
		case "REGISTERING":
			app, open = a, true
		case "FOR_SALE":
			if !open {
				app = a
			}
		}
	}
	if app == nil {
		states := []string{}
		for _, a := range apps {
			states = append(states, fmt.Sprint(a["contentStatus"]))
		}
		return nil, fmt.Errorf("conflict: the app takes no build now, its state is %q. It has to be for sale, or in registration", strings.Join(states, ", "))
	}

	fileKey, err := galaxySend(ctx, api, in.File, size)
	if err != nil {
		return nil, fmt.Errorf("upload the file: %w", err)
	}
	binary := map[string]any{"contentId": in.ContentID, "filekey": fileKey, "gms": "N"}
	if list, _ := app["binaryList"].([]any); len(list) > 0 {
		// The new build goes to the same devices as the newest one.
		if last, _ := list[len(list)-1].(map[string]any); last != nil {
			if seq := fmt.Sprint(last["binarySeq"]); last["binarySeq"] != nil && seq != "" {
				binary["binarySeqForDeviceInfo"] = seq
			}
			if last["gms"] == "Y" {
				binary["gms"] = "Y"
			}
		}
	}
	if in.GMS {
		binary["gms"] = "Y"
	}
	if !open {
		update := map[string]any{}
		for name, value := range app {
			update[name] = value
		}
		delete(update, "binaryList")
		delete(update, "contentStatus")
		// null keeps what the store has.
		for _, name := range []string{"addLanguage", "screenshots", "sellCountryList"} {
			update[name] = nil
		}
		if err := galaxyCall(ctx, api, "/seller/contentUpdate", update, nil); err != nil {
			return nil, fmt.Errorf("start the update: %w", err)
		}
	}
	var added struct {
		Data struct {
			Seq any `json:"binarySeq"`
		} `json:"data"`
	}
	if err := galaxyCall(ctx, api, "/seller/v2/content/binary", binary, &added); err != nil {
		return nil, fmt.Errorf("add the build to the update: %w", err)
	}
	if added.Data.Seq != nil {
		res.ID = fmt.Sprint(added.Data.Seq)
	}
	res.State, res.Next = "REGISTERING", draftNext
	if in.Submit {
		if err := galaxyCall(ctx, api, "/seller/contentSubmit", map[string]any{"contentId": in.ContentID}, nil); err != nil {
			return nil, lastStep("Seller Portal", err)
		}
		res.Submitted, res.State, res.Next = true, "", ""
	}
	return res, nil
}

// galaxyCall also finds the errors that Samsung sends with the status 200.
func galaxyCall(ctx context.Context, api *storeAPI, path string, body, answer any) error {
	var raw json.RawMessage
	if _, err := api.call(ctx, http.MethodPost, path, body, &raw); err != nil || len(raw) == 0 {
		return err
	}
	var said struct {
		ResultCode    string `json:"resultCode"`
		ResultMessage string `json:"resultMessage"`
		ErrorCode     any    `json:"errorCode"`
		ErrorMsg      any    `json:"errorMsg"`
	}
	if err := json.Unmarshal(raw, &said); err != nil {
		return err
	}
	if said.ErrorCode != nil && said.ErrorCode != "" {
		return &httpError{400, fmt.Sprintf("%v %v", said.ErrorCode, said.ErrorMsg)}
	}
	if said.ResultCode != "" && said.ResultCode != "0000" {
		return &httpError{400, said.ResultCode + " " + said.ResultMessage}
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(raw, answer)
}

func galaxySend(ctx context.Context, api *storeAPI, path string, size int64) (string, error) {
	var session struct {
		ID string `json:"sessionId"`
	}
	if _, err := api.call(ctx, http.MethodPost, "/seller/createUploadSessionId", nil, &session); err != nil {
		return "", err
	}
	if session.ID == "" || strings.ContainsAny(session.ID, "\r\n") {
		return "", fmt.Errorf("Samsung sent no upload session")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	mark := make([]byte, 16)
	if _, err := rand.Read(mark); err != nil {
		return "", err
	}
	line := "blazium" + hex.EncodeToString(mark)
	name := strings.NewReplacer(`"`, "_", "\r", "_", "\n", "_").Replace(filepath.Base(path))
	head := "--" + line + "\r\nContent-Disposition: form-data; name=\"sessionId\"\r\n\r\n" + session.ID +
		"\r\n--" + line + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + name +
		"\"\r\nContent-Type: application/octet-stream\r\n\r\n"
	tail := "\r\n--" + line + "--\r\n"
	header, err := api.header()
	if err != nil {
		return "", err
	}
	header.Set("Content-Type", "multipart/form-data; boundary="+line)
	var answer struct {
		Key  string `json:"fileKey"`
		Code any    `json:"errorCode"`
		Text any    `json:"errorMsg"`
	}
	body := io.MultiReader(strings.NewReader(head), io.LimitReader(file, size), strings.NewReader(tail))
	if _, err := send(ctx, http.MethodPost, galaxyUpload, body, int64(len(head)+len(tail))+size, header, &answer); err != nil {
		return "", err
	}
	if answer.Key == "" {
		return "", fmt.Errorf("Samsung took no file: %v %v", answer.Code, answer.Text)
	}
	return answer.Key, nil
}

// AppGalleryInput describes a new build of an app in Huawei AppGallery.
type AppGalleryInput struct {
	File           string
	AppID          string
	ServiceAccount string // JSON of the service account, or its path.
	China          bool   // Distribute on the Chinese mainland.
	Submit         bool
	DryRun         bool
	Progress       io.Writer
}

type huaweiAnswer struct {
	Ret struct {
		Code int64  `json:"code"`
		Msg  string `json:"msg"`
	} `json:"ret"`
}

func (a huaweiAnswer) err() error {
	if a.Ret.Code == 0 {
		return nil
	}
	return &httpError{400, fmt.Sprintf("%d %s", a.Ret.Code, a.Ret.Msg)}
}

// AppGallery uploads a build and makes it the package of the next version.
func AppGallery(ctx context.Context, in AppGalleryInput) (*UploadResult, error) {
	if !digits.MatchString(in.AppID) {
		return nil, fmt.Errorf("validation: --app-id must be the number of the app in AppGallery Connect")
	}
	size, err := checkPackage(in.File, ".apk", ".aab")
	if err != nil {
		return nil, err
	}
	limit := int64(4_000_000_000)
	if strings.EqualFold(filepath.Ext(in.File), ".aab") {
		limit = 150_000_000
	}
	if size > limit {
		return nil, fmt.Errorf("validation: AppGallery takes this kind of file only up to %d MB", limit/1_000_000)
	}
	res := &UploadResult{Store: "appgallery", App: in.AppID, File: in.File, Bytes: size, DryRun: in.DryRun}
	var account struct {
		KeyID   string `json:"key_id"`
		Key     string `json:"private_key"`
		Account string `json:"sub_account"`
	}
	var key *rsa.PrivateKey
	if in.ServiceAccount != "" || !in.DryRun {
		text, err := secretText(in.ServiceAccount, "{", "BLAZIUM_APPGALLERY_SERVICE_ACCOUNT")
		if err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(text), &account) != nil || account.KeyID == "" || account.Account == "" {
			return nil, fmt.Errorf("validation: BLAZIUM_APPGALLERY_SERVICE_ACCOUNT is not the JSON of a developer-level service account")
		}
		if key, err = parseKey[*rsa.PrivateKey](account.Key); err != nil {
			return nil, fmt.Errorf("validation: the key of the service account cannot be used: %w", err)
		}
	}
	if in.DryRun {
		return res, nil
	}
	api := &storeAPI{base: huaweiAPI, header: func() (http.Header, error) {
		now := time.Now()
		token, err := signToken(key, "PS256", account.KeyID, map[string]any{
			"aud": huaweiAudience, "iss": account.Account, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		})
		if err != nil {
			return nil, err
		}
		return bearer(token)()
	}}

	file, err := os.Open(in.File)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, file); err != nil {
		return nil, err
	}
	china := "0"
	if in.China {
		china = "1"
	}
	name := filepath.Base(in.File)
	query := url.Values{"appId": {in.AppID}, "fileName": {name}, "sha256": {hex.EncodeToString(sum.Sum(nil))},
		"contentLength": {fmt.Sprint(size)}, "releaseType": {"1"}, "chineseMainlandFlag": {china}}
	var target struct {
		huaweiAnswer
		Info struct {
			Object  string            `json:"objectId"`
			URL     string            `json:"url"`
			Method  string            `json:"method"`
			Headers map[string]string `json:"headers"`
		} `json:"urlInfo"`
	}
	if _, err := api.call(ctx, http.MethodGet, "/publish/v2/upload-url/for-obs?"+query.Encode(), nil, &target); err != nil {
		return nil, fmt.Errorf("ask for the upload address: %w", err)
	}
	if err := target.err(); err != nil {
		return nil, fmt.Errorf("ask for the upload address: %w", err)
	}
	if target.Info.Object == "" || !sameScheme(target.Info.URL, huaweiAPI) {
		return nil, fmt.Errorf("Huawei sent no usable upload address")
	}
	header := http.Header{}
	for k, v := range target.Info.Headers {
		header.Set(k, v)
	}
	if _, err := send(ctx, http.MethodPut, target.Info.URL, io.NewSectionReader(file, 0, size), size, header, nil); err != nil {
		return nil, fmt.Errorf("upload the file: %w", err)
	}
	var set struct {
		huaweiAnswer
		Package []string `json:"pkgVersion"`
	}
	_, err = api.call(ctx, http.MethodPut, "/publish/v2/app-file-info?appId="+in.AppID, map[string]any{
		"fileType": 5, "files": []any{map[string]string{"fileName": name, "fileDestUrl": target.Info.Object}},
	}, &set)
	if err == nil {
		err = set.err()
	}
	if err != nil {
		return nil, fmt.Errorf("add the package to the next version: %w", err)
	}
	if len(set.Package) > 0 {
		res.ID = set.Package[0]
	}
	res.Next = draftNext
	if !in.Submit {
		return res, nil
	}
	fmt.Fprintln(in.Progress, "Huawei reads the package. The submission follows in a few minutes.")
	for try := 1; ; try++ {
		if err := pause(ctx, huaweiParse); err != nil {
			return nil, fmt.Errorf("the build is uploaded, but not submitted: %w", err)
		}
		var said huaweiAnswer
		_, err := api.call(ctx, http.MethodPost, "/publish/v2/app-submit?appId="+in.AppID, nil, &said)
		if err == nil {
			err = said.err()
		}
		if err == nil {
			res.Submitted, res.Next = true, ""
			return res, nil
		}
		// The package is still being read.
		if text := strings.ToLower(said.Ret.Msg); try < huaweiTries && (strings.Contains(text, "compil") || strings.Contains(text, "pars")) {
			continue
		}
		return nil, lastStep("AppGallery Connect", err)
	}
}

// AmazonInput describes an update of an app in the Amazon Appstore.
type AmazonInput struct {
	File         string
	AppID        string // Package name or app id.
	ClientID     string
	ClientSecret string
	APK          string // Id of the APK to replace, when the app has several.
	UseOpen      bool   // Use the upcoming version that is already open.
	Submit       bool
	DryRun       bool
}

type amazonAPK struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	VersionCode int64  `json:"versionCode"`
}

// Amazon replaces the APK of an app in one edit, which is the upcoming version.
func Amazon(ctx context.Context, in AmazonInput) (*UploadResult, error) {
	if !amazonID.MatchString(in.AppID) {
		return nil, fmt.Errorf("validation: --app-id must be the package name or the app id from the Amazon developer console")
	}
	size, err := checkPackage(in.File, ".apk")
	if err != nil {
		return nil, err
	}
	res := &UploadResult{Store: "amazon", App: in.AppID, File: in.File, Bytes: size, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if in.ClientID == "" || in.ClientSecret == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_AMAZON_CLIENT_ID and BLAZIUM_AMAZON_CLIENT_SECRET from a security profile with the App Submission API")
	}
	var access struct {
		Token string `json:"access_token"`
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {in.ClientID}, "client_secret": {in.ClientSecret}, "scope": {"appstore::apps:readwrite"}}
	quick, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if _, err := send(quick, http.MethodPost, amazonTokens, strings.NewReader(form.Encode()), -1,
		http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}, &access); err != nil {
		return nil, fmt.Errorf("sign in with the security profile: %w", err)
	}
	if access.Token == "" {
		return nil, fmt.Errorf("denied: Amazon sent no access token")
	}
	api := &storeAPI{base: amazonAPI + "/v1/applications/" + in.AppID + "/edits", header: bearer(access.Token)}

	var edit struct {
		ID string `json:"id"`
	}
	if _, err := api.call(ctx, http.MethodGet, "", nil, &edit); err != nil {
		return nil, fmt.Errorf("look for an open version: %w", err)
	}
	created := edit.ID == ""
	if !created && !in.UseOpen {
		return nil, fmt.Errorf("conflict: an upcoming version is already open. Use --use-open to put the build into it, or delete it in the developer console")
	}
	if created {
		if _, err := api.call(ctx, http.MethodPost, "", nil, &edit); err != nil {
			return nil, fmt.Errorf("start a version: %w", err)
		}
		if edit.ID == "" {
			return nil, fmt.Errorf("start a version: Amazon sent no id")
		}
	}
	res.ID = edit.ID
	path := "/" + url.PathEscape(edit.ID)
	tag := func(ctx context.Context, path string) (string, error) {
		h, err := api.call(ctx, http.MethodGet, path, nil, nil)
		if err != nil {
			return "", err
		}
		if h.Get("ETag") == "" {
			return "", fmt.Errorf("Amazon sent no ETag")
		}
		return h.Get("ETag"), nil
	}
	discard := func(err error) (*UploadResult, error) {
		if created {
			clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancel()
			if etag, tagErr := tag(clean, path); tagErr == nil {
				_, _ = api.call(clean, http.MethodDelete, path, nil, nil, "If-Match", etag)
			}
		}
		return nil, err
	}

	var apks []amazonAPK
	if _, err := api.call(ctx, http.MethodGet, path+"/apks", nil, &apks); err != nil {
		return discard(fmt.Errorf("read the APKs: %w", err))
	}
	old := in.APK
	if old == "" && len(apks) == 1 {
		old = apks[0].ID
	}
	if old == "" && len(apks) > 1 {
		var have []string
		for _, a := range apks {
			have = append(have, fmt.Sprintf("%s (%s, %d)", a.ID, a.Name, a.VersionCode))
		}
		return discard(fmt.Errorf("validation: the app has several APKs. Choose the one to replace with --apk: %s", strings.Join(have, ", ")))
	}
	if err := amazonSend(ctx, api, tag, path, old, in.File, size); err != nil {
		return discard(err)
	}
	if _, err := api.call(ctx, http.MethodPost, path+"/validate", nil, nil); err != nil {
		var refused *httpError
		if in.Submit || !errors.As(err, &refused) || refused.status != http.StatusForbidden {
			return discard(fmt.Errorf("check the version: %w", err))
		}
		// A draft may still miss something, such as the text about what is new.
		res.State, res.Next = "INCOMPLETE", "Amazon wants more before the review: "+refused.text
		return res, nil
	}
	res.State, res.Next = "DRAFT", draftNext
	if in.Submit {
		etag, err := tag(ctx, path)
		if err != nil {
			return discard(fmt.Errorf("submit the version: %w", err))
		}
		if _, err := api.call(ctx, http.MethodPost, path+"/commit", nil, nil, "If-Match", etag); err != nil {
			return nil, lastStep("the Amazon developer console", err)
		}
		res.Submitted, res.State, res.Next = true, "", ""
	}
	return res, nil
}

func amazonSend(ctx context.Context, api *storeAPI, tag func(context.Context, string) (string, error), path, old, name string, size int64) error {
	file, err := os.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	put := func(method, to, etag string, answer any) error {
		header, err := api.header()
		if err != nil {
			return err
		}
		header.Set("Content-Type", "application/octet-stream")
		header.Set("fileName", filepath.Base(name))
		if etag != "" {
			header.Set("If-Match", etag)
		}
		if _, err := send(ctx, method, api.base+path+to, io.NewSectionReader(file, 0, size), size, header, answer); err != nil {
			return fmt.Errorf("upload the APK: %w", err)
		}
		return nil
	}
	etag, one := "", "/apks/"+url.PathEscape(old)
	if old != "" {
		if etag, err = tag(ctx, path+one); err != nil {
			return fmt.Errorf("read the old APK: %w", err)
		}
	}
	if size <= amazonLarge {
		if old != "" {
			return put(http.MethodPut, one+"/replace", etag, nil)
		}
		return put(http.MethodPost, "/apks/upload", "", nil)
	}
	// A large file is uploaded first and then attached. This has no way to keep the device settings of the old APK.
	var asset struct {
		FileID string `json:"fileId"`
	}
	if err := put(http.MethodPost, "/apks/large/upload", "", &asset); err != nil {
		return err
	}
	if asset.FileID == "" {
		return fmt.Errorf("upload the APK: Amazon sent no file id")
	}
	if old != "" {
		if _, err := api.call(ctx, http.MethodDelete, path+one, nil, nil, "If-Match", etag); err != nil {
			return fmt.Errorf("remove the old APK: %w", err)
		}
	}
	if _, err := api.call(ctx, http.MethodPost, path+"/apks/attach", asset, nil); err != nil {
		return fmt.Errorf("attach the APK: %w", err)
	}
	return nil
}
