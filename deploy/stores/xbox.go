package stores

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// XboxInput describes one Xbox or PC package from the Microsoft Game Development Kit.
type XboxInput struct {
	Package  string
	Product  string // Store ID with 12 characters, or the long product id.
	Branch   string
	Flight   string
	Market   string
	EKB      string
	SubVal   string
	Symbols  string
	Tenant   string
	ClientID string
	Secret   string
	Tool     string // Path of PackageUploader.
	DryRun   bool
	Progress io.Writer
}

// Xbox uploads a package to a branch in Partner Center with Microsoft's Package Uploader. It does not publish it.
func Xbox(ctx context.Context, in XboxInput) (*ToolResult, error) {
	if info, err := os.Stat(in.Package); err != nil || info.IsDir() || !slices.Contains([]string{".xvc", ".msixvc"}, strings.ToLower(filepath.Ext(in.Package))) {
		return nil, fmt.Errorf("validation: %s is not an .xvc or .msixvc file. Make it with makepkg from the Microsoft Game Development Kit", in.Package)
	}
	id := "bigId"
	switch {
	case microsoftID.MatchString(in.Product):
	case digits.MatchString(in.Product):
		id = "productId"
	default:
		return nil, fmt.Errorf("validation: --product must be the Store ID with 12 characters, such as 9NBLGGH4R315, or the product id in digits")
	}
	if (in.Branch == "") == (in.Flight == "") {
		return nil, fmt.Errorf("validation: name the target with --branch, such as Main, or with --flight")
	}
	config := map[string]any{"operationName": "UploadXvcPackage", id: in.Product}
	if in.Branch != "" {
		config["branchFriendlyName"] = in.Branch
	} else {
		config["flightName"] = in.Flight
	}
	if in.Market != "" {
		config["marketGroupName"] = in.Market
	}
	if (in.EKB == "") != (in.SubVal == "") {
		return nil, fmt.Errorf("validation: --ekb and --subval belong together. makepkg writes both files beside the package")
	}
	assets := map[string]string{}
	for _, file := range [][2]string{{"packageFilePath", in.Package}, {"ekbFilePath", in.EKB}, {"subValFilePath", in.SubVal}, {"symbolsFilePath", in.Symbols}} {
		if file[1] == "" {
			continue
		}
		path, err := filepath.Abs(file[1])
		if err != nil {
			return nil, err
		}
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			return nil, fmt.Errorf("validation: %s is not a file", file[1])
		}
		if file[0] == "packageFilePath" {
			config[file[0]] = path
			continue
		}
		assets[file[0]] = path
	}
	if len(assets) > 0 {
		config["gameAssets"] = assets
	}
	tool := in.Tool
	if tool == "" {
		tool = "PackageUploader"
	}
	command := []string{tool, "UploadXvcPackage", "-c", "(settings file)", "-a", "Environment"}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		res.Answer = config
		return res, nil
	}
	for _, v := range []string{in.Tenant, in.ClientID, in.Secret} {
		if strings.TrimSpace(v) == "" {
			return nil, fmt.Errorf("validation: set BLAZIUM_XBOX_TENANT_ID, BLAZIUM_XBOX_CLIENT_ID and BLAZIUM_XBOX_CLIENT_SECRET to the values of the Entra application that Partner Center knows")
		}
	}
	raw, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	temp, err := os.MkdirTemp("", "blazium-xbox-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)
	file := filepath.Join(temp, "upload.json")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		return nil, err
	}
	real := slices.Clone(command)
	real[3] = file
	// The names are those of Microsoft's Azure Identity library, which the tool uses.
	env := []string{"AZURE_TENANT_ID=" + in.Tenant, "AZURE_CLIENT_ID=" + in.ClientID, "AZURE_CLIENT_SECRET=" + in.Secret}
	out, err := runJob(ctx, in.Progress, job{command: real, env: env, secrets: []string{in.Secret}, both: true})
	if err != nil {
		return nil, err
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}
