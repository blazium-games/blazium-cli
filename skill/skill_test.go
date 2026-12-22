package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllTargetsRegistered(t *testing.T) {
	agents := AllAgents()
	ids := []string{"claude", "cursor", "codex", "copilot", "vscode", "devin", "cline", "roo", "opencode", "opencode-v1", "gemini", "amp", "zed", "grok", "antigravity", "hermes", "goose", "kiro", "openclaw"}
	if len(agents) != len(ids) {
		t.Fatalf("expected %d client profiles, got %d", len(ids), len(agents))
	}
	for _, id := range ids {
		if _, ok := FindAgent(id); !ok {
			t.Fatalf("expected agent %q to be registered", id)
		}
	}
	packs := DefaultPacks()
	if len(packs) != 3 {
		t.Fatalf("expected 3 default AI packs, got %d", len(packs))
	}
}

func TestConditionalMarkdownRendering(t *testing.T) {
	src := strings.Join([]string{
		"# Header",
		"<!-- blazium:if mcp -->",
		"USE_MCP",
		"<!-- blazium:endif -->",
		"<!-- blazium:if cli -->",
		"USE_CLI",
		"<!-- blazium:endif -->",
		"<!-- blazium:if mcp,direct -->",
		"SHARED_BLOCK",
		"<!-- blazium:endif -->",
	}, "\n")

	mcpOut := RenderConditionalMarkdown(src, "mcp")
	if !strings.Contains(mcpOut, "USE_MCP") || !strings.Contains(mcpOut, "SHARED_BLOCK") || strings.Contains(mcpOut, "USE_CLI") {
		t.Fatalf("unexpected mcp render:\n%s", mcpOut)
	}
	if strings.Contains(mcpOut, "blazium:if") {
		t.Fatalf("marker comments should be stripped")
	}

	cliOut := RenderConditionalMarkdown(src, "cli")
	if !strings.Contains(cliOut, "USE_CLI") || strings.Contains(cliOut, "USE_MCP") || strings.Contains(cliOut, "SHARED_BLOCK") {
		t.Fatalf("unexpected cli render:\n%s", cliOut)
	}
}

func TestAtomicInstallDriftOutdatedAndRemove(t *testing.T) {
	proj := t.TempDir()
	home := t.TempDir()
	opts := InstallOptions{
		Scope:      "project",
		Interface:  "mcp",
		ProjectDir: proj,
		HomeDir:    home,
	}

	// Initially not installed.
	list, err := ListAgents(opts)
	if err != nil {
		t.Fatalf("ListAgents failed: %v", err)
	}
	if list[0].Status != "not_installed" {
		t.Fatalf("expected not_installed, got %s", list[0].Status)
	}

	// Install for claude.
	installed, err := InstallAgent("claude", opts)
	if err != nil || len(installed) != 1 || installed[0].Status != "installed" {
		t.Fatalf("InstallAgent failed: err=%v res=%+v", err, installed)
	}

	// Verify status == installed.
	list, _ = ListAgents(opts)
	var claudeStatus AgentStatus
	for _, a := range list {
		if a.ID == "claude" {
			claudeStatus = a
		}
	}
	if claudeStatus.Status != "installed" {
		t.Fatalf("expected installed after install, got %+v", claudeStatus)
	}

	// Switching desired interface to "cli" should report "outdated".
	cliOpts := opts
	cliOpts.Interface = "cli"
	list, _ = ListAgents(cliOpts)
	for _, a := range list {
		if a.ID == "claude" && a.Status != "outdated" {
			t.Fatalf("expected outdated when interface changed, got %+v", a)
		}
	}

	// Mutating installed SKILL.md on disk should report "drifted" via SHA-256 check!
	skillFile := filepath.Join(claudeStatus.SkillDir, "SKILL.md")
	if err := os.WriteFile(skillFile, []byte("locally modified"), 0o644); err != nil {
		t.Fatalf("modify skill file: %v", err)
	}
	list, _ = ListAgents(opts)
	for _, a := range list {
		if a.ID == "claude" {
			if a.Status != "drifted" || len(a.DriftedFiles) != 1 {
				t.Fatalf("expected drifted with 1 file, got %+v", a)
			}
		}
	}

	// Remove cleans up.
	rm, err := RemoveAgent("claude", opts)
	if err != nil || len(rm) != 1 || rm[0]["removed"] != true {
		t.Fatalf("RemoveAgent failed: err=%v res=%+v", err, rm)
	}
}

func TestSurgicalCommentPreservingJSONCAndTOML(t *testing.T) {
	proj := t.TempDir()
	home := t.TempDir()
	opts := InstallOptions{
		Scope:         "project",
		ProjectDir:    proj,
		HomeDir:       home,
		BlaziumCLIBin: "blazium-cli",
	}

	// 1. JSONC comment-preserving edit for Zed (.zed/settings.json).
	zedPath := filepath.Join(proj, ".zed", "settings.json")
	if err := os.MkdirAll(filepath.Dir(zedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	origZed := `{
  // User theme preference - MUST be preserved!
  "theme": "One Dark",
  "context_servers": {
    // Existing custom server
    "other": { "command": "other-mcp" }
  }
}
`
	if err := os.WriteFile(zedPath, []byte(origZed), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SetupMCP("zed", "stdio", "", opts); err != nil {
		t.Fatalf("SetupMCP zed failed: %v", err)
	}
	afterZed, _ := os.ReadFile(zedPath)
	if !strings.Contains(string(afterZed), "// User theme preference - MUST be preserved!") ||
		!strings.Contains(string(afterZed), "// Existing custom server") ||
		!HasJSONEntry(zedPath, "context_servers", "blazium") {
		t.Fatalf("JSONC comments or blazium entry lost:\n%s", string(afterZed))
	}
	if _, err := RemoveMCP("zed", opts); err != nil {
		t.Fatalf("RemoveMCP zed failed: %v", err)
	}
	if HasJSONEntry(zedPath, "context_servers", "blazium") {
		t.Fatalf("expected blazium entry removed from zed config")
	}

	// 2. TOML comment-preserving edit for Codex (.codex/config.toml).
	codexPath := filepath.Join(proj, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(codexPath), 0o755); err != nil {
		t.Fatal(err)
	}
	origToml := "# Top-level user comment\nmodel = \"gpt-5\"\n\n[mcp_servers.existing]\ncommand = \"foo\"\n"
	if err := os.WriteFile(codexPath, []byte(origToml), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SetupMCP("codex", "stdio", "", opts); err != nil {
		t.Fatalf("SetupMCP codex failed: %v", err)
	}
	afterToml, _ := os.ReadFile(codexPath)
	if !strings.Contains(string(afterToml), "# Top-level user comment") ||
		!strings.Contains(string(afterToml), "[mcp_servers.blazium]") ||
		!strings.Contains(string(afterToml), "[mcp_servers.existing]") {
		t.Fatalf("TOML surgical edit failed:\n%s", string(afterToml))
	}
	if _, err := RemoveMCP("codex", opts); err != nil {
		t.Fatalf("RemoveMCP codex failed: %v", err)
	}
	if HasTOMLSection(codexPath, "mcp_servers.blazium") {
		t.Fatalf("expected codex blazium section removed")
	}

	// 3. ACP IDE setup for Zed.
	acpRes, err := SetupACP("zed", "claude", opts)
	if err != nil || acpRes["ok"] != true {
		t.Fatalf("SetupACP zed failed: err=%v res=%+v", err, acpRes)
	}
	if !HasJSONEntry(zedPath, "agent_servers", "blazium-claude") {
		t.Fatalf("expected agent_servers.blazium-claude in zed settings")
	}
}
