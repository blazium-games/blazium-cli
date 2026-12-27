package stores

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Versions of the official tools for mini games.
const (
	WeChatCLI   = "miniprogram-ci@2.1.31"
	DouyinCLI   = "tt-ide-cli@0.1.35"
	TikTokCLI   = "@ttmg/cli@0.5.14"
	MeituanCLI  = "mgc-cli-external@0.1.20"
	AlipayCLI   = "minidev@2.2.5"
	BilibiliCLI = "bili-sgame-cli@2.1.27"
	ZaloCLI     = "zmp-cli@4.0.8"
)

var (
	miniApp     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	fourNumbers = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(\.[0-9]+)?$`)
	bilibiliURL = regexp.MustCompile(`\[cli console\]\|2\|([^|\s]*)\|`)
)

// MiniGameInput describes one mini game project. Each platform uses the fields that it needs.
type MiniGameInput struct {
	Dir      string
	App      string // App ID, client key, or user id at Bilibili.
	Version  string
	Notes    string
	Channel  string
	Robot    int
	Email    string
	Secret   string // Key, token or password.
	Tool     string // Path of an installed tool. Empty: npx with the pinned version.
	DryRun   bool
	Progress io.Writer
}

func (in *MiniGameInput) app(flag string) error {
	if !miniApp.MatchString(in.App) {
		return fmt.Errorf("validation: %s must be the id from the platform's console", flag)
	}
	return nil
}

// notes checks the text. Every tool here asks in the terminal, or fails, when the text is missing or has line breaks.
func (in *MiniGameInput) notes(most int) error {
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Notes == "" || strings.ContainsAny(in.Notes, "\r\n") || utf8.RuneCountInString(in.Notes) > most {
		return fmt.Errorf("validation: --notes must be one line of up to %d characters about this version", most)
	}
	return nil
}

func (in *MiniGameInput) upload(ctx context.Context, start job) (string, error) {
	start.env = append(slices.Clone(npmEnv), start.env...)
	start.secrets = append(start.secrets, in.Secret)
	start.both = true
	return runJob(ctx, in.Progress, start)
}

// WeChat uploads a development version of a mini game with WeChat's own tool.
func WeChat(ctx context.Context, in MiniGameInput) (*ToolResult, error) {
	dir, err := exportDir(in.Dir, "project.config.json", "game.js", "game.json")
	if err != nil {
		return nil, err
	}
	if err := in.app("--app-id"); err != nil {
		return nil, err
	}
	if !threeNumbers.MatchString(in.Version) {
		return nil, fmt.Errorf("validation: --version must look like 1.2.0")
	}
	if in.Robot < 1 || in.Robot > 30 {
		return nil, fmt.Errorf("validation: --robot must be a number from 1 to 30")
	}
	if err := in.notes(200); err != nil {
		return nil, err
	}
	build := func(key string) []string {
		return append(npmTool(in.Tool, WeChatCLI, "miniprogram-ci"), "upload", "--pp", dir, "--pkp", key, "--appid", in.App,
			"--uv", in.Version, "--ud", in.Notes, "-r", strconv.Itoa(in.Robot), "--pt", "miniGame", "--use-project-config", "true")
	}
	res := &ToolResult{Command: build("(key file)"), DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	key, done, err := secretFile(in.Secret, "-----BEGIN", "BLAZIUM_WECHAT_KEY")
	if err != nil {
		return nil, err
	}
	defer done()
	out, err := in.upload(ctx, job{command: build(key)})
	if err != nil {
		return nil, fmt.Errorf("%w. WeChat takes uploads only from the addresses on the list beside the upload key", err)
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}

// Douyin uploads a test version of a mini game with Douyin's own tool.
func Douyin(ctx context.Context, in MiniGameInput) (*ToolResult, error) {
	dir, err := exportDir(in.Dir, "project.config.json", "game.json")
	if err != nil {
		return nil, err
	}
	if err := in.app("--app-id"); err != nil {
		return nil, err
	}
	// The tool uploads to the app that the project names.
	var project struct {
		App string `json:"appid"`
	}
	if err := readJSON(filepath.Join(dir, "project.config.json"), &project); err != nil {
		return nil, err
	}
	if project.App != in.App {
		return nil, fmt.Errorf("validation: project.config.json names the app %q, not %q", project.App, in.App)
	}
	if !threeNumbers.MatchString(in.Version) {
		return nil, fmt.Errorf("validation: --version must look like 1.2.0")
	}
	if err := in.notes(200); err != nil {
		return nil, err
	}
	tool := npmTool(in.Tool, DouyinCLI, "tma")
	command := append(tool[:len(tool):len(tool)], "upload", dir, "-v", in.Version, "-c", in.Notes)
	if in.Channel != "" {
		if !digits.MatchString(in.Channel) {
			return nil, fmt.Errorf("validation: --channel must be the number of a test channel")
		}
		command = append(command, "--channel", in.Channel)
	}
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if strings.TrimSpace(in.Secret) == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_DOUYIN_TOKEN to the upload token from the console")
	}
	// The tool keeps the token in a file. This folder goes away with it.
	home, err := os.MkdirTemp("", "blazium-douyin-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(home)
	env := []string{"TMA_CLI_HOME=" + home}
	out, err := in.upload(ctx, job{command: append(tool[:len(tool):len(tool)], "set-app-config", in.App, "--token", in.Secret), env: env})
	if err != nil {
		return nil, err
	}
	if !strings.Contains(out, "Set app config success") {
		return nil, fmt.Errorf("Douyin's tool did not take the token: %s", strings.TrimSpace(out))
	}
	if out, err = in.upload(ctx, job{command: command, env: env}); err != nil {
		return nil, err
	}
	if !strings.Contains(out, "Upload success") { // The tool ends with 0 when Douyin refuses.
		return nil, fmt.Errorf("Douyin did not take the build: %s", strings.TrimSpace(out))
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}

// TikTok uploads a version of a mini game with TikTok's own tool. It does not send it to review.
func TikTok(ctx context.Context, in MiniGameInput) (*ToolResult, error) {
	dir, err := exportDir(in.Dir, "game.js", "game.json")
	if err != nil {
		return nil, err
	}
	if err := in.app("--client-key"); err != nil {
		return nil, err
	}
	if err := in.notes(200); err != nil {
		return nil, err
	}
	if (in.Email == "") != (in.Secret == "") {
		return nil, fmt.Errorf("validation: set both BLAZIUM_TIKTOK_EMAIL and BLAZIUM_TIKTOK_PASSWORD, or neither")
	}
	tool := npmTool(in.Tool, TikTokCLI, "ttmg")
	command := append(tool[:len(tool):len(tool)], "upload", "--client-key", in.App, "--dir", dir, "--note", in.Notes, "--format", "json")
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	env := []string{"TTMG_TELEMETRY_DISABLED=1", "DO_NOT_TRACK=1"}
	if in.Email != "" {
		login := append(tool[:len(tool):len(tool)], "login", "--implicit")
		if _, err := in.upload(ctx, job{command: login, env: append(slices.Clone(env), "TTMG_LOGIN_EMAIL="+in.Email, "TTMG_LOGIN_PASSWORD="+in.Secret)}); err != nil {
			return nil, fmt.Errorf("not_ready: TikTok did not accept the sign-in: %w", err)
		}
	}
	out, err := in.upload(ctx, job{command: command, env: env})
	if err != nil {
		if strings.Contains(strings.ReplaceAll(err.Error(), " ", ""), `"platformWrite":true`) {
			return nil, fmt.Errorf("outcome_unknown: TikTok may have the build already. Look at the developer portal before you try again: %w", err)
		}
		return nil, err
	}
	var answer struct {
		Status  string `json:"status"`
		Version any    `json:"versionId"`
	}
	text := out
	if start, end := strings.Index(out, "{"), strings.LastIndex(out, "}"); start >= 0 && end > start {
		text = out[start : end+1]
	}
	read := json.NewDecoder(strings.NewReader(text))
	read.UseNumber()
	if read.Decode(&answer) != nil || answer.Status != "ready" {
		return nil, fmt.Errorf("TikTok did not take the build: %s", strings.TrimSpace(out))
	}
	if answer.Version != nil {
		res.BuildID = fmt.Sprint(answer.Version)
	}
	res.Answer = json.RawMessage(text)
	return res, nil
}

// The secret stays out of this file. The tool runs it as code.
const meituanConfig = `module.exports = {
  type: 'game',
  appId: process.env.BLAZIUM_MGC_APP,
  appSecret: process.env.BLAZIUM_MGC_SECRET,
  entry: process.env.BLAZIUM_MGC_DIR,
  isToES5: false
}
`

// Meituan uploads a development version of a mini game with Meituan's own tool.
func Meituan(ctx context.Context, in MiniGameInput) (*ToolResult, error) {
	dir, err := exportDir(in.Dir, "game.js", "game.json")
	if err != nil {
		return nil, err
	}
	if err := in.app("--app-id"); err != nil {
		return nil, err
	}
	if err := in.notes(200); err != nil {
		return nil, err
	}
	command := append(npmTool(in.Tool, MeituanCLI, "mgc"), "publish", "--remark", in.Notes)
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if strings.TrimSpace(in.Secret) == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_MEITUAN_APP_SECRET to the AppSecret of the game")
	}
	work, err := os.MkdirTemp("", "blazium-meituan-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	if err := os.WriteFile(filepath.Join(work, "mgc.config.js"), []byte(meituanConfig), 0o600); err != nil {
		return nil, err
	}
	out, err := in.upload(ctx, job{command: command, dir: work, env: []string{"BLAZIUM_MGC_APP=" + in.App, "BLAZIUM_MGC_SECRET=" + in.Secret, "BLAZIUM_MGC_DIR=" + dir}})
	if err != nil {
		return nil, err
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}

// Alipay uploads a development version of a mini game with Alipay's own tool.
func Alipay(ctx context.Context, in MiniGameInput) (*ToolResult, error) {
	dir, err := exportDir(in.Dir, "game.js", "game.json")
	if err != nil {
		return nil, err
	}
	if err := in.app("--app-id"); err != nil {
		return nil, err
	}
	if !threeNumbers.MatchString(in.Version) {
		return nil, fmt.Errorf("validation: --version must look like 1.2.0")
	}
	if in.Notes != "" {
		if err := in.notes(199); err != nil {
			return nil, err
		}
	}
	build := func(key string) []string {
		command := append(npmTool(in.Tool, AlipayCLI, "minidev"), "upload", "--project", dir, "--app-id", in.App,
			"--version", in.Version, "--game", "--identity-key-path", key)
		if in.Notes != "" {
			command = append(command, "--version-description", in.Notes)
		}
		return command
	}
	res := &ToolResult{Command: build("(key file)"), DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	path, done, err := secretFile(in.Secret, "{", "BLAZIUM_ALIPAY_IDENTITY_KEY")
	if err != nil {
		return nil, err
	}
	defer done()
	var key struct {
		Alipay struct {
			Authentication struct {
				PrivateKey string `json:"privateKey"`
				ToolID     string `json:"toolId"`
			} `json:"authentication"`
		} `json:"alipay"`
	}
	if readJSON(path, &key) != nil || key.Alipay.Authentication.PrivateKey == "" || key.Alipay.Authentication.ToolID == "" {
		return nil, fmt.Errorf("validation: BLAZIUM_ALIPAY_IDENTITY_KEY is not the key file that minidev writes at login. It needs alipay.authentication.privateKey and toolId")
	}
	out, err := in.upload(ctx, job{command: build(path), secrets: []string{key.Alipay.Authentication.PrivateKey}})
	if err != nil {
		return nil, err
	}
	if !strings.Contains(out, "本次上传版本") { // "Version of this upload". The tool can end with 0 after an error.
		return nil, fmt.Errorf("Alipay did not confirm the upload: %s", strings.TrimSpace(out))
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}

// Bilibili uploads a development version of a mini game with Bilibili's own tool.
func Bilibili(ctx context.Context, in MiniGameInput) (*ToolResult, error) {
	dir, err := exportDir(in.Dir, "game.js", "game.json")
	if err != nil {
		return nil, err
	}
	if !digits.MatchString(in.App) {
		return nil, fmt.Errorf("validation: --user must be the number of your Bilibili account")
	}
	var game struct {
		App     string `json:"appId"`
		Version string `json:"version"`
	}
	if err := readJSON(filepath.Join(dir, "game.json"), &game); err != nil {
		return nil, err
	}
	if !miniApp.MatchString(game.App) || !fourNumbers.MatchString(game.Version) {
		return nil, fmt.Errorf("validation: game.json needs appId, and version such as 1.2.0")
	}
	if err := in.notes(200); err != nil {
		return nil, err
	}
	tool := npmTool(in.Tool, BilibiliCLI, "bili-sgame-cli")
	command := append(tool[:len(tool):len(tool)], "upload", in.App, in.Notes)
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if token := strings.TrimSpace(in.Secret); token == "" || strings.ContainsAny(token, "\r\n") {
		return nil, fmt.Errorf("validation: set BLAZIUM_BILIBILI_TOKEN to the upload token of the game")
	}
	login := append(tool[:len(tool):len(tool)], "login")
	if _, err := in.upload(ctx, job{command: login, dir: dir, stdin: in.App + "\n" + game.App + "\n" + strings.TrimSpace(in.Secret) + "\n"}); err != nil {
		return nil, fmt.Errorf("not_ready: Bilibili's tool did not take the token: %w", err)
	}
	out, err := in.upload(ctx, job{command: command, dir: dir})
	if err != nil {
		return nil, err
	}
	done := bilibiliURL.FindStringSubmatch(out)
	if done == nil { // The tool ends with 0 when Bilibili refuses.
		return nil, fmt.Errorf("Bilibili did not take the build: %s", strings.TrimSpace(out))
	}
	res.Answer = map[string]string{"version": game.Version, "url": done[1]}
	return res, nil
}

const (
	zaloFile = 3 << 20
	zaloAll  = 10 << 20
)

// Zalo uploads a development version of a mini app with Zalo's own tool.
func Zalo(ctx context.Context, in MiniGameInput) (*ToolResult, error) {
	dir, err := exportDir(in.Dir, "index.html", "app-config.json")
	if err != nil {
		return nil, err
	}
	if !digits.MatchString(in.App) {
		return nil, fmt.Errorf("validation: --app-id must be the number of the Mini App")
	}
	if err := in.notes(200); err != nil {
		return nil, err
	}
	// Zalo's tool checks both limits after packing. The second one is for the packed size, so only the first is certain here.
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("validation: %s is not a normal file", path)
		}
		info, err := entry.Info()
		if err == nil && info.Size() > zaloFile {
			err = fmt.Errorf("validation: Zalo takes files up to 3 MB and %d MB in all. %s has %.1f MB. The Blazium engine is larger, so load it from your own server", zaloAll>>20, entry.Name(), float64(info.Size())/(1<<20))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	tool := npmTool(in.Tool, ZaloCLI, "zmp")
	command := append(tool[:len(tool):len(tool)], "deploy", "-p", "-e", "-o", "www", "-m", in.Notes)
	res := &ToolResult{Command: command, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	if strings.TrimSpace(in.Secret) == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_ZALO_TOKEN to the access token of the Mini App")
	}
	// The tool writes the token into the project, so it works on a copy.
	work, err := os.MkdirTemp("", "blazium-zalo-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	if err := os.CopyFS(filepath.Join(work, "www"), os.DirFS(dir)); err != nil {
		return nil, err
	}
	config := filepath.Join(work, "www", "app-config.json")
	if err := os.Rename(config, filepath.Join(work, "app-config.json")); err != nil {
		return nil, err
	}
	out, err := in.upload(ctx, job{command: append(tool[:len(tool):len(tool)], "login", "--app-id", in.App, "--token", in.Secret), dir: work})
	if err != nil {
		return nil, err
	}
	if !strings.Contains(out, "Login Success") { // The tool ends with 0 when Zalo refuses.
		return nil, fmt.Errorf("not_ready: Zalo did not accept the token: %s", strings.TrimSpace(out))
	}
	if out, err = in.upload(ctx, job{command: command, dir: work}); err != nil {
		return nil, err
	}
	if !strings.Contains(out, "Deploy Done") {
		return nil, fmt.Errorf("Zalo did not confirm the upload: %s", strings.TrimSpace(out))
	}
	res.Answer = strings.TrimSpace(out)
	return res, nil
}

func readJSON(path string, into any) error {
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), into)
	}
	if err != nil {
		return fmt.Errorf("validation: %s cannot be read as JSON", path)
	}
	return nil
}
