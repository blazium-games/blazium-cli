package acp

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	acpsdk "github.com/coder/acp-go-sdk"
)

// ProxyConfig configures the transparent Blazium ACP middleware proxy (`blazium-cli acp proxy`).
type ProxyConfig struct {
	WorkspaceRoot  string
	BlaziumCLIBin  string
	MCPEndpoint    string // optional live JustAMCP HTTP endpoint (e.g. http://127.0.0.1:6506/mcp)
	MCPToken       string
	Policy         PermissionPolicy
	ReadOnly       bool
	NoEval         bool
	AllowQuit      bool
	Manifest       Manifest
	InjectCodeMode bool
}

// ProxyAgent sits transparently between an upstream ACP Client (IDE / Editor) and a
// downstream ACP Agent (Claude, Codex, OpenCode, Gemini, etc.).
// It injects Blazium MCP servers, Blazium modes/slash commands, and workspace security guardrails.
type ProxyAgent struct {
	Cfg      ProxyConfig
	Upstream *acpsdk.AgentSideConnection

	downstream *acpsdk.ClientSideConnection

	mu           sync.RWMutex
	sessionModes map[acpsdk.SessionId]string
	sessionCwd   map[acpsdk.SessionId]string
}

// NewProxyAgent constructs a ProxyAgent bound to a downstream ACP Agent connection.
func NewProxyAgent(cfg ProxyConfig) *ProxyAgent {
	if cfg.BlaziumCLIBin == "" {
		if exe, err := os.Executable(); err == nil {
			cfg.BlaziumCLIBin = exe
		} else {
			cfg.BlaziumCLIBin = "blazium-cli"
		}
	}
	if cfg.Policy == "" {
		cfg.Policy = PolicyAutoSafe
	}
	if len(cfg.Manifest.Modes) == 0 && len(cfg.Manifest.Commands) == 0 {
		cfg.Manifest = LoadManifest("", cfg.WorkspaceRoot)
	}
	return &ProxyAgent{
		Cfg:          cfg,
		sessionModes: make(map[acpsdk.SessionId]string),
		sessionCwd:   make(map[acpsdk.SessionId]string),
	}
}

// SetDownstream attaches the downstream ClientSideConnection.
func (p *ProxyAgent) SetDownstream(conn *acpsdk.ClientSideConnection) {
	p.downstream = conn
}

// SetUpstream attaches the upstream AgentSideConnection.
func (p *ProxyAgent) SetUpstream(conn *acpsdk.AgentSideConnection) {
	p.Upstream = conn
}

// RunProxyProcess spawns the downstream agent command with sanitized env and bridges
// upstreamIn/upstreamOut to the downstream agent via ACP SDK connections.
func RunProxyProcess(ctx context.Context, cfg ProxyConfig, agentCmd string, agentArgs []string, upstreamIn io.Reader, upstreamOut io.Writer) error {
	if strings.TrimSpace(agentCmd) == "" {
		return fmt.Errorf("validation: acp proxy requires a downstream agent command after '--'")
	}
	cmd := exec.CommandContext(ctx, agentCmd, agentArgs...)
	cmd.Env = FilterEnv(os.Environ(), nil)
	cmd.Stderr = os.Stderr
	if cfg.WorkspaceRoot != "" {
		cmd.Dir = cfg.WorkspaceRoot
	}

	childIn, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("create agent stdin pipe: %w", err)
	}
	childOut, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("create agent stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start downstream ACP agent %q: %w", agentCmd, err)
	}
	defer func() {
		_ = childIn.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	proxy := NewProxyAgent(cfg)
	downConn := acpsdk.NewClientSideConnection(proxy, childIn, childOut)
	upConn := acpsdk.NewAgentSideConnection(proxy, upstreamOut, upstreamIn)
	proxy.SetDownstream(downConn)
	proxy.SetUpstream(upConn)

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-upConn.Done():
		return nil
	case <-downConn.Done():
		return nil
	}
}

// --- acpsdk.Agent implementation (IDE -> Proxy -> Downstream Agent) ---

func (p *ProxyAgent) Initialize(ctx context.Context, params acpsdk.InitializeRequest) (acpsdk.InitializeResponse, error) {
	return p.downstream.Initialize(ctx, params)
}

