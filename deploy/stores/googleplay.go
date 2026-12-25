// Package stores uploads builds to stores through their official APIs and tools.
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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	playScope       = "https://www.googleapis.com/auth/androidpublisher"
	playBundleType  = "application/octet-stream"
	playUploadTries = 6
)

var (
	playAPI     = "https://androidpublisher.googleapis.com"
	playTokens  = "https://oauth2.googleapis.com/token"
	playBackoff = time.Second

	androidPackage = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
	playStatuses   = []string{"draft", "completed", "inProgress"}
)

// PlayInput describes one release of an app bundle on Google Play.
type PlayInput struct {
	Bundle         string
	Package        string
	ServiceAccount string // JSON key, or the path of a file with it.
	Track          string
	Status         string
	UserFraction   float64
	Name           string
	Notes          []string // "<language>=<text>"
	CancelReview   bool
	HoldReview     bool
	DryRun         bool
}

// PlayResult is what was, or would be, released.
type PlayResult struct {
	Package     string         `json:"package"`
	Track       string         `json:"track"`
	Release     map[string]any `json:"release"`
	Bytes       int64          `json:"bytes"`
	VersionCode int64          `json:"version_code,omitempty"`
	EditID      string         `json:"edit_id,omitempty"`
	DryRun      bool           `json:"dry_run"`
}

type playKey struct {
	Type       string `json:"type"`
	Email      string `json:"client_email"`
	PrivateKey string `json:"private_key"`
	KeyID      string `json:"private_key_id"`
}

type playClient struct {
	http  *http.Client
	token string
}

type playError struct {
	status int
	text   string
}

func (e *playError) Error() string { return e.text }

// GooglePlay uploads an app bundle and puts it on a track, in one edit.
// Nothing changes on Google Play unless the edit is committed at the end.
func GooglePlay(ctx context.Context, in PlayInput) (*PlayResult, error) {
	release, err := playRelease(in)
	if err != nil {
		return nil, err
	}
	size, err := checkBundle(in.Bundle)
	if err != nil {
		return nil, err
	}
	res := &PlayResult{Package: in.Package, Track: in.Track, Release: release, Bytes: size, DryRun: in.DryRun}
	if in.DryRun {
		if strings.TrimSpace(in.ServiceAccount) != "" {
			_, _, err = readPlayKey(in.ServiceAccount)
		}
		return res, err
	}
	key, signer, err := readPlayKey(in.ServiceAccount)
	if err != nil {
		return nil, err
	}
	c := &playClient{http: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if err := c.signIn(ctx, key, signer); err != nil {
		return nil, err
	}

	app := "/androidpublisher/v3/applications/" + in.Package + "/edits"
	var edit struct {
		ID string `json:"id"`
	}
	if err := c.call(ctx, http.MethodPost, app, map[string]any{}, &edit); err != nil {
		return nil, fmt.Errorf("start the edit: %w", err)
	}
	if edit.ID == "" {
		return nil, fmt.Errorf("start the edit: Google Play sent no edit id")
	}
	res.EditID = edit.ID
	path := app + "/" + url.PathEscape(edit.ID)
	discard := func(err error) (*PlayResult, error) {
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_ = c.call(clean, http.MethodDelete, path, nil, nil)
		return nil, err
	}

	if res.VersionCode, err = c.upload(ctx, "/upload"+path+"/bundles?uploadType=resumable", in.Bundle, size); err != nil {
		return discard(fmt.Errorf("upload the bundle: %w", err))
	}
	release["versionCodes"] = []string{fmt.Sprint(res.VersionCode)}
	track := map[string]any{"track": in.Track, "releases": []any{release}}
	if err := c.call(ctx, http.MethodPut, path+"/tracks/"+url.PathEscape(in.Track), track, nil); err != nil {
		return discard(fmt.Errorf("set the %s track: %w", in.Track, err))
	}
	query := url.Values{"changesInReviewBehavior": {"ERROR_IF_IN_REVIEW"}}
	if in.CancelReview {
		query.Set("changesInReviewBehavior", "CANCEL_IN_REVIEW_AND_SUBMIT")
	}
	if in.HoldReview {
		query.Set("changesNotSentForReview", "true")
	}
	if err := c.call(ctx, http.MethodPost, path+":commit?"+query.Encode(), nil, nil); err != nil {
		var refused *playError
		if !errors.As(err, &refused) || refused.status >= 500 {
			return nil, fmt.Errorf("outcome_unknown: the last step got no clear answer, look in Play Console before you upload again: %w", err)
		}
		if strings.Contains(refused.text, "CHANGES_ALREADY_IN_REVIEW") {
			err = fmt.Errorf("%w. Wait for the review, or use --cancel-review to replace what is in review", err)
		}
		return discard(fmt.Errorf("commit the edit: %w", err))
	}
	return res, nil
}

func playRelease(in PlayInput) (map[string]any, error) {
	if !androidPackage.MatchString(in.Package) {
		return nil, fmt.Errorf("validation: --package must be the Android package name, such as com.example.game")
	}
	if strings.TrimSpace(in.Track) == "" {
		return nil, fmt.Errorf("validation: --track is required")
	}
	if !slices.Contains(playStatuses, in.Status) {
		return nil, fmt.Errorf("validation: --status must be one of %s", strings.Join(playStatuses, ", "))
	}
	release := map[string]any{"status": in.Status}
	if in.Status == "inProgress" {
		if !(in.UserFraction > 0 && in.UserFraction < 1) {
			return nil, fmt.Errorf("validation: --status inProgress needs a --user-fraction between 0 and 1")
		}
		release["userFraction"] = in.UserFraction
	} else if in.UserFraction != 0 {
		return nil, fmt.Errorf("validation: --user-fraction only works with --status inProgress")
	}
	if in.Name != "" {
		release["name"] = in.Name
	}
	var notes []any
	for _, note := range in.Notes {
		language, text, ok := strings.Cut(note, "=")
		if !ok || strings.TrimSpace(language) == "" || strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("validation: write --release-notes as <language>=<text>, such as en-US=New levels")
		}
		notes = append(notes, map[string]string{"language": strings.TrimSpace(language), "text": text})
	}
	if notes != nil {
		release["releaseNotes"] = notes
	}
	return release, nil
}

