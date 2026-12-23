package skill

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestCodexStdioEditorEnvironment(t *testing.T) {
	t.Setenv("BLAZIUM_MCP_TOKEN", "test-value-not-for-config")
	t.Setenv("BLAZIUM_MCP_URL", "http://127.0.0.1:49731/mcp")
	for _, scope := range []string{"project", "global"} {
		t.Run(scope, func(t *testing.T) {
			opts := InstallOptions{Scope: scope, HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
			write := func(id, transport, address string) []byte {
				t.Helper()
				r, err := SetupMCP(id, transport, address, opts)
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(r["config_path"].(string))
				if err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{"BLAZIUM_MCP_TOKEN", "BLAZIUM_MCP_URL"} {
					if strings.Contains(string(data), os.Getenv(name)) {
						t.Fatalf("%s value was persisted", name)
					}
				}
				return data
			}
			local := write("codex", "stdio", "")
			if bytes.Count(local, []byte(`env_vars = ["BLAZIUM_MCP_URL", "BLAZIUM_MCP_TOKEN"]`)) != 1 || bytes.Contains(local, []byte("bearer_token_env_var")) {
				t.Error("expected only the editor variable names for Codex stdio")
			}
			if !bytes.Equal(local, write("codex", "stdio", "")) {
				t.Error("second setup changed the configuration")
			}
			if bytes.Contains(write("codex", "stdio", GamesDeveloperMCPEndpoint), []byte("BLAZIUM_MCP_")) {
				t.Error("editor variables on a Games profile")
			}
			direct := write("codex", "http", "")
			if bytes.Contains(direct, []byte("env_vars")) || !bytes.Contains(direct, []byte(`bearer_token_env_var = "BLAZIUM_MCP_TOKEN"`)) {
				t.Error("wrong direct configuration")
			}
			external := write("codex", "http", "https://example.org/mcp")
			if bytes.Contains(external, []byte("BLAZIUM_MCP_")) {
				t.Error("editor variables on custom HTTP address")
			}
			if !bytes.Equal(local, write("codex", "stdio", "")) {
				t.Error("switching back to stdio changed the entry")
			}
			if _, err := RemoveMCP("codex", opts); err != nil {
				t.Fatal(err)
			}
		})
	}
	opts := InstallOptions{Scope: "global", HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
	r, err := SetupMCP("grok", "stdio", "", opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(r["config_path"].(string))
	if err != nil || bytes.Contains(b, []byte("env_vars")) {
		t.Fatal("applied the Codex setting to Grok")
	}
}
