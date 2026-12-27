package stores

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// ViverseCLI is the version of VIVERSE's official tool.
const ViverseCLI = "@viverse/cli@0.9.5-beta.10"

var viverseApp = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// ViverseInput describes one Web build for an app on VIVERSE.
type ViverseInput struct {
	Dir      string
	App      string
	Email    string // Empty: the sign-in that the tool keeps.
	Password string
	Tool     string // Path of an installed viverse-cli. Empty: npx with the pinned version.
	DryRun   bool
	Progress io.Writer
}

// Viverse uploads a Web build with VIVERSE's own tool. A person sends it to review in VIVERSE Studio.
func Viverse(ctx context.Context, in ViverseInput) (*ToolResult, error) {
	if !viverseApp.MatchString(in.App) {
		return nil, fmt.Errorf("validation: --app-id must be the id of the app in VIVERSE Studio")
	}
	dir, err := exportDir(in.Dir, "index.html")
	if err != nil {
		return nil, err
	}
	if (in.Email == "") != (in.Password == "") {
		return nil, fmt.Errorf("validation: set both BLAZIUM_VIVERSE_EMAIL and BLAZIUM_VIVERSE_PASSWORD, or neither")
	}
	tool := npmTool(in.Tool, ViverseCLI, "viverse-cli")
	command := append(tool[:len(tool):len(tool)], "app", "publish", dir, "--app-id", in.App)
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	secrets := []string{in.Password}
	if in.Email != "" {
		login := append(tool[:len(tool):len(tool)], "auth", "login", "-e", in.Email, "-p", in.Password)
		if _, err := run(ctx, in.Progress, npmEnv, secrets, login); err != nil {
			return nil, fmt.Errorf("not_ready: VIVERSE did not accept the sign-in: %w", err)
		}
	}
	out, err := runJob(ctx, in.Progress, job{command: command, env: npmEnv, secrets: secrets, both: true})
	if err != nil {
		if in.Email == "" {
			return nil, fmt.Errorf("%w. If you are not signed in, run once: npx --package=%s viverse-cli auth login", err, ViverseCLI)
		}
		return nil, err
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}
