package acp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
)

// AgentPreset defines a known ACP agent CLI launch template.
type AgentPreset struct {
	Name        string   `json:"name"`
	Command     string   `json:"command"`
	Args        []string `json:"args"`
	Description string   `json:"description"`
}

// BuiltinPresets returns the supported ACP agent launch presets.
func BuiltinPresets() []AgentPreset {
	return []AgentPreset{
		{Name: "claude", Command: "claude-agent-acp", Args: nil, Description: "Claude Code ACP adapter"},
		{Name: "codex", Command: "codex-acp", Args: nil, Description: "Codex ACP adapter"},
		{Name: "opencode", Command: "opencode", Args: []string{"acp"}, Description: "OpenCode native ACP server"},
		{Name: "gemini", Command: "gemini", Args: []string{"--acp"}, Description: "Gemini CLI ACP mode"},
		{Name: "antigravity", Command: "agy", Args: []string{"acp"}, Description: "Antigravity ACP mode"},
		{Name: "grok", Command: "grok", Args: []string{"agent", "stdio"}, Description: "Grok ACP mode"},
		{Name: "copilot", Command: "copilot", Args: []string{"--acp", "--stdio"}, Description: "Copilot CLI ACP mode"},
		{Name: "kiro", Command: "kiro-cli", Args: []string{"acp"}, Description: "Kiro ACP mode"},
		{Name: "hermes", Command: "hermes", Args: []string{"acp"}, Description: "Hermes ACP mode"},
		{Name: "custom", Command: "", Args: nil, Description: "Custom ACP executable via --command / --args"},
	}
}

func presetNames() string {
	var names []string
	for _, p := range BuiltinPresets() {
		names = append(names, p.Name)
	}
	return strings.Join(names, ", ")
}

// ResolvePreset returns the command and args for a preset name, with optional custom override.
func ResolvePreset(presetName, customCmd string, customArgs []string) (string, []string, error) {
	if strings.TrimSpace(customCmd) != "" {
		return customCmd, customArgs, nil
	}
	for _, p := range BuiltinPresets() {
		if strings.EqualFold(p.Name, strings.TrimSpace(presetName)) {
			if p.Command == "" {
				return "", nil, fmt.Errorf("validation: preset %q requires --command <binary>", presetName)
			}
			args := append([]string(nil), p.Args...)
			args = append(args, customArgs...)
			return p.Command, args, nil
		}
	}
	return "", nil, fmt.Errorf("validation: unknown agent preset %q (use %s)", presetName, presetNames())
}

// RunnerConfig configures the headless ACP client (`blazium-cli acp run` / `blazium-cli agent`).
type RunnerConfig struct {
	WorkspaceRoot  string
	BlaziumCLIBin  string
	MCPEndpoint    string
	MCPToken       string
	Policy         PermissionPolicy
	Mode           string
	ReadOnly       bool
	NoEval         bool
	AllowQuit      bool
	InjectCodeMode bool
	Manifest       Manifest
	OutputWriter   io.Writer // streams assistant text chunks in real time (nil -> discard)
	DefaultByteCap int64
}

type managedTerminal struct {
	id        acpsdk.TerminalId
	cmd       *exec.Cmd
	buf       *bytes.Buffer
	mu        sync.Mutex
	limit     int64
	truncated bool
	done      chan struct{}
	exitCode  *int64
	signalStr *string
}

// HeadlessClient implements acpsdk.Client with hardened symlink-safe fs/*,
// direct execve env-filtered terminal/*, structured permission policy, and
// real-time session update collection.
type HeadlessClient struct {
	Cfg RunnerConfig

	mu          sync.Mutex
	terminals   map[acpsdk.TerminalId]*managedTerminal
	termSeq     atomic.Int64
	transcript  strings.Builder
	toolEvents  []map[string]any
	permissions []map[string]any
}

