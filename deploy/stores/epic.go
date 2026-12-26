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

// epicSecretEnv is the variable from which Epic's tool reads the client secret, so it is in no argument.
const epicSecretEnv = "BLAZIUM_EPIC_CLIENT_SECRET"

var (
	epicID      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	epicVersion = regexp.MustCompile(`^[A-Za-z0-9.+_-]{1,100}$`)
)

// EpicInput describes one desktop build for the Epic Games Store.
type EpicInput struct {
	Dir          string
	Organization string
	Product      string
	Artifact     string
	ClientID     string
	Secret       string
	Version      string
	Launch       string // Program that the Epic launcher starts, inside Dir.
	LaunchArgs   string
	Tool         string // Path of BuildPatchTool.
	DryRun       bool
	Progress     io.Writer
}

// Epic uploads a folder with Epic's BuildPatch Tool. Attaching it to the artifact is a step in the Developer Portal.
func Epic(ctx context.Context, in EpicInput) (*ToolResult, error) {
	for _, id := range [][2]string{{"--organization", in.Organization}, {"--product", in.Product}, {"--artifact", in.Artifact}} {
		if !epicID.MatchString(id[1]) {
			return nil, fmt.Errorf("validation: %s must be the id from Epic's Developer Portal", id[0])
		}
	}
	if !epicVersion.MatchString(in.Version) {
		return nil, fmt.Errorf("validation: --version needs 1 to 100 letters, digits or .+-_ and must be new for every upload and platform, such as 1.2.0-windows")
	}
	if strings.ContainsAny(in.LaunchArgs+in.Dir, "\"\r\n") {
		return nil, fmt.Errorf("validation: the folder and --launch-args must not contain quotes or line breaks")
	}
	dir, err := filepath.Abs(in.Dir)
	if err != nil {
		return nil, err
	}
	launch := filepath.FromSlash(in.Launch)
	if info, err := os.Stat(filepath.Join(dir, launch)); !filepath.IsLocal(launch) || err != nil || info.IsDir() {
		return nil, fmt.Errorf("validation: --launch must be the program inside %s that players start", in.Dir)
	}
	tool := in.Tool
	if tool == "" {
		tool = "BuildPatchTool"
	}
	command := []string{tool, "-mode=UploadBinary", "-OrganizationId=" + in.Organization, "-ProductId=" + in.Product,
		"-ArtifactId=" + in.Artifact, "-ClientId=" + in.ClientID, "-ClientSecretEnvVar=" + epicSecretEnv,
		"-BuildRoot=" + filepath.ToSlash(dir), "-BuildVersion=" + in.Version,
		"-AppLaunch=" + filepath.ToSlash(launch), "-AppArgs=" + in.LaunchArgs}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if !epicID.MatchString(in.ClientID) || strings.TrimSpace(in.Secret) == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_EPIC_CLIENT_ID and %s to the BPT credentials from Product Settings", epicSecretEnv)
	}
	cloud, err := os.MkdirTemp("", "blazium-epic-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(cloud)
	real := append(append([]string{}, command...), "-CloudDir="+filepath.ToSlash(cloud))
	if _, err := run(ctx, in.Progress, []string{epicSecretEnv + "=" + in.Secret}, []string{in.Secret}, real); err != nil {
		return nil, err
	}
	res.Answer = "Uploaded. Attach the build to the artifact in the Developer Portal, under Artifacts and Binaries."
	return res, nil
}
