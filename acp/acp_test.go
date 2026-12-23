package acp

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"
)

func TestSecurityConfinementAndEnvFiltering(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()

	// Normal file inside workspace succeeds.
	okPath, err := ResolveConfinedPath(ws, "scripts/player.gd")
	if err != nil {
		t.Fatalf("expected valid path inside workspace: %v", err)
	}
	if !strings.HasPrefix(strings.ToLower(okPath), strings.ToLower(ws)) {
		t.Fatalf("resolved path %q outside %q", okPath, ws)
	}

	// Traversal escape fails.
	if _, err := ResolveConfinedPath(ws, filepath.Join("..", "escape.txt")); err == nil {
		t.Fatalf("expected traversal escape error")
	}

	// Absolute outside path fails.
	if _, err := ResolveConfinedPath(ws, filepath.Join(outside, "secret.txt")); err == nil {
		t.Fatalf("expected absolute outside path error")
	}

	// High-risk path classification.
	if !IsHighRiskPath(ws, filepath.Join(ws, ".mcp.json")) {
		t.Fatalf("expected .mcp.json to be high-risk")
	}
	if !IsHighRiskPath(ws, filepath.Join(ws, ".git", "hooks", "pre-commit")) {
		t.Fatalf("expected .git/hooks/* to be high-risk")
	}
	if IsHighRiskPath(ws, filepath.Join(ws, "scripts", "player.gd")) {
		t.Fatalf("scripts/player.gd should not be high-risk")
	}

	// Dangerous env filtering.
	filtered := FilterEnv([]string{
		"PATH=/usr/bin",
		"LD_PRELOAD=/tmp/evil.so",
		"DYLD_INSERT_LIBRARIES=/tmp/evil.dylib",
		"NODE_OPTIONS=--require /tmp/evil.js",
		"PYTHONPATH=/tmp/evil",
		"SAFE_VAR=1",
	}, map[string]string{
		"LD_LIBRARY_PATH": "/tmp/evil",
		"BLAZIUM_TEST":    "ok",
	})
	joined := strings.Join(filtered, "\n")
	for _, bad := range []string{"LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "NODE_OPTIONS", "PYTHONPATH", "LD_LIBRARY_PATH"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("expected dangerous env %q stripped, got:\n%s", bad, joined)
		}
	}
	if !strings.Contains(joined, "SAFE_VAR=1") || !strings.Contains(joined, "BLAZIUM_TEST=ok") {
		t.Fatalf("expected safe env preserved, got:\n%s", joined)
	}
}

// mockDownstreamAgent implements acpsdk.Agent for in-memory ACP SDK integration tests.
type mockDownstreamAgent struct {
	mu               sync.Mutex
	conn             *acpsdk.AgentSideConnection
	receivedMCPNames []string
	receivedPrompts  []string
	writeTarget      string
	runTerminal      bool
}

func (m *mockDownstreamAgent) Initialize(ctx context.Context, params acpsdk.InitializeRequest) (acpsdk.InitializeResponse, error) {
	return acpsdk.InitializeResponse{ProtocolVersion: acpsdk.ProtocolVersionNumber}, nil
}
func (m *mockDownstreamAgent) Authenticate(ctx context.Context, params acpsdk.AuthenticateRequest) (acpsdk.AuthenticateResponse, error) {
	return acpsdk.AuthenticateResponse{}, nil
}
func (m *mockDownstreamAgent) Logout(ctx context.Context, params acpsdk.LogoutRequest) (acpsdk.LogoutResponse, error) {
	return acpsdk.LogoutResponse{}, nil
}
func (m *mockDownstreamAgent) Cancel(ctx context.Context, params acpsdk.CancelNotification) error {
	return nil
}
func (m *mockDownstreamAgent) CloseSession(ctx context.Context, params acpsdk.CloseSessionRequest) (acpsdk.CloseSessionResponse, error) {
	return acpsdk.CloseSessionResponse{}, nil
}
func (m *mockDownstreamAgent) DeleteSession(ctx context.Context, params acpsdk.DeleteSessionRequest) (acpsdk.DeleteSessionResponse, error) {
	return acpsdk.DeleteSessionResponse{}, nil
}
func (m *mockDownstreamAgent) ListSessions(ctx context.Context, params acpsdk.ListSessionsRequest) (acpsdk.ListSessionsResponse, error) {
	return acpsdk.ListSessionsResponse{}, nil
}
func (m *mockDownstreamAgent) ResumeSession(ctx context.Context, params acpsdk.ResumeSessionRequest) (acpsdk.ResumeSessionResponse, error) {
	return acpsdk.ResumeSessionResponse{}, nil
}
func (m *mockDownstreamAgent) SetSessionConfigOption(ctx context.Context, params acpsdk.SetSessionConfigOptionRequest) (acpsdk.SetSessionConfigOptionResponse, error) {
	return acpsdk.SetSessionConfigOptionResponse{}, nil
}
func (m *mockDownstreamAgent) SetSessionMode(ctx context.Context, params acpsdk.SetSessionModeRequest) (acpsdk.SetSessionModeResponse, error) {
	return acpsdk.SetSessionModeResponse{}, nil
}