// NewHeadlessClient creates a hardened headless ACP client rooted at cfg.WorkspaceRoot.
func NewHeadlessClient(cfg RunnerConfig) *HeadlessClient {
	if cfg.Policy == "" {
		if cfg.ReadOnly {
			cfg.Policy = PolicyReadOnly
		} else {
			cfg.Policy = PolicyAutoSafe
		}
	}
	if cfg.DefaultByteCap <= 0 {
		cfg.DefaultByteCap = 256 * 1024
	}
	if cfg.BlaziumCLIBin == "" {
		if exe, err := os.Executable(); err == nil {
			cfg.BlaziumCLIBin = exe
		} else {
			cfg.BlaziumCLIBin = "blazium-cli"
		}
	}
	if len(cfg.Manifest.Modes) == 0 && len(cfg.Manifest.Commands) == 0 {
		cfg.Manifest = LoadManifest("", cfg.WorkspaceRoot)
	}
	return &HeadlessClient{
		Cfg:       cfg,
		terminals: make(map[acpsdk.TerminalId]*managedTerminal),
	}
}

// Transcript returns the accumulated assistant output text for the run.
func (c *HeadlessClient) Transcript() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.transcript.String()
}

// ResetTranscript clears accumulated assistant text between autowork turns.
func (c *HeadlessClient) ResetTranscript() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.transcript.Reset()
}

// Summary returns structured telemetry about tool calls and permission decisions.
func (c *HeadlessClient) Summary() map[string]any {
	c.mu.Lock()
	defer c.mu.Unlock()
	return map[string]any{
		"transcript":  c.transcript.String(),
		"tool_events": c.toolEvents,
		"permissions": c.permissions,
	}
}

// BuildSessionMCPServers constructs the injected MCP server list for NewSessionRequest.
func (c *HeadlessClient) BuildSessionMCPServers() []acpsdk.McpServer {
	var servers []acpsdk.McpServer
	if c.Cfg.InjectCodeMode {
		args := []string{"mcp"}
		if c.Cfg.ReadOnly || c.Cfg.Policy == PolicyReadOnly {
			args = append(args, "--read-only")
		}
		if c.Cfg.NoEval {
			args = append(args, "--no-eval")
		}
		if c.Cfg.AllowQuit {
			args = append(args, "--allow-quit")
		}
		if c.Cfg.MCPEndpoint != "" {
			args = append(args, "--url", c.Cfg.MCPEndpoint)
		}
		env := []acpsdk.EnvVariable{}
		if c.Cfg.MCPToken != "" {
			env = append(env, acpsdk.EnvVariable{Name: "BLAZIUM_MCP_TOKEN", Value: c.Cfg.MCPToken})
		}
		servers = append(servers, acpsdk.McpServer{
			Stdio: &acpsdk.McpServerStdio{
				Name:    "blazium",
				Command: c.Cfg.BlaziumCLIBin,
				Args:    args,
				Env:     env,
			},
		})
	}
	if c.Cfg.MCPEndpoint != "" {
		headers := []acpsdk.HttpHeader{}
		if c.Cfg.MCPToken != "" {
			headers = append(headers, acpsdk.HttpHeader{
				Name:  "Authorization",
				Value: "Bearer " + c.Cfg.MCPToken,
			})
		}
		servers = append(servers, acpsdk.McpServer{
			Http: &acpsdk.McpServerHttpInline{
				Name:    "justamcp-http",
				Type:    "http",
				Url:     c.Cfg.MCPEndpoint,
				Headers: headers,
			},
		})
	}
	return servers
}

// --- acpsdk.Client methods ---

func (c *HeadlessClient) SessionUpdate(ctx context.Context, params acpsdk.SessionNotification) error {
	upd := params.Update
	if upd.AgentMessageChunk != nil && upd.AgentMessageChunk.Content.Text != nil {
		txt := upd.AgentMessageChunk.Content.Text.Text
		c.mu.Lock()
		c.transcript.WriteString(txt)
		c.mu.Unlock()
		if c.Cfg.OutputWriter != nil {
			_, _ = io.WriteString(c.Cfg.OutputWriter, txt)
		}
	}
	if upd.ToolCall != nil {
		c.mu.Lock()
		c.toolEvents = append(c.toolEvents, map[string]any{
			"id":     string(upd.ToolCall.ToolCallId),
			"title":  upd.ToolCall.Title,
			"status": string(upd.ToolCall.Status),
		})
		c.mu.Unlock()
	}
	return nil
}

