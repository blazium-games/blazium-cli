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

var semanticVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

// GameJoltInput describes one build of a package on Game Jolt.
type GameJoltInput struct {
	File     string
	Game     string
	Package  string
	Version  string
	Browser  bool
	Token    string // Service token. Secret. Empty: the sign-in that the tool keeps.
	Tool     string // Path of gjpush.
	DryRun   bool
	Progress io.Writer
}

// GameJolt adds a file to a release with Game Jolt's gjpush.
func GameJolt(ctx context.Context, in GameJoltInput) (*ToolResult, error) {
	if info, err := os.Stat(in.File); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, fmt.Errorf("validation: %s is empty or not a file. Pack the export as a ZIP file first", in.File)
	}
	if in.Browser {
		if _, err := checkZip(in.File, "index.html"); err != nil {
			return nil, err
		}
	}
	// gjpush asks in the terminal for each value that is missing.
	if !digits.MatchString(in.Game) || !digits.MatchString(in.Package) {
		return nil, fmt.Errorf("validation: --game and --package must be the two numbers in the address of the package page")
	}
	if !semanticVersion.MatchString(in.Version) {
		return nil, fmt.Errorf("validation: --version must look like 1.2.0")
	}
	file, err := filepath.Abs(in.File)
	if err != nil {
		return nil, err
	}
	tool := in.Tool
	if tool == "" {
		tool = "gjpush"
	}
	command := []string{tool, "-g", in.Game, "-p", in.Package, "-r", in.Version}
	if in.Browser {
		command = append(command, "-b")
	}
	command = append(command, file)
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	var env []string
	if in.Token != "" {
		env = []string{"GJPUSH_TOKEN=" + in.Token}
	}
	out, err := runJob(ctx, in.Progress, job{command: command, env: env, secrets: []string{in.Token}, both: true})
	if err != nil {
		if in.Token == "" {
			return nil, fmt.Errorf("%w. Set BLAZIUM_GAMEJOLT_TOKEN to the token that Game Jolt gave you", err)
		}
		return nil, err
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}
