package skill

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These clients start local servers with a filtered environment (or share their
// file with one that does), so the entry has to name the editor variables.
func TestStdioEditorEnvironmentReferences(t *testing.T) {
	t.Setenv("BLAZIUM_MCP_TOKEN", "test-value-not-for-config")
	want := map[string]string{
		"gemini": "${BLAZIUM_MCP_TOKEN}", "openclaw": "${BLAZIUM_MCP_TOKEN:-}", "hermes": "${BLAZIUM_MCP_TOKEN}",
		"roo": "${env:BLAZIUM_MCP_TOKEN}", "copilot": "${BLAZIUM_MCP_TOKEN:-}",
		"claude": "${BLAZIUM_MCP_TOKEN:-}",
	}
	for _, agent := range AllAgents() {
		for _, scope := range []string{"project", "global"} {
			opts := InstallOptions{Scope: scope, HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
			if agent.ID == "codex" || agent.ResolveMCPConfigPath(scope, opts.ProjectDir, opts.HomeDir) == "" {
				continue
			}
			t.Run(agent.ID+"_"+scope, func(t *testing.T) {
				setup := func(transport, address string) string {
					t.Helper()
					r, err := SetupMCP(agent.ID, transport, address, opts)
					if err != nil {
						t.Fatal(err)
					}
					data, err := os.ReadFile(r["config_path"].(string))
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(string(data), "test-value-not-for-config") {
						t.Fatal("token value was written")
					}
					return string(data)
				}
				ref := want[agent.ID]
				if agent.ID == "claude" && scope == "global" {
					ref = ""
				}
				local := setup("stdio", "")
				if ref == "" && strings.Contains(local, "BLAZIUM_MCP_") {
					t.Fatalf("unexpected reference in %s", local)
				}
				for _, name := range []string{"BLAZIUM_MCP_TOKEN", "BLAZIUM_MCP_URL"} {
					if want := strings.ReplaceAll(ref, "BLAZIUM_MCP_TOKEN", name); !strings.Contains(local, want) {
						t.Fatalf("want reference %q in %s", want, local)
					}
				}
				if local != setup("stdio", "") {
					t.Fatal("second setup changed the file")
				}
				if strings.Contains(setup("stdio", GamesDeveloperMCPEndpoint)+setup("http", GamesDeveloperMCPEndpoint), "BLAZIUM_MCP_") {
					t.Fatal("editor variables on a hosted profile")
				}
			})
		}
	}
}

func TestSharedProjectEntryIsTheSameForBothClients(t *testing.T) {
	opts := InstallOptions{Scope: "project", HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
	var seen []string
	for _, id := range []string{"claude", "copilot"} {
		if _, err := SetupMCP(id, "stdio", "", opts); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(filepath.Join(opts.ProjectDir, ".mcp.json"))
		seen = append(seen, string(data))
	}
	if seen[0] != seen[1] {
		t.Fatalf("setup order changes the shared entry:\n%s\n%s", seen[0], seen[1])
	}
}

func TestRemoveFindsRetiredSkillFolders(t *testing.T) {
	for id, old := range map[string]string{"kiro": ".agents", "devin": ".devin"} {
		opts := InstallOptions{Scope: "global", HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
		current, _ := FindAgent(id)
		if _, err := InstallAgent(id, opts); err != nil {
			t.Fatal(err)
		}
		from := filepath.Dir(current.ResolveSkillDir("global", opts.ProjectDir, opts.HomeDir))
		to := filepath.Join(opts.HomeDir, old, "skills")
		if from == to {
			t.Fatalf("%s still installs into the retired folder", id)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
		r, err := RemoveAgent(id, opts)
		if err != nil || r[0]["removed"] != true {
			t.Fatalf("%s: %v %v", id, r, err)
		}
		if left, _ := os.ReadDir(to); len(left) != 0 {
			t.Fatalf("%s left %d folders behind", id, len(left))
		}
	}
}

func TestRemoveKeepsAnUnmanagedRetiredFolder(t *testing.T) {
	opts := InstallOptions{Scope: "global", HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
	if _, err := InstallAgent("kiro", opts); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(opts.HomeDir, ".agents", "skills", "blazium", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(own), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := RemoveAgent("kiro", opts)
	if err != nil || r[0]["removed"] != true {
		t.Fatalf("%v %v", r, err)
	}
	if _, err := os.Stat(own); err != nil {
		t.Fatal(err)
	}
}