func (c *HeadlessClient) ReadTextFile(ctx context.Context, params acpsdk.ReadTextFileRequest) (acpsdk.ReadTextFileResponse, error) {
	resolved, err := ResolveConfinedPath(c.Cfg.WorkspaceRoot, params.Path)
	if err != nil {
		return acpsdk.ReadTextFileResponse{}, err
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return acpsdk.ReadTextFileResponse{}, err
	}
	content := string(data)
	if params.Line != nil || params.Limit != nil {
		lines := strings.Split(content, "\n")
		start := 0
		if params.Line != nil && *params.Line > 1 {
			start = int(*params.Line - 1)
		}
		if start > len(lines) {
			start = len(lines)
		}
		end := len(lines)
		if params.Limit != nil && *params.Limit > 0 && start+int(*params.Limit) < end {
			end = start + int(*params.Limit)
		}
		content = strings.Join(lines[start:end], "\n")
	}
	return acpsdk.ReadTextFileResponse{Content: content}, nil
}

func (c *HeadlessClient) WriteTextFile(ctx context.Context, params acpsdk.WriteTextFileRequest) (acpsdk.WriteTextFileResponse, error) {
	if c.Cfg.ReadOnly || c.Cfg.Policy == PolicyReadOnly || c.Cfg.Policy == PolicyDenyAll {
		return acpsdk.WriteTextFileResponse{}, fmt.Errorf("denied: fs/write_text_file blocked by policy %q", c.Cfg.Policy)
	}
	resolved, err := ResolveConfinedPath(c.Cfg.WorkspaceRoot, params.Path)
	if err != nil {
		return acpsdk.WriteTextFileResponse{}, err
	}
	if c.Cfg.Policy == PolicyAutoSafe && IsHighRiskPath(c.Cfg.WorkspaceRoot, resolved) {
		return acpsdk.WriteTextFileResponse{}, fmt.Errorf("denied: high-risk path %q blocked under auto-safe policy", params.Path)
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
		return acpsdk.WriteTextFileResponse{}, err
	}
	if err := os.WriteFile(resolved, []byte(params.Content), 0o644); err != nil {
		return acpsdk.WriteTextFileResponse{}, err
	}
	return acpsdk.WriteTextFileResponse{}, nil
}

func (c *HeadlessClient) RequestPermission(ctx context.Context, params acpsdk.RequestPermissionRequest) (acpsdk.RequestPermissionResponse, error) {
	decision := "cancelled"
	allow := false
	switch c.Cfg.Policy {
	case PolicyAutoAll:
		allow = true
	case PolicyDenyAll:
		allow = false
	case PolicyReadOnly:
		allow = !isMutatingToolCall(params.ToolCall)
	case PolicyAutoSafe:
		allow = !isMutatingToolCall(params.ToolCall) || !isHighRiskToolCall(c.Cfg.WorkspaceRoot, params.ToolCall)
	}

	var outcome acpsdk.RequestPermissionOutcome
	if allow {
		if optID, ok := pickPermissionOption(params.Options, true); ok {
			decision = "allow:" + string(optID)
			outcome = acpsdk.NewRequestPermissionOutcomeSelected(optID)
		} else {
			outcome = acpsdk.NewRequestPermissionOutcomeCancelled()
		}
	} else {
		if optID, ok := pickPermissionOption(params.Options, false); ok {
			decision = "reject:" + string(optID)
			outcome = acpsdk.NewRequestPermissionOutcomeSelected(optID)
		} else {
			outcome = acpsdk.NewRequestPermissionOutcomeCancelled()
		}
	}

	title, _ := params.ToolCall.Title.Value()
	c.mu.Lock()
	c.permissions = append(c.permissions, map[string]any{
		"tool_call_id": string(params.ToolCall.ToolCallId),
		"title":        title,
		"decision":     decision,
	})
	c.mu.Unlock()

	return acpsdk.RequestPermissionResponse{Outcome: outcome}, nil
}

