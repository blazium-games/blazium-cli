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

// NimbleFoxCLI is the version of Nimble Fox's official tool.
const NimbleFoxCLI = "nimblefox@0.1.3"

const nimbleFoxSite = "https://nimblefox.ai"

// NimbleFoxInput describes one version of a browser game on Nimble Fox.
type NimbleFoxInput struct {
	Dir         string
	Title       string
	Description string
	Visibility  string
	Tool        string // Path of an installed nimblefox program. Empty: npx with the pinned version.
	DryRun      bool
	Progress    io.Writer
}

// NimbleFox uploads a Web build with Nimble Fox's own tool, which also releases it.
func NimbleFox(ctx context.Context, in NimbleFoxInput) (*ToolResult, error) {
	if info, err := os.Stat(filepath.Join(in.Dir, "index.html")); err != nil || info.IsDir() {
		return nil, fmt.Errorf("validation: %s has no index.html", in.Dir)
	}
	if !slices.Contains([]string{"", "private", "unlisted", "public"}, in.Visibility) {
		return nil, fmt.Errorf("validation: --visibility must be private, unlisted or public")
	}
	dir, err := filepath.Abs(in.Dir)
	if err != nil {
		return nil, err
	}
	tool := []string{"npx", "--yes", NimbleFoxCLI}
	if in.Tool != "" {
		tool = []string{in.Tool}
	}
	// The site is named, so a file or variable of the project cannot send the build and the sign-in elsewhere.
	command := append(slices.Clone(tool), "deploy", "--dir="+dir, "--origin="+nimbleFoxSite, "--json")
	for _, flag := range [][2]string{{"title", in.Title}, {"description", in.Description}, {"visibility", in.Visibility}} {
		if flag[1] != "" {
			command = append(command, "--"+flag[0]+"="+flag[1])
		}
	}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	env := []string{"npm_config_ignore_scripts=true"}
	// Without a sign-in, "deploy" would create an account by itself.
	who := append(slices.Clone(tool), "whoami", "--origin="+nimbleFoxSite, "--json")
	if _, err := run(ctx, io.Discard, env, []string{os.Getenv("NIMBLEFOX_TOKEN")}, who); err != nil {
		return nil, fmt.Errorf("not_ready: %w. Sign in once with: npx %s login", err, NimbleFoxCLI)
	}
	out, err := run(ctx, in.Progress, env, []string{os.Getenv("NIMBLEFOX_TOKEN")}, command)
	if err != nil {
		return nil, err
	}
	if json.Unmarshal([]byte(out), &res.Answer) != nil {
		res.Answer = strings.TrimSpace(out)
	}
	return res, nil
}
