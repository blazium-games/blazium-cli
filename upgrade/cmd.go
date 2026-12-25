package upgrade

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/blazium-games/blazium-cli/manifest"
	"github.com/blazium-games/blazium-cli/output"

	"github.com/spf13/cobra"
)

const manifestURL = "https://cdn.blazium.app/cli/cli.json"

// ManifestURL returns the CDN cli.json URL with a cache-bust query.
func ManifestURL() string {
	return fmt.Sprintf("%s?nocache=%d", manifestURL, time.Now().Unix())
}

// Options configures the upgrade command.
type Options struct {
	CurrentVersion string
	Format         *string
}

// NewCommand returns the upgrade Cobra command.
func NewCommand(opts Options) *cobra.Command {
	var target string
	var dryRun bool

	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Update blazium-cli from the CDN manifest",
		Long: `Downloads the latest (or --target) blazium-cli build from https://cdn.blazium.app/cli/cli.json,
verifies sha256, and replaces the running binary.`,
		Example: `  blazium-cli upgrade --dry-run
  blazium-cli upgrade
  blazium-cli upgrade --target 1.2.3`,
		RunE: func(cmd *cobra.Command, args []string) error {
			format := "human"
			if opts.Format != nil {
				format = *opts.Format
			}
			plan, err := ResolvePlan(opts.CurrentVersion, target)
			if err != nil {
				return err
			}
			if dryRun {
				return output.Write(format, map[string]any{
					"dry_run":         true,
					"current_version": opts.CurrentVersion,
					"target_version":  plan.Version,
					"url":             plan.URL,
					"sha256":          plan.SHA256,
					"filename":        plan.Filename,
					"size":            plan.Size,
				})
			}
			if err := Apply(plan); err != nil {
				return err
			}
			return output.Write(format, map[string]any{
				"ok":        true,
				"previous":  opts.CurrentVersion,
				"installed": plan.Version,
				"path":      plan.DestPath,
			})
		},
	}
	cmd.Flags().StringVar(&target, "target", "", "Specific CLI version to install (default: manifest latest)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show the planned download without installing")
	return cmd
}

// Plan holds a resolved upgrade download.
type Plan struct {
	Version  string
	URL      string
	SHA256   string
	Filename string
	Size     int64
	DestPath string
}

// ResolvePlan resolves which CLI artifact to install.
func ResolvePlan(current, target string) (Plan, error) {
	resp, err := http.Get(ManifestURL())
	if err != nil {
		return Plan{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Plan{}, fmt.Errorf("fetch CLI manifest: HTTP %s", resp.Status)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Plan{}, err
	}
	doc, err := manifest.ParseDocument(body)
	if err != nil {
		return Plan{}, err
	}
	ver := strings.TrimSpace(target)
	if ver == "" {
		ver = strings.TrimSpace(doc.Latest)
	}
	if ver == "" {
		return Plan{}, fmt.Errorf("manifest has no latest version")
	}
	entry, ok := doc.Versions[ver]
	if !ok {
		return Plan{}, fmt.Errorf("version %q not found in CLI manifest", ver)
	}
	platform := runtime.GOOS
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x86_64"
	}
	var dl *manifest.Download
	for i := range entry.Downloads {
		d := &entry.Downloads[i]
		if strings.EqualFold(d.Platform, platform) && archMatches(d.Arch, arch) {
			dl = d
			break
		}
	}
	if dl == nil {
		return Plan{}, fmt.Errorf("no CLI download for %s/%s in version %s", platform, arch, ver)
	}
	exe, err := os.Executable()
	if err != nil {
		return Plan{}, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Version:  ver,
		URL:      dl.DownloadURL,
		SHA256:   dl.Sha256,
		Filename: dl.Filename,
		Size:     dl.Size,
		DestPath: exe,
	}, nil
}

func archMatches(manifestArch, want string) bool {
	a := strings.ToLower(manifestArch)
	w := strings.ToLower(want)
	if a == w {
		return true
	}
	if (a == "amd64" && w == "x86_64") || (a == "x86_64" && w == "amd64") {
		return true
	}
	return false
}