func pickPermissionOption(options []acpsdk.PermissionOption, wantAllow bool) (acpsdk.PermissionOptionId, bool) {
	for _, opt := range options {
		if wantAllow && (opt.Kind == acpsdk.PermissionOptionKindAllowOnce || opt.Kind == acpsdk.PermissionOptionKindAllowAlways) {
			return opt.OptionId, true
		}
		if !wantAllow && (opt.Kind == acpsdk.PermissionOptionKindRejectOnce || opt.Kind == acpsdk.PermissionOptionKindRejectAlways) {
			return opt.OptionId, true
		}
	}
	return "", false
}

func isHighRiskToolCall(workspaceRoot string, tc acpsdk.ToolCallUpdate) bool {
	if kind, ok := tc.Kind.Value(); ok && (kind == acpsdk.ToolKindExecute || kind == acpsdk.ToolKindDelete) {
		return true
	}
	if locs, ok := tc.Locations.Value(); ok {
		for _, loc := range locs {
			if resolved, err := ResolveConfinedPath(workspaceRoot, loc.Path); err != nil || IsHighRiskPath(workspaceRoot, resolved) {
				return true
			}
		}
	}
	return false
}

func (c *HeadlessClient) CreateTerminal(ctx context.Context, params acpsdk.CreateTerminalRequest) (acpsdk.CreateTerminalResponse, error) {
	if c.Cfg.ReadOnly || c.Cfg.Policy == PolicyReadOnly || c.Cfg.Policy == PolicyDenyAll {
		return acpsdk.CreateTerminalResponse{}, fmt.Errorf("denied: terminal/create blocked by policy %q", c.Cfg.Policy)
	}
	if strings.TrimSpace(params.Command) == "" {
		return acpsdk.CreateTerminalResponse{}, fmt.Errorf("validation: terminal command must not be empty")
	}

	dir := c.Cfg.WorkspaceRoot
	if params.Cwd != nil && strings.TrimSpace(*params.Cwd) != "" {
		resolved, err := ResolveConfinedPath(c.Cfg.WorkspaceRoot, *params.Cwd)
		if err != nil {
			return acpsdk.CreateTerminalResponse{}, err
		}
		dir = resolved
	}

	overrides := make(map[string]string, len(params.Env))
	for _, ev := range params.Env {
		overrides[ev.Name] = ev.Value
	}

	// Direct execve-style invocation (no shell interpolation).
	cmd := exec.Command(params.Command, params.Args...)
	cmd.Dir = dir
	cmd.Env = FilterEnv(os.Environ(), overrides)

	limit := c.Cfg.DefaultByteCap
	if params.OutputByteLimit != nil && *params.OutputByteLimit > 0 {
		limit = *params.OutputByteLimit
	}

	tid := acpsdk.TerminalId(fmt.Sprintf("term_%d", c.termSeq.Add(1)))
	mt := &managedTerminal{
		id:    tid,
		cmd:   cmd,
		buf:   &bytes.Buffer{},
		limit: limit,
		done:  make(chan struct{}),
	}
	writer := &lockedBufferWriter{mt: mt}
	cmd.Stdout = writer
	cmd.Stderr = writer

	if err := cmd.Start(); err != nil {
		return acpsdk.CreateTerminalResponse{}, fmt.Errorf("start terminal command %q: %w", params.Command, err)
	}

	go func() {
		err := cmd.Wait()
		mt.mu.Lock()
		var code int64
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code = int64(exitErr.ExitCode())
			} else {
				code = 1
			}
		}
		mt.exitCode = &code
		mt.mu.Unlock()
		close(mt.done)
	}()

	c.mu.Lock()
	c.terminals[tid] = mt
	c.mu.Unlock()
	return acpsdk.CreateTerminalResponse{TerminalId: tid}, nil
}

