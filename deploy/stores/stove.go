package stores

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

var stoveGame = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// StoveInput describes one build of a game on STOVE.
type StoveInput struct {
	Dir          string
	Game         string
	Description  string
	User         string // Email address of the STOVE account.
	Password     string
	CallerDetail string // Extra key that STOVE's support gives out for its tool.
	Tool         string // Path of STOVEUploaderCLI.
	DryRun       bool
	Progress     io.Writer
}

// Stove uploads a folder with STOVE's CLI Uploader. The build is not sent to review.
func Stove(ctx context.Context, in StoveInput) (*ToolResult, error) {
	if !stoveGame.MatchString(in.Game) {
		return nil, fmt.Errorf("validation: --game must be the game id from STOVE Studio, such as GM-20A5-67F4E943_IND")
	}
	if n := utf8.RuneCountInString(in.Description); strings.TrimSpace(in.Description) == "" || n > 60 {
		return nil, fmt.Errorf("validation: --description needs 1 to 60 characters, such as \"Version 1.2.0\"")
	}
	dir, err := filepath.Abs(in.Dir)
	if err != nil {
		return nil, err
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) == 0 {
		return nil, fmt.Errorf("validation: %s must be a folder with the exported game", in.Dir)
	}
	tool := in.Tool
	if tool == "" {
		tool = "STOVEUploaderCLI"
	}
	command := []string{tool, "--game-id", in.Game, "--source", dir, "--description", in.Description,
		"--config", "(hidden)", "--caller-detail", "(hidden)", "--hide-progress"}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	for _, v := range []string{in.User, in.Password, in.CallerDetail} {
		if strings.TrimSpace(v) == "" {
			return nil, fmt.Errorf("validation: set BLAZIUM_STOVE_USER, BLAZIUM_STOVE_PASSWORD and BLAZIUM_STOVE_CALLER_DETAIL")
		}
	}
	// The account goes into a file that only this user can read, because arguments are visible to every user.
	config, err := yaml.Marshal(map[string]map[string]string{
		"build_info": {"game_id": in.Game, "source": dir, "description": in.Description},
		"credential": {"user_id": in.User, "password": in.Password},
	})
	if err != nil {
		return nil, err
	}
	temp, err := os.MkdirTemp("", "blazium-stove-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)
	file := filepath.Join(temp, "upload.yaml")
	if err := os.WriteFile(file, config, 0o600); err != nil {
		return nil, err
	}
	real := append([]string{}, command...)
	real[8], real[10] = file, in.CallerDetail
	out, err := run(ctx, in.Progress, nil, []string{in.Password, in.CallerDetail}, real)
	if err != nil {
		return nil, err
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}