// DownloadTempPath returns a writable temp file path for a CLI download.
func DownloadTempPath(version string) (string, error) {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			return r
		default:
			return '-'
		}
	}, strings.TrimSpace(version))
	if safe == "" {
		safe = "cli"
	}
	f, err := os.CreateTemp("", fmt.Sprintf("blazium-cli-%s-*.download", safe))
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

// errNewVersion means that the downloaded program is not usable, so administrator rights
// would not help.
var errNewVersion = errors.New("the new version was not installed, the installed one is unchanged")

// IsPermissionError reports whether err is an access/permission denial.
func IsPermissionError(err error) bool {
	if err == nil || errors.Is(err, errNewVersion) {
		return false
	}
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		if errors.Is(pe.Err, os.ErrPermission) || errors.Is(pe.Err, syscall.EACCES) || errors.Is(pe.Err, syscall.EPERM) {
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "access is denied") || strings.Contains(msg, "permission denied")
}

// Apply downloads and replaces the current binary.
// Downloads always land in the process temp directory; when the install
// directory is not writable, the final replace is retried with elevation.
func Apply(plan Plan) error {
	tmp, err := DownloadTempPath(plan.Version)
	if err != nil {
		return err
	}
	resp, err := http.Get(plan.URL)
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_ = os.Remove(tmp)
		return fmt.Errorf("download CLI: HTTP %s", resp.Status)
	}
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	h := sha256.New()
	w := io.MultiWriter(out, h)
	if _, err := io.Copy(w, resp.Body); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if plan.SHA256 != "" && !strings.EqualFold(sum, plan.SHA256) {
		_ = os.Remove(tmp)
		return fmt.Errorf("sha256 mismatch: got %s want %s", sum, plan.SHA256)
	}

	if err := ReplaceCLI(plan.DestPath, tmp, plan.SHA256); err != nil {
		if !IsPermissionError(err) {
			_ = os.Remove(tmp)
			return err
		}
		if err2 := elevateReplaceCLI(tmp, plan.DestPath, plan.SHA256); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	_ = os.Remove(tmp)
	return nil
}

// ReplaceExecutable installs newPath at dest, also when dest does not exist yet.
func ReplaceExecutable(dest, newPath string) error {
	return replaceExecutable(dest, newPath, nil)
}

// ReplaceCLI is ReplaceExecutable for blazium-cli itself. The installed program is only
// replaced when the new one has the expected checksum (if given) and starts.
func ReplaceCLI(dest, newPath, sha string) error {
	return replaceExecutable(dest, newPath, func(staged string) error {
		if sha != "" {
			sum, err := fileSHA256(staged)
			if err != nil {
				return err
			}
			if !strings.EqualFold(sum, sha) {
				return fmt.Errorf("sha256 mismatch: got %s want %s", sum, sha)
			}
		}
		return checkStarts(staged)
	})
}

// replaceExecutable copies newPath next to dest, checks the copy, and then renames it to
// dest. Until that rename, the installed program stays as it is.
func replaceExecutable(dest, newPath string, check func(staged string) error) error {
	dest = filepath.Clean(dest)
	newPath = filepath.Clean(newPath)
	dir := filepath.Dir(dest)
	mode := os.FileMode(0o755)
	like := dir
	installed := true
	if info, err := os.Stat(dest); err == nil {
		mode |= info.Mode().Perm()
		like = dest
	} else if os.IsNotExist(err) {
		installed = false
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	} else {
		return err
	}

	staged, err := stage(newPath, dir, like, mode)
	if err != nil {
		return err
	}
	defer os.Remove(staged)
	if check != nil {
		if err := check(staged); err != nil {
			return fmt.Errorf("%w: %v", errNewVersion, err)
		}
	}

	if runtime.GOOS == "windows" && installed {
		// A running program cannot be overwritten, but it can be renamed.
		old := dest + ".old"
		_ = os.Remove(old)
		if err := os.Rename(dest, old); err != nil {
			return err
		}
		if err := os.Rename(staged, dest); err != nil {
			_ = os.Rename(old, dest)
			return err
		}
	} else if err := os.Rename(staged, dest); err != nil {
		return err
	}
	_ = os.Remove(newPath)
	return nil
}

