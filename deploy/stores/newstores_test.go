package stores

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const testSecret = "example-secret-value"

// toolCall is what the fake tool saw at one start.
type toolCall struct {
	Args  []string
	Env   map[string]string
	Dir   string
	Stdin string
	Files map[string]string // The files in its folder, and those that an argument names.
}

// recordTool is the fake tool for the tests in this file. "answers" holds one text for each start, and "!" in front means refused.
func recordTool() {
	log := os.Getenv("FAKE_TOOL_LOG")
	call := toolCall{Args: os.Args[1:], Env: map[string]string{}, Files: map[string]string{}}
	for _, line := range os.Environ() {
		name, value, _ := strings.Cut(line, "=")
		call.Env[name] = value
	}
	call.Dir, _ = os.Getwd()
	list, _ := os.ReadDir(".")
	for _, entry := range list {
		raw, _ := os.ReadFile(entry.Name())
		call.Files[entry.Name()] = string(raw)
	}
	for _, arg := range os.Args[1:] {
		if raw, err := os.ReadFile(arg); err == nil {
			call.Files[arg] = string(raw)
		}
	}
	if os.Getenv("FAKE_TOOL_STDIN") != "" {
		raw, _ := io.ReadAll(os.Stdin)
		call.Stdin = string(raw)
	}
	var calls []toolCall
	raw, _ := os.ReadFile(log)
	_ = json.Unmarshal(raw, &calls)
	var answers []string
	_ = json.Unmarshal([]byte(os.Getenv("FAKE_TOOL_ANSWERS")), &answers)
	answer := ""
	if len(calls) < len(answers) {
		answer = answers[len(calls)]
	}
	raw, _ = json.Marshal(append(calls, call))
	_ = os.WriteFile(log, raw, 0o600)
	text, refused := strings.CutPrefix(answer, "!")
	_, _ = os.Stdout.WriteString(text + "\n")
	if refused {
		_, _ = os.Stdout.WriteString("said " + testSecret + "\n")
		os.Exit(1)
	}
	os.Exit(0)
}

func newTool(t *testing.T, answers ...string) (string, func() []toolCall) {
	t.Helper()
	tool, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "calls.json")
	raw, _ := json.Marshal(answers)
	t.Setenv("FAKE_TOOL_LOG", log)
	t.Setenv("FAKE_TOOL_ANSWERS", string(raw))
	return tool, func() []toolCall {
		var calls []toolCall
		raw, _ := os.ReadFile(log)
		_ = json.Unmarshal(raw, &calls)
		return calls
	}
}

func gameDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// shown fails when a result or an error holds the secret.
func shown(t *testing.T, res any, err error) string {
	t.Helper()
	raw, _ := json.Marshal(res)
	text := string(raw)
	if err != nil {
		text += err.Error()
	}
	if strings.Contains(text, testSecret) {
		t.Fatal("the secret is in the output: " + text)
	}
	return text
}

// toolCase is one store that works through a tool.
type toolCase struct {
	run     func(tool string, dry bool, secret string) (*ToolResult, error)
	answers []string // One for each start in a good upload.
	args    []string // Of the last start.
	refused []string // What the tool says when the platform refuses.
	missing string   // Text of the error without a secret. Empty: the tool has its own sign-in.
}

func (c toolCase) test(t *testing.T) []toolCall {
	t.Helper()
	tool, calls := newTool(t, c.answers...)
	res, err := c.run(tool, true, "")
	if err != nil || len(calls()) != 0 || !res.DryRun || shown(t, res, err) == "" {
		t.Fatal("dry run: ", res, err, len(calls()))
	}
	if c.missing != "" {
		if _, err := c.run(tool, false, ""); err == nil || !strings.HasPrefix(err.Error(), "validation:") || !strings.Contains(err.Error(), c.missing) || len(calls()) != 0 {
			t.Fatal("missing settings: ", err)
		}
	}
	res, err = c.run(tool, false, testSecret)
	shown(t, res, err)
	good := calls()
	if err != nil || len(good) != len(c.answers) {
		t.Fatal(err, len(good))
	}
	if last := good[len(good)-1].Args; !slices.Equal(last, c.args) {
		t.Fatalf("got  %q\nwant %q", last, c.args)
	}
	tool, _ = newTool(t, c.refused...)
	res, err = c.run(tool, false, testSecret)
	if shown(t, res, err); err == nil || res != nil {
		t.Fatal("a refusal counts as success")
	}
	return good
}

func TestBatchFile(t *testing.T) {
	dir := gameDir(t, map[string]string{"npx.cmd": "", "node.exe": "", "tool.cmd": ""})
	script := filepath.Join(dir, "node_modules", "npm", "bin", "npx-cli.js")
	_ = os.MkdirAll(filepath.Dir(script), 0o700)
	_ = os.WriteFile(script, nil, 0o600)
	program, args, err := batchFile(filepath.Join(dir, "npx.cmd"), []string{"a&b", "50% %PATH%"})
	if err != nil || program != filepath.Join(dir, "node.exe") || !slices.Equal(args, []string{script, "a&b", "50% %PATH%"}) {
		t.Fatal(program, args, err)
	}
	for _, bad := range []string{"a&calc", "%PATH%", "say \"x\"", "a\nb", "a|" + testSecret} {
		if _, _, err := batchFile(filepath.Join(dir, "tool.cmd"), []string{bad}); err == nil || !strings.HasPrefix(err.Error(), "validation:") || strings.Contains(err.Error(), testSecret) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	for _, good := range []string{"a & b", "50%", "--x=1", ""} {
		if _, _, err := batchFile(filepath.Join(dir, "tool.cmd"), []string{good}); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	if _, args, err := batchFile("/bin/tool", []string{"a&b"}); err != nil || args[0] != "a&b" {
		t.Fatal(err)
	}
}

func TestRunJobInAFolder(t *testing.T) {
	tool, calls := newTool(t, "fine")
	t.Setenv("FAKE_TOOL_STDIN", "1")
	dir := gameDir(t, map[string]string{"here": "yes"})
	out, err := runJob(context.Background(), io.Discard, job{command: []string{tool, "x"}, dir: dir, stdin: "one\ntwo\n"})
	if err != nil || strings.TrimSpace(out) != "fine" || calls()[0].Stdin != "one\ntwo\n" || calls()[0].Files["here"] != "yes" {
		t.Fatal(out, err, calls())
	}
	if runtime.GOOS == "windows" {
		// A real .cmd file gets a harmless value unchanged.
		cmd := filepath.Join(dir, "echo.cmd")
		_ = os.WriteFile(cmd, []byte("@echo got %1\r\n"), 0o600)
		if out, err := run(context.Background(), io.Discard, nil, nil, []string{cmd, "a & b"}); err != nil || !strings.Contains(out, `got "a & b"`) {
			t.Fatal(out, err)
		}
	}
}

var _ = http.MethodGet
var _ = time.Second