func (m *mockDownstreamAgent) NewSession(ctx context.Context, params acpsdk.NewSessionRequest) (acpsdk.NewSessionResponse, error) {
	m.mu.Lock()
	for _, srv := range params.McpServers {
		if srv.Stdio != nil {
			m.receivedMCPNames = append(m.receivedMCPNames, "stdio:"+srv.Stdio.Name)
		}
		if srv.Http != nil {
			m.receivedMCPNames = append(m.receivedMCPNames, "http:"+srv.Http.Name)
		}
	}
	m.mu.Unlock()
	return acpsdk.NewSessionResponse{SessionId: "sess-mock-1"}, nil
}

func (m *mockDownstreamAgent) Prompt(ctx context.Context, params acpsdk.PromptRequest) (acpsdk.PromptResponse, error) {
	txt := ""
	if len(params.Prompt) > 0 && params.Prompt[0].Text != nil {
		txt = params.Prompt[0].Text.Text
	}
	m.mu.Lock()
	m.receivedPrompts = append(m.receivedPrompts, txt)
	target := m.writeTarget
	runTerm := m.runTerminal
	m.mu.Unlock()

	if m.conn != nil {
		_ = m.conn.SessionUpdate(ctx, acpsdk.SessionNotification{
			SessionId: params.SessionId,
			Update:    acpsdk.UpdateAgentMessageText("ack:" + txt),
		})
		if target != "" {
			if _, err := m.conn.WriteTextFile(ctx, acpsdk.WriteTextFileRequest{
				SessionId: params.SessionId,
				Path:      target,
				Content:   "hello blazium",
			}); err != nil {
				return acpsdk.PromptResponse{}, err
			}
		}
		if runTerm {
			cmdName := "echo"
			cmdArgs := []string{"blazium-term-ok"}
			if runtime.GOOS == "windows" {
				cmdName = "cmd"
				cmdArgs = []string{"/c", "echo blazium-term-ok"}
			}
			tr, err := m.conn.CreateTerminal(ctx, acpsdk.CreateTerminalRequest{
				SessionId: params.SessionId,
				Command:   cmdName,
				Args:      cmdArgs,
			})
			if err != nil {
				return acpsdk.PromptResponse{}, err
			}
			_, _ = m.conn.WaitForTerminalExit(ctx, acpsdk.WaitForTerminalExitRequest{
				SessionId:  params.SessionId,
				TerminalId: tr.TerminalId,
			})
			out, err := m.conn.TerminalOutput(ctx, acpsdk.TerminalOutputRequest{
				SessionId:  params.SessionId,
				TerminalId: tr.TerminalId,
			})
			if err != nil {
				return acpsdk.PromptResponse{}, err
			}
			_ = m.conn.SessionUpdate(ctx, acpsdk.SessionNotification{
				SessionId: params.SessionId,
				Update:    acpsdk.UpdateAgentMessageText(" term=" + strings.TrimSpace(out.Output)),
			})
			_, _ = m.conn.ReleaseTerminal(ctx, acpsdk.ReleaseTerminalRequest{
				SessionId:  params.SessionId,
				TerminalId: tr.TerminalId,
			})
		}
	}
	return acpsdk.PromptResponse{StopReason: acpsdk.StopReasonEndTurn}, nil
}

func TestHeadlessClientAndAutoworkLoop(t *testing.T) {
	ws := t.TempDir()
	c2aR, c2aW := io.Pipe()
	a2cR, a2cW := io.Pipe()
	defer c2aR.Close()
	defer c2aW.Close()
	defer a2cR.Close()
	defer a2cW.Close()

	agent := &mockDownstreamAgent{
		writeTarget: filepath.Join(ws, "out.txt"),
		runTerminal: true,
	}
	agentConn := acpsdk.NewAgentSideConnection(agent, a2cW, c2aR)
	agent.conn = agentConn

	client := NewHeadlessClient(RunnerConfig{
		WorkspaceRoot:  ws,
		MCPEndpoint:    "http://127.0.0.1:6506/mcp",
		Policy:         PolicyAutoAll,
		InjectCodeMode: true,
	})
	clientConn := acpsdk.NewClientSideConnection(client, c2aW, a2cR)

	attempts := 0
	res, err := RunSession(context.Background(), client, clientConn, "/start", 3, func(ctx context.Context, iter int) (bool, string) {
		attempts++
		if attempts == 1 {
			return false, "test failure: missing shader uniform"
		}
		return true, "ok"
	})
	if err != nil {
		t.Fatalf("RunSession failed: %v", err)
	}
	if res.Iterations != 2 || !res.Verified {
		t.Fatalf("expected 2 autowork iterations & verified=true, got %+v", res)
	}
	if !strings.Contains(res.Transcript, "blazium-term-ok") {
		t.Fatalf("expected terminal output in transcript, got %q", res.Transcript)
	}
	data, err := os.ReadFile(filepath.Join(ws, "out.txt"))
	if err != nil || string(data) != "hello blazium" {
		t.Fatalf("expected written file content, err=%v data=%q", err, string(data))
	}
	if len(agent.receivedMCPNames) != 2 {
		t.Fatalf("expected both stdio:blazium and http:justamcp-http injected, got %#v", agent.receivedMCPNames)
	}
	// Verify /start slash command expanded on iteration 1.
	if !strings.Contains(agent.receivedPrompts[0], "editor_state") {
		t.Fatalf("expected /start slash command expansion, got %q", agent.receivedPrompts[0])
	}
}

