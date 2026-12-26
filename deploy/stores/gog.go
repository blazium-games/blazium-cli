package stores

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var gogWord = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._+-]{0,99}$`)

// GOGInput describes one build for GOG.
type GOGInput struct {
	Project        string // Project file from GOG's Build Creator.
	Version        string
	Branch         string
	BranchPassword string
	Username       string
	Password       string
	Tool           string // Path of GOGGalaxyPipelineBuilder.
	DryRun         bool
	Progress       io.Writer
}

// GOG uploads a build with GOG's own tool. A person publishes it to players in the Developer Portal.
func GOG(ctx context.Context, in GOGInput) (*ToolResult, error) {
	raw, err := os.ReadFile(in.Project)
	if err != nil {
		return nil, fmt.Errorf("validation: %s cannot be read. GOG's Build Creator makes this project file", in.Project)
	}
	var file struct {
		Project struct {
			BaseProductID any    `json:"baseProductId"`
			ClientSecret  string `json:"clientSecret"`
			Version       string `json:"versionName"`
		} `json:"project"`
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))))
	decoder.UseNumber()
	if decoder.Decode(&file) != nil || !digits.MatchString(fmt.Sprint(file.Project.BaseProductID)) {
		return nil, fmt.Errorf("validation: %s is not a project file for GOG's Pipeline Builder. It needs project.baseProductId", in.Project)
	}
	if in.Version == "" && file.Project.Version == "" {
		return nil, fmt.Errorf("validation: --version is required, because the project file names none")
	}
	if in.Version != "" && !gogWord.MatchString(in.Version) {
		return nil, fmt.Errorf("validation: --version needs 1 to 100 letters, digits or .+-_, such as 1.2.0")
	}
	if in.Branch != "" && !gogWord.MatchString(in.Branch) {
		return nil, fmt.Errorf("validation: --branch must be the name of a private branch in the Developer Portal")
	}
	if strings.EqualFold(in.Branch, "master") {
		return nil, fmt.Errorf("validation: GOG's tool cannot publish to Master, the branch that players get. Do that in the Developer Portal")
	}
	project, err := filepath.Abs(in.Project)
	if err != nil {
		return nil, err
	}
	tool := in.Tool
	if tool == "" {
		tool = "GOGGalaxyPipelineBuilder"
	}
	command := []string{tool, "build-game", project, "--silent"}
	if in.Version != "" {
		command = append(command, "--version", in.Version)
	}
	if in.Branch != "" {
		command = append(command, "--branch", in.Branch)
	}
	real := slices.Clone(command)
	secret := func(name, value string) {
		command = append(command, name, "(hidden)")
		real = append(real, name, value)
	}
	if in.Branch != "" && in.BranchPassword != "" {
		secret("--branch_password", in.BranchPassword)
	}
	if (in.Username == "") != (in.Password == "") {
		return nil, fmt.Errorf("validation: set both BLAZIUM_GOG_USERNAME and BLAZIUM_GOG_PASSWORD, or none to use the sign-in that the tool keeps")
	}
	if in.Username != "" {
		secret("--username", in.Username)
		secret("--password", in.Password)
	}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if _, err := run(ctx, in.Progress, nil, []string{in.Password, in.BranchPassword, in.Username, file.Project.ClientSecret}, real); err != nil {
		return nil, err
	}
	res.Answer = "Uploaded. Test the build, then publish it to Master in GOG's Developer Portal."
	return res, nil
}
