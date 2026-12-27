package stores

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// PokiCLI is the version of Poki's official tool. Its upload command may change between versions.
const PokiCLI = "@poki/cli@0.3.0"

var (
	digits       = regexp.MustCompile(`^[0-9]+$`)
	pokiGame     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)
	metaAges     = []string{"TEENS_AND_ADULTS", "MIXED_AGES", "CHILDREN"}
	metaBuild    = regexp.MustCompile(`(?i)build\s*id\D{0,10}(\d+)`)
	sideQuestURL = regexp.MustCompile(`^https://sdq\.st/(?:release-webhook|version-webhook/[^/]+)/([A-Za-z0-9._~%-]+)/?$`)
	sideQuestAPI = "https://sdq.st"
	microsoftID  = regexp.MustCompile(`^[A-Za-z0-9]{12}$`)
)

// ToolResult is the run, or the plan, of an official upload tool.
type ToolResult struct {
	Command []string `json:"command"`
	BuildID string   `json:"build_id,omitempty"`
	Answer  any      `json:"answer,omitempty"`
	DryRun  bool     `json:"dry_run"`
}

// job is one start of a tool.
type job struct {
	command []string
	dir     string // Folder to run in. Empty: the current one.
	stdin   string
	env     []string
	secrets []string
	both    bool // Return the messages together with the answer.
}

// run starts a tool. Its messages go to progress, and secrets are taken out of both streams.
func run(ctx context.Context, progress io.Writer, env, secrets, command []string) (string, error) {
	return runJob(ctx, progress, job{command: command, env: env, secrets: secrets})
}

func runJob(ctx context.Context, progress io.Writer, in job) (string, error) {
	command := in.command
	path, err := exec.LookPath(command[0])
	if err != nil {
		return "", fmt.Errorf("not_ready: %s was not found", command[0])
	}
	if path, err = filepath.Abs(path); err != nil {
		return "", err
	}
	program, args, err := batchFile(path, command[1:])
	if err != nil {
		return "", err
	}
	hide := func(text string) string { return hideAll(text, in.secrets) }
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = in.dir
	cmd.Env = append(os.Environ(), in.env...)
	if in.stdin != "" {
		cmd.Stdin = strings.NewReader(in.stdin)
	}
	if slices.Contains(command, "-mode=UploadBinary") {
		unrealArgs(cmd)
	}
	var out, warnings strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &warnings
	if in.both {
		cmd.Stderr = &out
	}
	err = cmd.Run()
	if text := strings.TrimSpace(hide(warnings.String())); text != "" {
		fmt.Fprintln(progress, text)
	}
	if err != nil {
		return "", fmt.Errorf("%s failed: %w: %s", filepath.Base(command[0]), err, strings.TrimSpace(hide(out.String())))
	}
	return hide(out.String()), nil
}

func hideAll(text string, secrets []string) string {
	for _, secret := range secrets {
		if secret = strings.TrimSpace(secret); secret != "" {
			text = strings.ReplaceAll(text, secret, "(hidden)")
		}
	}
	return text
}

// batchFile keeps arguments away from cmd.exe, which starts every .cmd file on Windows and reads & and %NAME% in them.
func batchFile(path string, args []string) (string, []string, error) {
	kind := strings.ToLower(filepath.Ext(path))
	if kind != ".cmd" && kind != ".bat" {
		return path, args, nil
	}
	dir := filepath.Dir(path)
	if script := filepath.Join(dir, "node_modules", "npm", "bin", "npx-cli.js"); strings.EqualFold(filepath.Base(path), "npx.cmd") {
		if _, err := os.Stat(script); err == nil {
			node := filepath.Join(dir, "node.exe")
			if _, err := os.Stat(node); err != nil {
				if node, err = exec.LookPath("node"); err != nil {
					return "", nil, fmt.Errorf("not_ready: node was not found")
				}
			}
			return node, append([]string{script}, args...), nil
		}
	}
	for _, arg := range args {
		quoted := strings.ContainsAny(arg, " \t")
		if strings.ContainsAny(arg, "\"\r\n") || strings.Count(arg, "%") > 1 || !quoted && strings.ContainsAny(arg, "&|<>^") {
			return "", nil, fmt.Errorf("validation: Windows cannot give a value with \", %%, &, |, <, >, ^ or a line break to %s. Change the value, or name a program that is not a .cmd file", filepath.Base(path))
		}
	}
	return path, args, nil
}

// npmTool is the start of a command: an installed program, or npx with a fixed version of a package.
func npmTool(tool, pkg, program string) []string {
	if tool != "" {
		return []string{tool}
	}
	return []string{"npx", "--yes", "--package=" + pkg, program}
}

// npmEnv stops the install scripts of packages.
var npmEnv = []string{"npm_config_ignore_scripts=true"}

// exportDir returns the full path of an exported game that holds the named files.
func exportDir(dir string, files ...string) (string, error) {
	for _, name := range files {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.IsDir() {
			return "", fmt.Errorf("validation: %s has no %s", dir, name)
		}
	}
	if list, err := os.ReadDir(dir); err != nil || len(list) == 0 {
		return "", fmt.Errorf("validation: %s must be a folder with the exported game", dir)
	}
	return filepath.Abs(dir)
}