type lockedBufferWriter struct {
	mt *managedTerminal
}

func (w *lockedBufferWriter) Write(p []byte) (int, error) {
	w.mt.mu.Lock()
	defer w.mt.mu.Unlock()
	w.mt.buf.Write(p)
	if w.mt.limit > 0 && int64(w.mt.buf.Len()) > w.mt.limit {
		trimmed, trunc := TruncateUTF8Tail(w.mt.buf.String(), w.mt.limit)
		w.mt.buf.Reset()
		w.mt.buf.WriteString(trimmed)
		if trunc {
			w.mt.truncated = true
		}
	}
	return len(p), nil
}

func (c *HeadlessClient) getTerminal(id acpsdk.TerminalId) (*managedTerminal, error) {
	c.mu.Lock()
	mt := c.terminals[id]
	c.mu.Unlock()
	if mt == nil {
		return nil, fmt.Errorf("validation: unknown terminal %q", id)
	}
	return mt, nil
}

func (c *HeadlessClient) TerminalOutput(ctx context.Context, params acpsdk.TerminalOutputRequest) (acpsdk.TerminalOutputResponse, error) {
	mt, err := c.getTerminal(params.TerminalId)
	if err != nil {
		return acpsdk.TerminalOutputResponse{}, err
	}
	mt.mu.Lock()
	defer mt.mu.Unlock()
	resp := acpsdk.TerminalOutputResponse{
		Output:    mt.buf.String(),
		Truncated: mt.truncated,
	}
	if mt.exitCode != nil {
		ec := *mt.exitCode
		resp.ExitStatus = &acpsdk.TerminalExitStatus{
			ExitCode: &ec,
			Signal:   mt.signalStr,
		}
	}
	return resp, nil
}

func (c *HeadlessClient) WaitForTerminalExit(ctx context.Context, params acpsdk.WaitForTerminalExitRequest) (acpsdk.WaitForTerminalExitResponse, error) {
	mt, err := c.getTerminal(params.TerminalId)
	if err != nil {
		return acpsdk.WaitForTerminalExitResponse{}, err
	}
	select {
	case <-mt.done:
		mt.mu.Lock()
		defer mt.mu.Unlock()
		return acpsdk.WaitForTerminalExitResponse{
			ExitCode: mt.exitCode,
			Signal:   mt.signalStr,
		}, nil
	case <-ctx.Done():
		return acpsdk.WaitForTerminalExitResponse{}, ctx.Err()
	}
}

func (c *HeadlessClient) KillTerminal(ctx context.Context, params acpsdk.KillTerminalRequest) (acpsdk.KillTerminalResponse, error) {
	mt, err := c.getTerminal(params.TerminalId)
	if err != nil {
		return acpsdk.KillTerminalResponse{}, err
	}
	if mt.cmd.Process != nil {
		_ = mt.cmd.Process.Kill()
	}
	return acpsdk.KillTerminalResponse{}, nil
}

func (c *HeadlessClient) ReleaseTerminal(ctx context.Context, params acpsdk.ReleaseTerminalRequest) (acpsdk.ReleaseTerminalResponse, error) {
	c.mu.Lock()
	mt := c.terminals[params.TerminalId]
	delete(c.terminals, params.TerminalId)
	c.mu.Unlock()
	if mt != nil && mt.cmd.Process != nil {
		select {
		case <-mt.done:
		default:
			_ = mt.cmd.Process.Kill()
		}
	}
	return acpsdk.ReleaseTerminalResponse{}, nil
}

func (c *HeadlessClient) CreateElicitation(ctx context.Context, params acpsdk.CreateElicitationRequest) (acpsdk.CreateElicitationResponse, error) {
	return acpsdk.CreateElicitationResponse{
		Decline: &acpsdk.CreateElicitationDecline{},
	}, nil
}

func (c *HeadlessClient) CompleteElicitation(ctx context.Context, params acpsdk.CompleteElicitationNotification) error {
	return nil
}

