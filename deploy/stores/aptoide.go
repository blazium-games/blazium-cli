package stores

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	aptoideAPI = "https://uploader.catappult.io/api"
	aptoideOBB = regexp.MustCompile(`^(main|patch)\.[0-9]+\.[A-Za-z0-9_.]+\.obb$`)
	aptoideFor = regexp.MustCompile(`^[A-Za-z]{2,3}([_-][A-Za-z0-9]+)*$`)
)

// AptoideInput describes a new version of an app in Aptoide Connect.
type AptoideInput struct {
	APK     string
	OBBs    []string
	Notes   []string // <language>=<text>
	Billing string   // none or aptoide-sdk
	Key     string   // API key. Secret.
	Submit  bool
	DryRun  bool
}

// Aptoide uploads an APK. Without Submit, it waits for an approval in the console.
func Aptoide(ctx context.Context, in AptoideInput) (*UploadResult, error) {
	size, err := checkPackage(in.APK, ".apk")
	if err != nil {
		return nil, err
	}
	if in.Billing == "" {
		in.Billing = "none"
	}
	if !slices.Contains([]string{"none", "aptoide-sdk"}, in.Billing) {
		return nil, fmt.Errorf("validation: --billing must be none or aptoide-sdk")
	}
	fields := [][2]string{{"billingMethod", in.Billing}, {"requiresDeveloperApproval", fmt.Sprint(!in.Submit)}}
	for _, note := range in.Notes {
		language, text, ok := strings.Cut(note, "=")
		if !ok || !aptoideFor.MatchString(language) || strings.TrimSpace(text) == "" {
			return nil, fmt.Errorf("validation: --release-notes must look like en=New levels")
		}
		fields = append(fields, [2]string{"locales[" + language + "][news]", text})
	}
	files := [][2]string{{"apk", in.APK}}
	for i, obb := range in.OBBs {
		// Aptoide leaves out a file with a wrong name and says nothing.
		if !aptoideOBB.MatchString(filepath.Base(obb)) {
			return nil, fmt.Errorf("validation: %s must be named like main.12.com.example.game.obb", obb)
		}
		files = append(files, [2]string{fmt.Sprintf("obbs[%d]", i), obb})
	}
	res := &UploadResult{Store: "aptoide", File: in.APK, Bytes: size, DryRun: in.DryRun}
	body, contentType, length, done, err := formFiles(fields, files)
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	defer done()
	if in.DryRun {
		return res, nil
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_APTOIDE_API_KEY to the API key from Aptoide Connect")
	}
	var answer struct {
		Name    string `json:"applicationName"`
		Version string `json:"versionName"`
		Build   any    `json:"versionCode"`
		Status  string `json:"status"`
	}
	header := http.Header{"Api-Key": {key}, "Content-Type": {contentType}}
	if _, err := send(ctx, http.MethodPost, aptoideAPI, body, length, header, &answer); err != nil {
		if unclear(err) {
			return nil, fmt.Errorf("outcome_unknown: the version may be in Aptoide Connect. Look there before you try again: %w", err)
		}
		return nil, fmt.Errorf("Aptoide refused the version: %w", err)
	}
	res.App, res.Version, res.State, res.Submitted = answer.Name, answer.Version, answer.Status, in.Submit
	if answer.Build != nil {
		res.Build = fmt.Sprint(answer.Build)
	}
	if !in.Submit {
		res.Next = "The version waits for your approval in Aptoide Connect. Approve it there, or use --submit next time."
	}
	return res, nil
}

// formFiles makes a form with files. The files are read while they are sent, not before.
func formFiles(fields, files [][2]string) (body io.Reader, contentType string, length int64, done func(), err error) {
	var open []*os.File
	done = func() {
		for _, f := range open {
			_ = f.Close()
		}
	}
	defer func() {
		if err != nil {
			done()
		}
	}()
	var head bytes.Buffer
	form := multipart.NewWriter(&head)
	for _, field := range fields {
		if err = form.WriteField(field[0], field[1]); err != nil {
			return
		}
	}
	var parts []io.Reader
	flush := func() {
		text := bytes.Clone(head.Bytes())
		head.Reset()
		parts, length = append(parts, bytes.NewReader(text)), length+int64(len(text))
	}
	for _, file := range files {
		var f *os.File
		if f, err = os.Open(file[1]); err != nil {
			return
		}
		open = append(open, f)
		var info os.FileInfo
		if info, err = f.Stat(); err != nil {
			return
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			err = fmt.Errorf("%s is empty or not a file", file[1])
			return
		}
		if _, err = form.CreateFormFile(file[0], filepath.Base(file[1])); err != nil {
			return
		}
		flush()
		parts, length = append(parts, io.LimitReader(f, info.Size())), length+info.Size()
	}
	if err = form.Close(); err != nil {
		return
	}
	flush()
	return io.MultiReader(parts...), form.FormDataContentType(), length, done, nil
}
