package stores

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// DevvitCLI is the version of Reddit's official tool.
const DevvitCLI = "devvit@0.15.9"

var threeNumbers = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// RedditInput describes one version of a Devvit app on Reddit.
type RedditInput struct {
	Dir      string // The Devvit project, with devvit.json.
	Version  string
	Bump     string
	Token    string // Content of ~/.devvit/token. Secret. Empty: the sign-in that the tool keeps.
	Tool     string // Path of an installed devvit program. Empty: npx with the pinned version.
	Publish  bool   // Send the version and the source code to review.
	Public   bool   // Ask for a listing that everyone can find.
	DryRun   bool
	Progress io.Writer
}

// Reddit uploads a Devvit app with Reddit's own tool. Without Publish, the version stays private.
func Reddit(ctx context.Context, in RedditInput) (*ToolResult, error) {
	dir, err := exportDir(in.Dir)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc([]string{"devvit.json", "devvit.yaml"}, func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	}) {
		return nil, fmt.Errorf("validation: %s has no devvit.json. Name the folder of the Devvit project that holds the Web export", in.Dir)
	}
	if in.Version != "" && in.Bump != "" {
		return nil, fmt.Errorf("validation: use --version or --bump, not both")
	}
	if in.Version != "" && !threeNumbers.MatchString(in.Version) {
		return nil, fmt.Errorf("validation: --version must look like 1.2.0")
	}
	if !slices.Contains([]string{"", "major", "minor", "patch"}, in.Bump) {
		return nil, fmt.Errorf("validation: --bump must be major, minor or patch")
	}
	if in.Public && !in.Publish {
		return nil, fmt.Errorf("validation: --public works only together with --publish")
	}
	tool := npmTool(in.Tool, DevvitCLI, "devvit")
	step := "upload"
	if in.Publish {
		step = "publish"
	}
	command := append(tool[:len(tool):len(tool)], step)
	if in.Version != "" {
		command = append(command, "--version", in.Version)
	}
	if in.Bump != "" {
		command = append(command, "--bump", in.Bump)
	}
	if in.Public {
		command = append(command, "--public")
	}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	env := slices.Clone(npmEnv)
	if in.Token != "" {
		env = append(env, "DEVVIT_AUTH_TOKEN="+in.Token)
	}
	if in.Publish {
		// The tool asks this question in the terminal. --publish is the answer.
		env = append(env, "DEVVIT_ALLOW_SOURCE_UPLOAD=1")
	}
	secrets := []string{in.Token}
	// Without a sign-in, the tool would open a browser and wait.
	who := append(tool[:len(tool):len(tool)], "whoami")
	if _, err := runJob(ctx, io.Discard, job{command: who, dir: dir, env: env, secrets: secrets}); err != nil {
		return nil, fmt.Errorf("not_ready: %w. Sign in once with: npx %s login, or set BLAZIUM_REDDIT_TOKEN to the content of ~/.devvit/token", err, DevvitCLI)
	}
	out, err := runJob(ctx, in.Progress, job{command: command, dir: dir, env: env, secrets: secrets, both: true})
	if err != nil {
		return nil, err
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}