func checkBundle(path string) (int64, error) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return 0, fmt.Errorf("validation: %s is not an Android app bundle: %w", path, err)
	}
	defer archive.Close()
	if !slices.ContainsFunc(archive.File, func(f *zip.File) bool { return f.Name == "base/manifest/AndroidManifest.xml" }) {
		return 0, fmt.Errorf("validation: %s is not an Android app bundle. Export with the Gradle build and the format AAB", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func readPlayKey(value string) (*playKey, *rsa.PrivateKey, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil, fmt.Errorf("validation: set BLAZIUM_GOOGLE_PLAY_SERVICE_ACCOUNT to the JSON key of a service account, or to the path of that file")
	}
	raw := []byte(value)
	if !strings.HasPrefix(value, "{") {
		var err error
		if raw, err = os.ReadFile(value); err != nil {
			// A key pasted without its first brace must not end up in the output.
			return nil, nil, fmt.Errorf("validation: the service account file cannot be read")
		}
	}
	var key playKey
	if json.Unmarshal(raw, &key) != nil || key.Type != "service_account" || key.Email == "" {
		return nil, nil, fmt.Errorf("validation: the service account key is not valid JSON of the type service_account")
	}
	block, _ := pem.Decode([]byte(key.PrivateKey))
	if block == nil {
		return nil, nil, fmt.Errorf("validation: the service account key has no private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	signer, ok := parsed.(*rsa.PrivateKey)
	if err != nil || !ok {
		return nil, nil, fmt.Errorf("validation: the private key of the service account is not an RSA key")
	}
	return &key, signer, nil
}

func (c *playClient) signIn(ctx context.Context, key *playKey, signer *rsa.PrivateKey) error {
	now := time.Now()
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": key.KeyID})
	claims, _ := json.Marshal(map[string]any{
		"iss": key.Email, "scope": playScope, "aud": playTokens, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	})
	encode := base64.RawURLEncoding.EncodeToString
	text := encode(header) + "." + encode(claims)
	sum := sha256.Sum256([]byte(text))
	signature, err := rsa.SignPKCS1v15(rand.Reader, signer, crypto.SHA256, sum[:])
	if err != nil {
		return err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {text + "." + encode(signature)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, playTokens, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var answer struct {
		Token string `json:"access_token"`
	}
	if err := c.do(req, time.Minute, &answer); err != nil {
		return fmt.Errorf("sign in with the service account: %w", err)
	}
	if answer.Token == "" {
		return fmt.Errorf("denied: Google sent no access token")
	}
	c.token = answer.Token
	return nil
}

func (c *playClient) call(ctx context.Context, method, path string, body, answer any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, playAPI+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return c.do(req, 2*time.Minute, answer)
}

func (c *playClient) do(req *http.Request, timeout time.Duration, answer any) error {
	ctx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()
	resp, err := c.send(req.WithContext(ctx))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return readPlay(resp, answer)
}

func (c *playClient) send(req *http.Request) (*http.Response, error) {
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	return c.http.Do(req)
}

func readPlay(resp *http.Response, answer any) error {
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &playError{resp.StatusCode, fmt.Sprintf("HTTP %d: %s", resp.StatusCode, strings.Join(strings.Fields(string(body)), " "))}
	}
	if err != nil || answer == nil {
		return err
	}
	return json.Unmarshal(body, answer)
}

// upload sends the bundle in one resumable session and continues after a lost connection.
func (c *playClient) upload(ctx context.Context, path, file string, size int64) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, playAPI+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Upload-Content-Type", playBundleType)
	req.Header.Set("X-Upload-Content-Length", fmt.Sprint(size))
	resp, err := c.send(req)
	if err != nil {
		return 0, err
	}
	err = readPlay(resp, nil)
	resp.Body.Close()
	if err != nil {
		return 0, err
	}
	// The session gets the access token, so it has to stay with Google.
	session, err := url.Parse(resp.Header.Get("Location"))
	api, _ := url.Parse(playAPI)
	if err != nil || session.Scheme != api.Scheme || session.Host != api.Host && !strings.HasSuffix(session.Host, ".googleapis.com") {
		return 0, fmt.Errorf("Google Play sent no usable upload address")
	}
	bundle, err := os.Open(file)
	if err != nil {
		return 0, err
	}
	defer bundle.Close()

	start, ask := int64(0), false
	for try := 1; ; try++ {
		version, next, err := c.part(ctx, session.String(), bundle, start, size, ask)
		if err == nil && version > 0 {
			return version, nil
		}
		var refused *playError
		if ctx.Err() != nil || errors.As(err, &refused) && refused.status < 500 {
			return 0, err
		}
		if err == nil {
			// The server said how much it has. Send the rest.
			if next > start {
				try = 1
			}
			start, ask = next, false
			if try < playUploadTries {
				continue
			}
			err = fmt.Errorf("the upload does not get any further")
		}
		if try >= playUploadTries {
			return 0, err
		}
		ask = true
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(playBackoff << (try - 1)):
		}
	}
}

// part sends the bundle from start on, or asks how much of it has arrived.
func (c *playClient) part(ctx context.Context, session string, bundle io.ReaderAt, start, size int64, ask bool) (version, next int64, err error) {
	var body io.Reader = http.NoBody
	length, span := int64(0), fmt.Sprintf("bytes */%d", size)
	if !ask {
		body, length = io.NewSectionReader(bundle, start, size-start), size-start
		span = fmt.Sprintf("bytes %d-%d/%d", start, size-1, size)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, session, body)
	if err != nil {
		return 0, 0, err
	}
	req.ContentLength = length
	req.Header.Set("Content-Type", playBundleType)
	req.Header.Set("Content-Range", span)
	resp, err := c.send(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusPermanentRedirect {
		if got := resp.Header.Get("Range"); got != "" {
			var last int64
			if _, err := fmt.Sscanf(got, "bytes=0-%d", &last); err != nil {
				if _, err := fmt.Sscanf(got, "0-%d", &last); err != nil {
					return 0, 0, fmt.Errorf("Google Play sent an unknown range")
				}
			}
			next = last + 1
		}
		if next > size {
			return 0, 0, fmt.Errorf("Google Play sent an unknown range")
		}
		return 0, next, nil
	}
	var answer struct {
		VersionCode int64 `json:"versionCode"`
	}
	if err := readPlay(resp, &answer); err != nil {
		return 0, 0, err
	}
	if answer.VersionCode <= 0 {
		return 0, 0, &playError{resp.StatusCode, "Google Play took the bundle but sent no version code"}
	}
	return answer.VersionCode, 0, nil
}
