package stores

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	fourthwallAPI     = "https://api.fourthwall.com/open-api/v1.0"
	fourthwallProduct = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)
)

const fourthwallMax = 1 << 30

// FourthwallInput describes one file of a digital product on Fourthwall.
type FourthwallInput struct {
	File     string
	Product  string
	Username string // User name and password of an API key. Secret.
	Password string
	DryRun   bool
}

// Fourthwall adds a file to a digital product. The product itself stays hidden or public as it is.
func Fourthwall(ctx context.Context, in FourthwallInput) (*UploadResult, error) {
	if !fourthwallProduct.MatchString(in.Product) {
		return nil, fmt.Errorf("validation: --product must be the id of the digital product")
	}
	info, err := os.Stat(in.File)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, fmt.Errorf("validation: %s is empty or not a file. Pack the export as a ZIP file first", in.File)
	}
	if info.Size() > fourthwallMax {
		return nil, fmt.Errorf("validation: Fourthwall takes files up to 1 GB, and up to 25 MB on its free plan")
	}
	res := &UploadResult{Store: "fourthwall", App: in.Product, File: in.File, Bytes: info.Size(), DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if in.Username == "" || in.Password == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_FOURTHWALL_USERNAME and BLAZIUM_FOURTHWALL_PASSWORD to the two values of an API key")
	}
	basic := base64.StdEncoding.EncodeToString([]byte(in.Username + ":" + in.Password))
	api := &storeAPI{fourthwallAPI, func() (http.Header, error) { return http.Header{"Authorization": {"Basic " + basic}}, nil }}
	name, kind := filepath.Base(in.File), "application/octet-stream"
	if strings.EqualFold(filepath.Ext(name), ".zip") {
		kind = "application/zip"
	}
	var up struct {
		UploadURL string `json:"uploadUrl"`
		FileURL   string `json:"fileUrl"`
	}
	files := "/products/" + in.Product + "/digital-files"
	if _, err := api.call(ctx, http.MethodPost, files+"/upload-url", map[string]any{"fileName": name, "contentType": kind, "size": info.Size()}, &up); err != nil {
		return nil, fmt.Errorf("Fourthwall refused to start the upload: %w", hideIn(err, in.Password, basic))
	}
	if !sameScheme(up.UploadURL, fourthwallAPI) || up.FileURL == "" {
		return nil, fmt.Errorf("Fourthwall sent an upload that cannot be used")
	}
	data, err := os.Open(in.File)
	if err != nil {
		return nil, err
	}
	defer data.Close()
	header := http.Header{"Content-Type": {kind}}
	header.Set("x-goog-content-length-range", fmt.Sprintf("0,%d", info.Size()))
	if _, err := send(ctx, http.MethodPut, up.UploadURL, data, info.Size(), header, nil); err != nil {
		return nil, fmt.Errorf("upload to Fourthwall: %w", err)
	}
	var product struct {
		Access struct {
			Type string `json:"type"`
		} `json:"access"`
	}
	if _, err := api.call(ctx, http.MethodPost, files, map[string]string{"fileUrl": up.FileURL, "fileName": name}, &product); err != nil {
		if unclear(err) {
			return nil, fmt.Errorf("outcome_unknown: the file may be on the product already. Look at it in Fourthwall before you try again: %w", hideIn(err, in.Password, basic))
		}
		return nil, fmt.Errorf("Fourthwall refused to add the file: %w", hideIn(err, in.Password, basic))
	}
	res.State = strings.ToLower(product.Access.Type)
	res.Next = "Older files stay on the product. Remove them in Fourthwall if buyers should get only the new one."
	return res, nil
}