// stage copies src into dir with the given mode, and returns the path of the copy.
func stage(src, dir, like string, mode os.FileMode) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	pattern := ".blazium-new-*"
	if runtime.GOOS == "windows" {
		pattern += ".exe"
	}
	out, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	name := out.Name()
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = takeOwner(name, like)
	}
	if err == nil {
		err = os.Chmod(name, mode)
	}
	if err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

// checkStarts runs "<path> --version".
func checkStarts(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("the new version does not start: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ElevateReplace re-runs replace-bin with admin/root privileges.
func ElevateReplace(from, to string) error {
	return ElevateReplaceWithSidecar(from, to, "", "")
}

func elevateReplaceCLI(from, to, sha string) error {
	return elevateReplace(from, to, "", "", "--cli", "--sha256", sha)
}

// ElevateWriteFile writes contents to path with admin/root privileges.
func ElevateWriteFile(path, contents string) error {
	return ElevateReplaceWithSidecar("", "", path, contents)
}

// ElevateReplaceWithSidecar elevates replace-bin, optionally writing a sidecar file.
func ElevateReplaceWithSidecar(from, to, sidecarPath, sidecarContents string) error {
	return elevateReplace(from, to, sidecarPath, sidecarContents)
}

func elevateReplace(from, to, sidecarPath, sidecarContents string, extra ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	if from != "" {
		from, err = filepath.Abs(from)
		if err != nil {
			return err
		}
	}
	if to != "" {
		to, err = filepath.Abs(to)
		if err != nil {
			return err
		}
	}
	if sidecarPath != "" {
		sidecarPath, err = filepath.Abs(sidecarPath)
		if err != nil {
			return err
		}
	}

	args := append(replaceBinArgs(from, to, sidecarPath, sidecarContents), extra...)
	switch runtime.GOOS {
	case "windows":
		return elevateReplaceWindows(exe, to, args)
	case "linux":
		return elevateReplaceLinux(exe, to, args)
	default:
		return fmt.Errorf("cannot elevate CLI replace on %s; install to a user-writable path or re-run as root", runtime.GOOS)
	}
}

func replaceBinArgs(from, to, sidecarPath, sidecarContents string) []string {
	args := []string{"update", "replace-bin"}
	if from != "" && to != "" {
		args = append(args, "--from", from, "--to", to)
	}
	if sidecarPath != "" {
		args = append(args, "--version-file", sidecarPath, "--version", sidecarContents)
	}
	return args
}

func elevateReplaceWindows(exe, to string, raw []string) error {
	quoted := make([]string, 0, len(raw))
	for _, a := range raw {
		quoted = append(quoted, psQuote(a))
	}
	psArgs := strings.Join(quoted, ",")
	script := fmt.Sprintf(
		"$p = Start-Process -FilePath %s -ArgumentList @(%s) -Verb RunAs -Wait -PassThru; if ($null -eq $p) { exit 1223 }; exit $p.ExitCode",
		psQuote(exe),
		psArgs,
	)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1223 {
			return fmt.Errorf("elevation cancelled; cannot write %s (Access is denied)", to)
		}
		return fmt.Errorf("elevated CLI replace failed: %w", err)
	}
	return nil
}

func elevateReplaceLinux(exe, to string, raw []string) error {
	args := append([]string{exe}, raw...)
	var cmd *exec.Cmd
	if _, err := exec.LookPath("pkexec"); err == nil {
		cmd = exec.Command("pkexec", args...)
	} else if _, err := exec.LookPath("sudo"); err == nil {
		cmd = exec.Command("sudo", args...)
	} else {
		return fmt.Errorf("permission denied writing %s; install pkexec/sudo or re-run as root", to)
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("elevated CLI replace failed: %w", err)
	}
	return nil
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
