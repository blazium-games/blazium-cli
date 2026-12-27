package stores

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
)

// IndieGalaInput describes one build of a game in IndieGala's Developer Showcase.
type IndieGalaInput struct {
	Dir      string
	Email    string
	Token    string // Upload token of the game. Secret.
	System   string // win or lin. Empty: the choice of the tool.
	Tool     string // Path of galaK.
	DryRun   bool
	Progress io.Writer
}

// IndieGala uploads a folder with galaK. Players get the build after a person enables it.
func IndieGala(ctx context.Context, in IndieGalaInput) (*ToolResult, error) {
	dir, err := exportDir(in.Dir)
	if err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"", "win", "lin"}, in.System) {
		return nil, fmt.Errorf("validation: --os must be win or lin. For a macOS build, use galaK yourself: its page does not name the exact value")
	}
	tool := in.Tool
	if tool == "" {
		tool = "galaK"
	}
	build := func(email, token string) []string {
		command := []string{tool, "build_upload", email, token, dir}
		if in.System != "" {
			command = append(command, "--os_selected", in.System)
		}
		return command
	}
	res := &ToolResult{Command: build("(hidden)", "(hidden)"), DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if strings.TrimSpace(in.Email) == "" || strings.TrimSpace(in.Token) == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_INDIEGALA_EMAIL to the address of your account, and BLAZIUM_INDIEGALA_TOKEN to the upload token on the page of the game")
	}
	out, err := runJob(ctx, in.Progress, job{command: build(in.Email, in.Token), secrets: []string{in.Token, in.Email}, both: true})
	if err != nil {
		return nil, err
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}
