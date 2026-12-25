package stores

import (
	"archive/zip"
	"context"
	"crypto/ecdsa"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"howett.net/plist"
)

var (
	appleAPI  = "https://api.appstoreconnect.apple.com"
	applePoll = 30 * time.Second
)

const appleWait = 2 * time.Hour

// AppStoreInput describes one build for App Store Connect.
type AppStoreInput struct {
	File     string // .ipa (iOS, tvOS) or .pkg (macOS)
	AppID    string // The number "Apple ID" of the app.
	Version  string // Read from the .ipa when empty.
	Build    string
	Key      string // .p8 text, or its path.
	KeyID    string
	IssuerID string // Empty for an individual key.
	Wait     bool
	DryRun   bool
	Progress io.Writer
}

type appleDetail struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

type appleState struct {
	State  string        `json:"state"`
	Errors []appleDetail `json:"errors"`
}

// AppStore uploads a build with the App Store Connect API. The build appears in TestFlight.
// It does not send a version to review.
func AppStore(ctx context.Context, in AppStoreInput) (*UploadResult, error) {
	if !digits.MatchString(in.AppID) {
		return nil, fmt.Errorf("validation: --app-id must be the Apple ID of the app, a number from App Information in App Store Connect")
	}
	info, err := os.Stat(in.File)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return nil, fmt.Errorf("validation: %s cannot be read", in.File)
	}
	platform, uti := "MAC_OS", "com.apple.pkg"
	switch strings.ToLower(filepath.Ext(in.File)) {
	case ".ipa":
		uti = "com.apple.ipa"
		version, build, system, err := readIPA(in.File)
		if err != nil {
			return nil, err
		}
		if in.Version != "" && in.Version != version || in.Build != "" && in.Build != build {
			return nil, fmt.Errorf("validation: %s has the version %s and the build %s", in.File, version, build)
		}
		in.Version, in.Build, platform = version, build, system
	case ".pkg":
		if in.Version == "" || in.Build == "" {
			return nil, fmt.Errorf("validation: a .pkg needs --version and --build, the same as in the export preset")
		}
	default:
		return nil, fmt.Errorf("validation: %s must be an .ipa or a .pkg", in.File)
	}
	res := &UploadResult{Store: "app-store", App: in.AppID, File: in.File, Bytes: info.Size(), Version: in.Version, Build: in.Build, DryRun: in.DryRun}
	var key *ecdsa.PrivateKey
	if in.Key != "" || !in.DryRun {
		text, err := secretText(in.Key, "-----BEGIN", "BLAZIUM_APP_STORE_KEY")
		if err != nil {
			return nil, err
		}
		if key, err = parseKey[*ecdsa.PrivateKey](text); err != nil {
			return nil, fmt.Errorf("validation: the key in BLAZIUM_APP_STORE_KEY cannot be used: %w", err)
		}
		if strings.TrimSpace(in.KeyID) == "" {
			return nil, fmt.Errorf("validation: set BLAZIUM_APP_STORE_KEY_ID to the id of the key")
		}
	}
	if in.DryRun {
		return res, nil
	}
	api := &storeAPI{base: appleAPI, header: func() (http.Header, error) {
		now := time.Now()
		claims := map[string]any{"aud": "appstoreconnect-v1", "iat": now.Unix(), "exp": now.Add(15 * time.Minute).Unix()}
		if in.IssuerID != "" {
			claims["iss"] = in.IssuerID
		} else {
			claims["sub"] = "user"
		}
		token, err := signToken(key, "ES256", in.KeyID, claims)
		if err != nil {
			return nil, err
		}
		return bearer(token)()
	}}

	type link map[string]any
	to := func(kind, id string) link { return link{"data": link{"type": kind, "id": id}} }
	var upload struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if _, err := api.call(ctx, http.MethodPost, "/v1/buildUploads", link{"data": link{
		"type":          "buildUploads",
		"attributes":    link{"cfBundleShortVersionString": in.Version, "cfBundleVersion": in.Build, "platform": platform},
		"relationships": link{"app": to("apps", in.AppID)},
	}}, &upload); err != nil {
		return nil, fmt.Errorf("start the upload: %w", err)
	}
	if upload.Data.ID == "" {
		return nil, fmt.Errorf("start the upload: Apple sent no id")
	}
	res.ID = upload.Data.ID
	record := "/v1/buildUploads/" + url.PathEscape(res.ID)
	discard := func(err error) (*UploadResult, error) {
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_, _ = api.call(clean, http.MethodDelete, record, nil, nil)
		return nil, err
	}

	var file struct {
		Data struct {
			ID         string `json:"id"`
			Attributes struct {
				Operations []struct {
					Method  string `json:"method"`
					URL     string `json:"url"`
					Offset  int64  `json:"offset"`
					Length  int64  `json:"length"`
					Headers []struct {
						Name  string `json:"name"`
						Value string `json:"value"`
					} `json:"requestHeaders"`
				} `json:"uploadOperations"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if _, err := api.call(ctx, http.MethodPost, "/v1/buildUploadFiles", link{"data": link{
		"type":          "buildUploadFiles",
		"attributes":    link{"assetType": "ASSET", "fileName": filepath.Base(in.File), "fileSize": info.Size(), "uti": uti},
		"relationships": link{"buildUpload": to("buildUploads", res.ID)},
	}}, &file); err != nil {
		return discard(fmt.Errorf("announce the file: %w", err))
	}
	data, err := os.Open(in.File)
	if err != nil {
		return discard(err)
	}
	defer data.Close()
	sent := int64(0)
	for i, op := range file.Data.Attributes.Operations {
		if !sameScheme(op.URL, appleAPI) || op.Offset < 0 || op.Length <= 0 || op.Offset+op.Length > info.Size() {
			return discard(fmt.Errorf("Apple sent an upload part that cannot be used"))
		}
		header := http.Header{}
		for _, h := range op.Headers {
			header.Set(h.Name, h.Value)
		}
		var err error
		for try := 0; try < 4; try++ {
			if try > 0 {
				if pause(ctx, playBackoff<<try) != nil {
					break
				}
			}
			_, err = send(ctx, op.Method, op.URL, io.NewSectionReader(data, op.Offset, op.Length), op.Length, header.Clone(), nil)
			if err == nil || !unclear(err) {
				break
			}
		}
		if err != nil {
			return discard(fmt.Errorf("upload part %d of %d: %w", i+1, len(file.Data.Attributes.Operations), err))
		}
		sent += op.Length
	}
	if sent != info.Size() {
		return discard(fmt.Errorf("Apple asked for %d of %d bytes", sent, info.Size()))
	}
	if _, err := api.call(ctx, http.MethodPatch, "/v1/buildUploadFiles/"+url.PathEscape(file.Data.ID), link{"data": link{
		"type": "buildUploadFiles", "id": file.Data.ID, "attributes": link{"uploaded": true},
	}}, nil); err != nil {
		if unclear(err) {
			return nil, fmt.Errorf("outcome_unknown: the last step got no clear answer, look in App Store Connect before you upload again: %w", err)
		}
		return discard(fmt.Errorf("finish the upload: %w", err))
	}
	res.State = "PROCESSING"
	res.Next = "Apple processes the build. It then appears in TestFlight. Send the version to review in App Store Connect."
	if !in.Wait {
		return res, nil
	}
	fmt.Fprintln(in.Progress, "Apple processes the build. This can take a while.")
	for end := time.Now().Add(appleWait); ; {
		if err := pause(ctx, applePoll); err != nil {
			return nil, err
		}
		var now struct {
			Data struct {
				Attributes struct {
					State appleState `json:"state"`
				} `json:"attributes"`
			} `json:"data"`
		}
		_, err := api.call(ctx, http.MethodGet, record, nil, &now)
		if err != nil && !unclear(err) {
			return nil, fmt.Errorf("the build is uploaded, but its state cannot be read: %w", err)
		}
		state := now.Data.Attributes.State
		switch state.State {
		case "COMPLETE":
			res.State = state.State
			return res, nil
		case "FAILED":
			var why []string
			for _, d := range state.Errors {
				why = append(why, strings.TrimSpace(d.Code+" "+d.Description))
			}
			return nil, fmt.Errorf("Apple refused the build: %s", strings.Join(why, "; "))
		}
		if time.Now().After(end) {
			return res, nil
		}
	}
}

// readIPA reads the version, the build number and the platform of an app.
func readIPA(file string) (version, build, platform string, err error) {
	archive, err := zip.OpenReader(file)
	if err != nil {
		return "", "", "", fmt.Errorf("validation: %s is not an .ipa: %w", file, err)
	}
	defer archive.Close()
	for _, f := range archive.File {
		if ok, _ := path.Match("Payload/*.app/Info.plist", f.Name); !ok {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return "", "", "", err
		}
		raw, err := io.ReadAll(io.LimitReader(r, 1<<20))
		r.Close()
		if err != nil {
			return "", "", "", err
		}
		var info struct {
			Version   string   `plist:"CFBundleShortVersionString"`
			Build     string   `plist:"CFBundleVersion"`
			Platforms []string `plist:"CFBundleSupportedPlatforms"`
		}
		if _, err := plist.Unmarshal(raw, &info); err != nil || info.Version == "" || info.Build == "" {
			return "", "", "", fmt.Errorf("validation: the Info.plist of %s has no version", file)
		}
		platform = "IOS"
		if len(info.Platforms) > 0 {
			switch info.Platforms[0] {
			case "AppleTVOS":
				platform = "TV_OS"
			case "XROS":
				platform = "VISION_OS"
			case "iPhoneOS":
			default:
				return "", "", "", fmt.Errorf("validation: %s is a build for %s, not for a device", file, info.Platforms[0])
			}
		}
		return info.Version, info.Build, platform, nil
	}
	return "", "", "", fmt.Errorf("validation: %s has no app in it", file)
}