func TestProxyInjectsMCPAndBlocksReadOnlyWrites(t *testing.T) {
	ws := t.TempDir()

	// Pipe 1: Upstream IDE <-> Proxy
	u2pR, u2pW := io.Pipe()
	p2uR, p2uW := io.Pipe()
	// Pipe 2: Proxy <-> Downstream Agent
	p2dR, p2dW := io.Pipe()
	d2pR, d2pW := io.Pipe()
	defer u2pR.Close()
	defer u2pW.Close()
	defer p2uR.Close()
	defer p2uW.Close()
	defer p2dR.Close()
	defer p2dW.Close()
	defer d2pR.Close()
	defer d2pW.Close()

	downAgent := &mockDownstreamAgent{
		writeTarget: filepath.Join(ws, "should_fail.txt"),
	}
	downAgentConn := acpsdk.NewAgentSideConnection(downAgent, d2pW, p2dR)
	downAgent.conn = downAgentConn

	proxy := NewProxyAgent(ProxyConfig{
		WorkspaceRoot:  ws,
		MCPEndpoint:    "http://127.0.0.1:6506/mcp",
		Policy:         PolicyAutoSafe,
		InjectCodeMode: true,
	})
	downClientConn := acpsdk.NewClientSideConnection(proxy, p2dW, d2pR)
	upAgentConn := acpsdk.NewAgentSideConnection(proxy, p2uW, u2pR)
	proxy.SetDownstream(downClientConn)
	proxy.SetUpstream(upAgentConn)

	ideClient := NewHeadlessClient(RunnerConfig{WorkspaceRoot: ws, Policy: PolicyAutoAll})
	ideConn := acpsdk.NewClientSideConnection(ideClient, u2pW, p2uR)

	ctx := context.Background()
	if _, err := ideConn.Initialize(ctx, acpsdk.InitializeRequest{ProtocolVersion: acpsdk.ProtocolVersionNumber}); err != nil {
		t.Fatalf("proxy initialize failed: %v", err)
	}
	sess, err := ideConn.NewSession(ctx, acpsdk.NewSessionRequest{Cwd: ws})
	if err != nil {
		t.Fatalf("proxy session/new failed: %v", err)
	}
	if sess.Modes == nil || len(sess.Modes.AvailableModes) < 5 {
		t.Fatalf("expected Blazium modes injected, got %+v", sess.Modes)
	}
	if len(downAgent.receivedMCPNames) != 2 {
		t.Fatalf("expected proxy to inject Blazium MCP servers, got %#v", downAgent.receivedMCPNames)
	}

	// Switch session to verify (read-only) mode; downstream fs/write_text_file MUST be denied by proxy!
	if _, err := ideConn.SetSessionMode(ctx, acpsdk.SetSessionModeRequest{
		SessionId: sess.SessionId,
		ModeId:    "verify",
	}); err != nil {
		t.Fatalf("set verify mode failed: %v", err)
	}
	if _, err := ideConn.Prompt(ctx, acpsdk.PromptRequest{
		SessionId: sess.SessionId,
		Prompt:    []acpsdk.ContentBlock{acpsdk.TextBlock("try write")},
	}); err == nil || !strings.Contains(err.Error(), "denied:") {
		t.Fatalf("expected proxy to deny fs/write_text_file in verify mode, got %v", err)
	}
}

func TestPresetHelpAndValidationUseCatalog(t *testing.T) {
	cmd := newRunCommand("run", Options{})
	_, _, err := ResolvePreset("unknown", "", nil)
	if err == nil {
		t.Fatal("expected unknown preset error")
	}
	help := cmd.Flags().Lookup("preset").Usage
	for _, p := range BuiltinPresets() {
		if !strings.Contains(help, p.Name) || !strings.Contains(err.Error(), p.Name) {
			t.Errorf("missing %s from help or validation", p.Name)
		}
	}
}
