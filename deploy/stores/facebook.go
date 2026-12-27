package stores

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	facebookAPI     = "https://graph.facebook.com/v24.0"
	facebookUploads = "https://rupload.facebook.com"
	facebookSession = regexp.MustCompile(`^upload:[A-Za-z0-9_.~%:=&?+/-]+$`)
)

const facebookMax = 400 << 20

// FacebookInput describes one bundle of a Facebook Instant Game.
type FacebookInput struct {
	Zip     string
	App     string
	Token   string // User or System User access token. Secret.
	Comment string
	DryRun  bool
}

// Facebook uploads a bundle with the Graph API. It does not put it live.
func Facebook(ctx context.Context, in FacebookInput) (*UploadResult, error) {
	if !digits.MatchString(in.App) {
		return nil, fmt.Errorf("validation: --app-id must be the number of the app in Meta's App Dashboard")
	}
	size, err := checkZip(in.Zip, "index.html", "fbapp-config.json")
	if err != nil {
		return nil, err
	}
	if size > facebookMax {
		return nil, fmt.Errorf("validation: Facebook takes bundles up to 400 MB. %s has %d MB", in.Zip, size>>20)
	}
	if strings.ContainsAny(in.Comment, "\r\n") {
		return nil, fmt.Errorf("validation: --comment must be one line")
	}
	res := &UploadResult{Store: "facebook-instant", App: in.App, File: in.Zip, Bytes: size, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	token := strings.TrimSpace(in.Token)
	space := ""
	switch {
	case token == "":
		return nil, fmt.Errorf("validation: set BLAZIUM_FACEBOOK_TOKEN to an access token of a System User or of your account")
	case strings.HasPrefix(token, "GG"):
		space = "gg_graph_api"
	case strings.HasPrefix(token, "EAA"):
		space = "fb_game_bundle"
	default:
		return nil, fmt.Errorf("validation: the token in BLAZIUM_FACEBOOK_TOKEN must start with EAA or GG")
	}
	clean := func(err error) error { return hideIn(err, token, url.QueryEscape(token)) }
	name := filepath.Base(in.Zip)
	query := url.Values{"file_name": {name}, "file_length": {fmt.Sprint(size)}, "file_type": {"application/zip"}, "access_token": {token}}
	var session struct {
		ID string `json:"id"`
	}
	start, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if _, err := send(start, http.MethodPost, facebookAPI+"/"+in.App+"/uploads?"+query.Encode(), nil, -1, http.Header{}, &session); err != nil {
		return nil, fmt.Errorf("Facebook refused to start the upload: %w", clean(err))
	}
	if !facebookSession.MatchString(session.ID) {
		return nil, fmt.Errorf("Facebook sent an upload that cannot be used")
	}
	data, err := os.Open(in.Zip)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	header := http.Header{}
	header.Set("Authorization", "OAuth "+token)
	header.Set("Offset", "0")
	header.Set("X-Entity-Length", fmt.Sprint(size))
	header.Set("Type", "BUNDLE")
	header.Set("Name", name)
	if in.Comment != "" {
		header.Set("Comment", in.Comment)
	}
	var raw json.RawMessage
	if _, err := send(ctx, http.MethodPost, facebookUploads+"/"+space+"/"+session.ID, data, size, header, &raw); err != nil {
		if unclear(err) {
			return nil, fmt.Errorf("outcome_unknown: the bundle may be in the App Dashboard under Web Hosting. Look there before you try again: %w", clean(err))
		}
		return nil, fmt.Errorf("Facebook refused the bundle: %w", clean(err))
	}
	var answer map[string]any
	read := json.NewDecoder(bytes.NewReader(raw))
	read.UseNumber() // An id is longer than a float is exact.
	_ = read.Decode(&answer)
	if answer["error"] != nil || answer["success"] == false {
		return nil, fmt.Errorf("Facebook refused the bundle: %s", hideAll(fmt.Sprint(answer), []string{token}))
	}
	if id, ok := answer["bundle_instance_id"]; ok {
		res.ID = fmt.Sprint(id)
	}
	res.Answer, res.State = answer, "uploaded"
	res.Next = "The bundle is under Web Hosting in the App Dashboard. Stage it for testing there, and push it to production when it is ready."
	return res, nil
}