func (p *ProxyAgent) Authenticate(ctx context.Context, params acpsdk.AuthenticateRequest) (acpsdk.AuthenticateResponse, error) {
	return p.downstream.Authenticate(ctx, params)
}

func (p *ProxyAgent) Logout(ctx context.Context, params acpsdk.LogoutRequest) (acpsdk.LogoutResponse, error) {
	return p.downstream.Logout(ctx, params)
}

func (p *ProxyAgent) NewSession(ctx context.Context, params acpsdk.NewSessionRequest) (acpsdk.NewSessionResponse, error) {
	params.McpServers = p.injectMCPServers(params.McpServers)

	resp, err := p.downstream.NewSession(ctx, params)
	if err != nil {
		return resp, err
	}

	cwd := params.Cwd
	if cwd == "" {
		cwd = p.Cfg.WorkspaceRoot
	}
	p.mu.Lock()
	p.sessionCwd[resp.SessionId] = cwd
	if p.Cfg.ReadOnly {
		p.sessionModes[resp.SessionId] = "readonly"
	} else if resp.Modes != nil && resp.Modes.CurrentModeId != "" {
		p.sessionModes[resp.SessionId] = string(resp.Modes.CurrentModeId)
	} else {
		p.sessionModes[resp.SessionId] = "code"
	}
	curMode := p.sessionModes[resp.SessionId]
	p.mu.Unlock()

	if resp.Modes == nil {
		resp.Modes = p.Cfg.Manifest.ToACPSessionModes(curMode)
	}

	// Emit Blazium slash commands asynchronously to upstream IDE if connected.
	if p.Upstream != nil && len(p.Cfg.Manifest.Commands) > 0 {
		go func(sid acpsdk.SessionId) {
			cmds := p.Cfg.Manifest.ToACPAvailableCommands()
			_ = p.Upstream.SessionUpdate(context.Background(), acpsdk.SessionNotification{
				SessionId: sid,
				Update: acpsdk.SessionUpdate{
					AvailableCommandsUpdate: &acpsdk.SessionAvailableCommandsUpdate{
						AvailableCommands: cmds,
					},
				},
			})
		}(resp.SessionId)
	}

	return resp, nil
}

func (p *ProxyAgent) injectMCPServers(existing []acpsdk.McpServer) []acpsdk.McpServer {
	hasName := func(name string) bool {
		for _, srv := range existing {
			if srv.Stdio != nil && strings.EqualFold(srv.Stdio.Name, name) {
				return true
			}
			if srv.Http != nil && strings.EqualFold(srv.Http.Name, name) {
				return true
			}
		}
		return false
	}

	out := append([]acpsdk.McpServer(nil), existing...)
	if p.Cfg.InjectCodeMode && !hasName("blazium") && !hasName("blazium-codemode") {
		args := []string{"mcp"}
		if p.Cfg.ReadOnly {
			args = append(args, "--read-only")
		}
		if p.Cfg.NoEval {
			args = append(args, "--no-eval")
		}
		if p.Cfg.AllowQuit {
			args = append(args, "--allow-quit")
		}
		if p.Cfg.MCPEndpoint != "" {
			args = append(args, "--url", p.Cfg.MCPEndpoint)
		}
		env := []acpsdk.EnvVariable{}
		if p.Cfg.MCPToken != "" {
			env = append(env, acpsdk.EnvVariable{Name: "BLAZIUM_MCP_TOKEN", Value: p.Cfg.MCPToken})
		}
		out = append(out, acpsdk.McpServer{
			Stdio: &acpsdk.McpServerStdio{
				Name:    "blazium",
				Command: p.Cfg.BlaziumCLIBin,
				Args:    args,
				Env:     env,
			},
		})
	}

	if p.Cfg.MCPEndpoint != "" && !hasName("justamcp-http") {
		headers := []acpsdk.HttpHeader{}
		if p.Cfg.MCPToken != "" {
			headers = append(headers, acpsdk.HttpHeader{
				Name:  "Authorization",
				Value: "Bearer " + p.Cfg.MCPToken,
			})
		}
		out = append(out, acpsdk.McpServer{
			Http: &acpsdk.McpServerHttpInline{
				Name:    "justamcp-http",
				Type:    "http",
				Url:     p.Cfg.MCPEndpoint,
				Headers: headers,
			},
		})
	}
	return out
}

