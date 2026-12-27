package stores

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var gumroadProduct = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_=-]*$`)

// GumroadInput describes one build of a product on Gumroad.
type GumroadInput struct {
	Path     string // A folder or ZIP file with a Web build. With Download, any file.
	Product  string
	Token    string // Secret. Empty: the sign-in that the tool keeps.
	Tool     string // Path of gumroad.
	Promote  bool   // Make the Web build live.
	Download bool   // Add the file to what buyers can download.
	DryRun   bool
	Progress io.Writer
}

// Gumroad uploads a build with Gumroad's own tool.
func Gumroad(ctx context.Context, in GumroadInput) (*ToolResult, error) {
	if !gumroadProduct.MatchString(in.Product) {
		return nil, fmt.Errorf("validation: --product must be the id of the product, or the last part of its address")
	}
	info, err := os.Stat(in.Path)
	if err != nil {
		return nil, fmt.Errorf("validation: %s was not found", in.Path)
	}
	path, err := filepath.Abs(in.Path)
	if err != nil {
		return nil, err
	}
	tool := in.Tool
	if tool == "" {
		tool = "gumroad"
	}
	var command []string
	switch {
	case in.Download && in.Promote:
		return nil, fmt.Errorf("validation: use --promote for a Web build or --download for a file, not both")
	case in.Download:
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("validation: %s is not a file. Pack the export as a ZIP file first", in.Path)
		}
		command = []string{tool, "products", "update", in.Product, "--file", path}
	default:
		if info.IsDir() {
			_, err = exportDir(in.Path, "index.html")
		} else {
			_, err = checkZip(in.Path, "index.html")
		}
		if err != nil {
			return nil, fmt.Errorf("%w. For a file that buyers download, add --download", err)
		}
		command = []string{tool, "builds", "deploy", path, "--product", in.Product}
		if in.Promote {
			command = append(command, "--promote")
		}
	}
	command = append(command, "--json", "--no-input")
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	var env []string
	if in.Token != "" {
		env = []string{"GUMROAD_ACCESS_TOKEN=" + in.Token}
	}
	out, err := run(ctx, in.Progress, env, []string{in.Token}, command)
	if err != nil {
		if in.Token == "" {
			return nil, fmt.Errorf("%w. If you are not signed in, run once: gumroad auth login, or set BLAZIUM_GUMROAD_TOKEN", err)
		}
		return nil, err
	}
	var answer struct {
		Result struct {
			Build struct {
				ID string `json:"id"`
			} `json:"build"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(out), &res.Answer) != nil {
		res.Answer = strings.TrimSpace(out)
	} else if json.Unmarshal([]byte(out), &answer) == nil {
		res.BuildID = answer.Result.Build.ID
	}
	return res, nil
}