// RunResult summarizes a single `acp run` or `--autowork` execution.
type RunResult struct {
	SessionID   string           `json:"session_id"`
	StopReason  string           `json:"stop_reason"`
	Iterations  int              `json:"iterations"`
	Verified    bool             `json:"verified"`
	Transcript  string           `json:"transcript"`
	ToolEvents  []map[string]any `json:"tool_events,omitempty"`
	Permissions []map[string]any `json:"permissions,omitempty"`
	DurationMS  int64            `json:"duration_ms"`
}

// AutoworkCheck runs a verification step between agent iterations; returning (true, output) ends the loop cleanly.
type AutoworkCheck func(ctx context.Context, iter int) (passed bool, output string)

// RunSession executes one prompt (or an --autowork verification/fix loop) over an established ClientSideConnection.
func RunSession(ctx context.Context, client *HeadlessClient, conn *acpsdk.ClientSideConnection, prompt string, maxIters int, check AutoworkCheck) (*RunResult, error) {
	start := time.Now()
	if maxIters <= 0 {
		maxIters = 1
	}

	_, err := conn.Initialize(ctx, acpsdk.InitializeRequest{
		ProtocolVersion: acpsdk.ProtocolVersionNumber,
		ClientCapabilities: acpsdk.ClientCapabilities{
			Fs: acpsdk.FileSystemCapabilities{
				ReadTextFile:  true,
				WriteTextFile: !client.Cfg.ReadOnly && client.Cfg.Policy != PolicyReadOnly,
			},
			Terminal: !client.Cfg.ReadOnly && client.Cfg.Policy != PolicyReadOnly,
		},
		ClientInfo: &acpsdk.Implementation{
			Name:    "blazium-cli-acp",
			Version: "1.0.0",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("acp initialize failed: %w", err)
	}

	absCwd, err := filepath.Abs(client.Cfg.WorkspaceRoot)
	if err != nil {
		absCwd = client.Cfg.WorkspaceRoot
	}
	sessResp, err := conn.NewSession(ctx, acpsdk.NewSessionRequest{
		Cwd:        absCwd,
		McpServers: client.BuildSessionMCPServers(),
	})
	if err != nil {
		return nil, fmt.Errorf("acp session/new failed: %w", err)
	}

	if client.Cfg.Mode != "" {
		_, _ = conn.SetSessionMode(ctx, acpsdk.SetSessionModeRequest{
			SessionId: sessResp.SessionId,
			ModeId:    acpsdk.SessionModeId(client.Cfg.Mode),
		})
	}

	currentPrompt := prompt
	if expanded, ok := client.Cfg.Manifest.ExpandSlashCommand(currentPrompt); ok {
		currentPrompt = expanded
	}

	var stopReason acpsdk.StopReason
	verified := check == nil
	iters := 0

	for i := 1; i <= maxIters; i++ {
		iters = i
		resp, err := conn.Prompt(ctx, acpsdk.PromptRequest{
			SessionId: sessResp.SessionId,
			Prompt:    []acpsdk.ContentBlock{acpsdk.TextBlock(currentPrompt)},
		})
		if err != nil {
			return nil, fmt.Errorf("acp session/prompt (iteration %d) failed: %w", i, err)
		}
		stopReason = resp.StopReason
		if check == nil {
			verified = true
			break
		}
		ok, checkOut := check(ctx, i)
		if ok {
			verified = true
			break
		}
		if i < maxIters {
			currentPrompt = fmt.Sprintf("Verification check failed on iteration %d:\n\n%s\n\nPlease diagnose and fix these failures.", i, checkOut)
		}
	}

	client.mu.Lock()
	res := &RunResult{
		SessionID:   string(sessResp.SessionId),
		StopReason:  string(stopReason),
		Iterations:  iters,
		Verified:    verified,
		Transcript:  client.transcript.String(),
		ToolEvents:  append([]map[string]any(nil), client.toolEvents...),
		Permissions: append([]map[string]any(nil), client.permissions...),
		DurationMS:  time.Since(start).Milliseconds(),
	}
	client.mu.Unlock()
	return res, nil
}