// checkZip opens a ZIP file, looks for files at its top level, and returns its size.
func checkZip(path string, files ...string) (int64, error) {
	archive, err := zip.OpenReader(path)
	if err != nil || !strings.EqualFold(filepath.Ext(path), ".zip") {
		if err == nil {
			_ = archive.Close()
		}
		return 0, fmt.Errorf("validation: %s is not a ZIP file", path)
	}
	defer archive.Close()
	for _, name := range files {
		if !slices.ContainsFunc(archive.File, func(f *zip.File) bool { return f.Name == name }) {
			return 0, fmt.Errorf("validation: %s has no %s at its top level", path, name)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// secretFile writes a secret that a tool wants as a file. Only this user can read it.
func secretFile(value, prefix, name string) (path string, done func(), err error) {
	done = func() {}
	text, err := secretText(value, prefix, name)
	if err != nil {
		return "", done, err
	}
	temp, err := os.MkdirTemp("", "blazium-key-")
	if err != nil {
		return "", done, err
	}
	done = func() { _ = os.RemoveAll(temp) }
	path = filepath.Join(temp, "key")
	// Some CI systems keep a key in one line, with \n in it.
	if strings.HasPrefix(text, "-----") {
		text = strings.ReplaceAll(text, `\n`, "\n") + "\n"
	}
	if err = os.WriteFile(path, []byte(text), 0o600); err != nil {
		done()
	}
	return path, done, err
}

// PokiInput describes one new version of a game on Poki.
type PokiInput struct {
	Dir      string
	Game     string
	Label    string
	Notes    string
	Tool     string // Path of an installed poki program. Empty: npx with the pinned version.
	Wait     bool
	DryRun   bool
	Progress io.Writer
}

// Poki uploads a Web build with Poki's own tool. It creates a version and does not make it live.
func Poki(ctx context.Context, in PokiInput) (*ToolResult, error) {
	if !pokiGame.MatchString(in.Game) {
		return nil, fmt.Errorf("validation: --game must be the game id from Poki for Developers")
	}
	page, err := os.ReadFile(filepath.Join(in.Dir, "index.html"))
	if err != nil {
		return nil, fmt.Errorf("validation: %s has no index.html", in.Dir)
	}
	if strings.Contains(strings.ToLower(string(page)), `http-equiv="content-security-policy"`) {
		return nil, fmt.Errorf("validation: Poki refuses an index.html with a Content-Security-Policy meta tag")
	}
	dir, err := filepath.Abs(in.Dir)
	if err != nil {
		return nil, err
	}
	command := []string{"npx", "--yes", PokiCLI}
	if in.Tool != "" {
		command = []string{in.Tool}
	}
	command = append(command, "versions", "upload", "--game", in.Game, "--build-dir", dir, "--format", "json")
	if in.Label != "" {
		command = append(command, "--label", in.Label)
	}
	if in.Notes != "" {
		command = append(command, "--notes", in.Notes)
	}
	if in.Wait {
		command = append(command, "--wait")
	}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	out, err := run(ctx, in.Progress, []string{"npm_config_ignore_scripts=true"}, nil, command)
	if err != nil {
		return nil, fmt.Errorf("%w. Sign in once with: npx %s auth login", err, PokiCLI)
	}
	if json.Unmarshal([]byte(out), &res.Answer) != nil {
		res.Answer = strings.TrimSpace(out)
	}
	return res, nil
}

// MetaInput describes one Quest build for a release channel.
type MetaInput struct {
	APK      string
	AppID    string
	Secret   string
	Channel  string
	AgeGroup string
	Notes    string
	Tool     string // Path of ovr-platform-util.
	Store    bool
	Draft    bool
	DryRun   bool
	Progress io.Writer
}

// Meta uploads an APK with Meta's ovr-platform-util.
func Meta(ctx context.Context, in MetaInput) (*ToolResult, error) {
	if !digits.MatchString(in.AppID) {
		return nil, fmt.Errorf("validation: --app-id must be the number of the app in Meta's dashboard")
	}
	channel := strings.TrimSpace(in.Channel)
	if channel == "" || strings.HasPrefix(channel, "-") {
		return nil, fmt.Errorf("validation: --channel is required, such as alpha")
	}
	name, _, _ := strings.Cut(channel, ":")
	if strings.EqualFold(strings.TrimSpace(name), "store") && !in.Store {
		return nil, fmt.Errorf("validation: the channel store is what players get. Add --production if you mean it")
	}
	if !slices.Contains(metaAges, in.AgeGroup) {
		return nil, fmt.Errorf("validation: --age-group must be one of %s", strings.Join(metaAges, ", "))
	}
	if info, err := os.Stat(in.APK); err != nil || info.IsDir() || !strings.EqualFold(filepath.Ext(in.APK), ".apk") {
		return nil, fmt.Errorf("validation: %s is not an APK file", in.APK)
	}
	tool := in.Tool
	if tool == "" {
		tool = "ovr-platform-util"
	}
	command := []string{tool, "upload-quest-build", "--app-id", in.AppID, "--app-secret", "(hidden)", "--apk", in.APK,
		"--channel", channel, "--age-group", in.AgeGroup, "--disable-progress-bar"}
	if in.Notes != "" {
		command = append(command, "--notes", strings.ReplaceAll(in.Notes, "\n", `\n`))
	}
	if in.Draft {
		command = append(command, "--draft")
	}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if strings.TrimSpace(in.Secret) == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_META_APP_SECRET to the app secret")
	}
	real := slices.Clone(command)
	real[5] = in.Secret
	out, err := run(ctx, in.Progress, nil, []string{in.Secret}, real)
	if err != nil {
		return nil, err
	}
	res.Answer = strings.TrimSpace(out)
	if m := metaBuild.FindStringSubmatch(out); m != nil {
		res.BuildID = m[1]
	}
	return res, nil
}

// SideQuestInput tells SideQuest about a new version of a listing.
type SideQuestInput struct {
	Webhook     string // Address from App Studio. Secret.
	VersionCode string
	URL         string
	DryRun      bool
}

// SideQuest calls the webhook of a listing. It does not upload a file.
func SideQuest(ctx context.Context, in SideQuestInput) (map[string]any, error) {
	code, err := strconv.ParseInt(in.VersionCode, 10, 32)
	if err != nil || code <= 0 {
		return nil, fmt.Errorf("validation: --version-code must be the version code of the APK")
	}
	if in.URL != "" && !strings.HasPrefix(in.URL, "https://") {
		return nil, fmt.Errorf("validation: --url must be an https address of the APK")
	}
	plan := map[string]any{"version_code": code, "apk_url": in.URL, "dry_run": in.DryRun}
	m := sideQuestURL.FindStringSubmatch(strings.TrimSpace(in.Webhook))
	if in.Webhook == "" && in.DryRun {
		return plan, nil
	}
	if m == nil {
		return nil, fmt.Errorf("validation: set BLAZIUM_SIDEQUEST_WEBHOOK to the webhook address from App Studio, https://sdq.st/release-webhook/...")
	}
	if in.DryRun {
		return plan, nil
	}
	var body io.Reader
	if in.URL != "" {
		raw, err := json.Marshal(map[string]string{"url": in.URL})
		if err != nil {
			return nil, err
		}
		body = strings.NewReader(string(raw))
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/version-webhook/%d/%s", sideQuestAPI, code, m[1]), body)
	if err != nil {
		return nil, fmt.Errorf("SideQuest: the webhook address is not usable")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		// The error text of net/http holds the whole secret address.
		return nil, fmt.Errorf("SideQuest could not be reached")
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	text := strings.ReplaceAll(strings.TrimSpace(string(answer)), m[1], "(hidden)")
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("SideQuest HTTP %d: %s", resp.StatusCode, text)
	}
	plan["answer"] = text
	return plan, nil
}

// MicrosoftInput describes one MSIX package for the Microsoft Store.
type MicrosoftInput struct {
	Package  string
	AppID    string
	Flight   string
	Rollout  float64
	Tool     string // Path of msstore.
	Submit   bool
	DryRun   bool
	Progress io.Writer
}

// Microsoft uploads a package with Microsoft's own tool. The tool keeps its sign-in itself.
func Microsoft(ctx context.Context, in MicrosoftInput) (*ToolResult, error) {
	if !microsoftID.MatchString(in.AppID) {
		return nil, fmt.Errorf("validation: --app-id must be the 12 characters of the Store ID in Partner Center, such as 9NBLGGH4R315")
	}
	// The tool compares the ending exactly.
	if info, err := os.Stat(in.Package); err != nil || info.IsDir() || !slices.Contains([]string{".msix", ".msixbundle", ".msixupload"}, filepath.Ext(in.Package)) {
		return nil, fmt.Errorf("validation: %s is not an .msix, .msixbundle or .msixupload file. Pack a Windows export first with: deploy microsoft-store pack", in.Package)
	}
	if strings.HasPrefix(in.Flight, "-") {
		return nil, fmt.Errorf("validation: --flight must be the id of a package flight")
	}
	if in.Rollout < 0 || in.Rollout > 100 {
		return nil, fmt.Errorf("validation: --rollout must be between 0 and 100")
	}
	file, err := filepath.Abs(in.Package)
	if err != nil {
		return nil, err
	}
	command := []string{"msstore"}
	if in.Tool != "" {
		command = []string{in.Tool}
	}
	command = append(command, "publish", file, "--appId", in.AppID)
	if in.Flight != "" {
		command = append(command, "--flightId", in.Flight)
	}
	if in.Rollout > 0 {
		command = append(command, "--packageRolloutPercentage", strconv.FormatFloat(in.Rollout, 'f', -1, 64))
	}
	if !in.Submit {
		command = append(command, "--noCommit")
	}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	out, err := run(ctx, in.Progress, nil, nil, command)
	if err != nil {
		return nil, fmt.Errorf("%w. Sign in once with: msstore reconfigure", err)
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}
