package stores

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	snapChannels = regexp.MustCompile(`^[a-z0-9][A-Za-z0-9._+/-]*(,[a-z0-9][A-Za-z0-9._+/-]*)*$`)
	snapRevision = regexp.MustCompile(`Revision '?([0-9]+)'? created`)
)

// SnapInput describes one snap for the Snap Store.
type SnapInput struct {
	File        string
	Release     string // Channels, with commas. Empty: the revision is not released.
	Credentials string // Text from "snapcraft export-login", or the path of its file. Secret.
	Tool        string // Path of snapcraft.
	DryRun      bool
	Progress    io.Writer
}

// Snap uploads a snap with snapcraft.
func Snap(ctx context.Context, in SnapInput) (*ToolResult, error) {
	if info, err := os.Stat(in.File); err != nil || info.IsDir() || !strings.EqualFold(filepath.Ext(in.File), ".snap") {
		return nil, fmt.Errorf("validation: %s is not a .snap file", in.File)
	}
	if in.Release != "" && !snapChannels.MatchString(in.Release) {
		return nil, fmt.Errorf("validation: --release must be channels with commas, such as edge or latest/beta,edge")
	}
	file, err := filepath.Abs(in.File)
	if err != nil {
		return nil, err
	}
	tool := in.Tool
	if tool == "" {
		tool = "snapcraft"
	}
	command := []string{tool, "upload"}
	if in.Release != "" {
		command = append(command, "--release="+in.Release)
	}
	command = append(command, file)
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	var env []string
	credentials := strings.TrimSpace(in.Credentials)
	if credentials != "" {
		if raw, err := os.ReadFile(credentials); err == nil {
			credentials = strings.TrimSpace(string(raw))
		}
		env = []string{"SNAPCRAFT_STORE_CREDENTIALS=" + credentials}
	}
	out, err := runJob(ctx, in.Progress, job{command: command, env: env, secrets: []string{credentials}, both: true})
	if err != nil {
		if credentials == "" {
			return nil, fmt.Errorf("%w. Sign in once with: snapcraft login, or set BLAZIUM_SNAPCRAFT_CREDENTIALS to the text from: snapcraft export-login", err)
		}
		return nil, err
	}
	res.Answer = strings.TrimSpace(out)
	if m := snapRevision.FindStringSubmatch(out); m != nil {
		res.BuildID = m[1]
	}
	return res, nil
}