func (p *ProxyAgent) Prompt(ctx context.Context, params acpsdk.PromptRequest) (acpsdk.PromptResponse, error) {
	// Expand leading manifest slash commands transparently.
	for i := range params.Prompt {
		if params.Prompt[i].Text != nil {
			if expanded, ok := p.Cfg.Manifest.ExpandSlashCommand(params.Prompt[i].Text.Text); ok {
				params.Prompt[i].Text.Text = expanded
			}
		}
	}
	return p.downstream.Prompt(ctx, params)
}

func (p *ProxyAgent) Cancel(ctx context.Context, params acpsdk.CancelNotification) error {
	return p.downstream.Cancel(ctx, params)
}

func (p *ProxyAgent) CloseSession(ctx context.Context, params acpsdk.CloseSessionRequest) (acpsdk.CloseSessionResponse, error) {
	p.mu.Lock()
	delete(p.sessionModes, params.SessionId)
	delete(p.sessionCwd, params.SessionId)
	p.mu.Unlock()
	return p.downstream.CloseSession(ctx, params)
}

func (p *ProxyAgent) DeleteSession(ctx context.Context, params acpsdk.DeleteSessionRequest) (acpsdk.DeleteSessionResponse, error) {
	return p.downstream.DeleteSession(ctx, params)
}

func (p *ProxyAgent) ListSessions(ctx context.Context, params acpsdk.ListSessionsRequest) (acpsdk.ListSessionsResponse, error) {
	return p.downstream.ListSessions(ctx, params)
}

func (p *ProxyAgent) ResumeSession(ctx context.Context, params acpsdk.ResumeSessionRequest) (acpsdk.ResumeSessionResponse, error) {
	return p.downstream.ResumeSession(ctx, params)
}

func (p *ProxyAgent) SetSessionConfigOption(ctx context.Context, params acpsdk.SetSessionConfigOptionRequest) (acpsdk.SetSessionConfigOptionResponse, error) {
	return p.downstream.SetSessionConfigOption(ctx, params)
}

func (p *ProxyAgent) SetSessionMode(ctx context.Context, params acpsdk.SetSessionModeRequest) (acpsdk.SetSessionModeResponse, error) {
	p.mu.Lock()
	p.sessionModes[params.SessionId] = string(params.ModeId)
	p.mu.Unlock()
	resp, err := p.downstream.SetSessionMode(ctx, params)
	if err != nil {
		// If downstream doesn't recognize a Blazium-injected mode (e.g. verify/readonly), accept locally.
		return acpsdk.SetSessionModeResponse{}, nil
	}
	return resp, nil
}

// --- acpsdk.Client implementation (Downstream Agent -> Proxy -> Upstream IDE) ---

func (p *ProxyAgent) isSessionReadOnly(sid acpsdk.SessionId) bool {
	if p.Cfg.ReadOnly || p.Cfg.Policy == PolicyReadOnly {
		return true
	}
	p.mu.RLock()
	mode := p.sessionModes[sid]
	p.mu.RUnlock()
	return p.Cfg.Manifest.IsReadOnlyMode(mode)
}

func (p *ProxyAgent) workspaceFor(sid acpsdk.SessionId) string {
	p.mu.RLock()
	cwd := p.sessionCwd[sid]
	p.mu.RUnlock()
	if cwd != "" {
		return cwd
	}
	return p.Cfg.WorkspaceRoot
}

func (p *ProxyAgent) SessionUpdate(ctx context.Context, params acpsdk.SessionNotification) error {
	if p.Upstream == nil {
		return nil
	}
	return p.Upstream.SessionUpdate(ctx, params)
}

func (p *ProxyAgent) ReadTextFile(ctx context.Context, params acpsdk.ReadTextFileRequest) (acpsdk.ReadTextFileResponse, error) {
	if root := p.workspaceFor(params.SessionId); root != "" {
		resolved, err := ResolveConfinedPath(root, params.Path)
		if err != nil {
			return acpsdk.ReadTextFileResponse{}, err
		}
		params.Path = resolved
	}
	return p.Upstream.ReadTextFile(ctx, params)
}

func (p *ProxyAgent) WriteTextFile(ctx context.Context, params acpsdk.WriteTextFileRequest) (acpsdk.WriteTextFileResponse, error) {
	if p.isSessionReadOnly(params.SessionId) {
		return acpsdk.WriteTextFileResponse{}, fmt.Errorf("denied: fs/write_text_file blocked while session is in read-only/verify mode")
	}
	if root := p.workspaceFor(params.SessionId); root != "" {
		resolved, err := ResolveConfinedPath(root, params.Path)
		if err != nil {
			return acpsdk.WriteTextFileResponse{}, err
		}
		params.Path = resolved
	}
	return p.Upstream.WriteTextFile(ctx, params)
}

func (p *ProxyAgent) RequestPermission(ctx context.Context, params acpsdk.RequestPermissionRequest) (acpsdk.RequestPermissionResponse, error) {
	if p.isSessionReadOnly(params.SessionId) && isMutatingToolCall(params.ToolCall) {
		return acpsdk.RequestPermissionResponse{
			Outcome: acpsdk.NewRequestPermissionOutcomeCancelled(),
		}, nil
	}
	return p.Upstream.RequestPermission(ctx, params)
}

func (p *ProxyAgent) CreateTerminal(ctx context.Context, params acpsdk.CreateTerminalRequest) (acpsdk.CreateTerminalResponse, error) {
	if p.isSessionReadOnly(params.SessionId) {
		return acpsdk.CreateTerminalResponse{}, fmt.Errorf("denied: terminal/create blocked while session is in read-only/verify mode")
	}
	// Strip dangerous env variables before forwarding to IDE.
	safeEnv := make([]acpsdk.EnvVariable, 0, len(params.Env))
	for _, ev := range params.Env {
		if !IsDangerousEnvKey(ev.Name) {
			safeEnv = append(safeEnv, ev)
		}
	}
	params.Env = safeEnv
	return p.Upstream.CreateTerminal(ctx, params)
}

func (p *ProxyAgent) KillTerminal(ctx context.Context, params acpsdk.KillTerminalRequest) (acpsdk.KillTerminalResponse, error) {
	return p.Upstream.KillTerminal(ctx, params)
}

func (p *ProxyAgent) TerminalOutput(ctx context.Context, params acpsdk.TerminalOutputRequest) (acpsdk.TerminalOutputResponse, error) {
	return p.Upstream.TerminalOutput(ctx, params)
}

func (p *ProxyAgent) ReleaseTerminal(ctx context.Context, params acpsdk.ReleaseTerminalRequest) (acpsdk.ReleaseTerminalResponse, error) {
	return p.Upstream.ReleaseTerminal(ctx, params)
}

func (p *ProxyAgent) WaitForTerminalExit(ctx context.Context, params acpsdk.WaitForTerminalExitRequest) (acpsdk.WaitForTerminalExitResponse, error) {
	return p.Upstream.WaitForTerminalExit(ctx, params)
}

func (p *ProxyAgent) CreateElicitation(ctx context.Context, params acpsdk.CreateElicitationRequest) (acpsdk.CreateElicitationResponse, error) {
	return p.Upstream.CreateElicitation(ctx, params)
}

func (p *ProxyAgent) CompleteElicitation(ctx context.Context, params acpsdk.CompleteElicitationNotification) error {
	return p.Upstream.CompleteElicitation(ctx, params)
}

func isMutatingToolCall(tc acpsdk.ToolCallUpdate) bool {
	if kind, ok := tc.Kind.Value(); ok {
		switch kind {
		case acpsdk.ToolKindRead, acpsdk.ToolKindSearch, acpsdk.ToolKindThink, acpsdk.ToolKindFetch:
			return false
		default:
			return true
		}
	}
	if title, ok := tc.Title.Value(); ok {
		tl := strings.ToLower(title)
		if strings.Contains(tl, "read") || strings.Contains(tl, "search") || strings.Contains(tl, "inspect") {
			return false
		}
	}
	return true
}
