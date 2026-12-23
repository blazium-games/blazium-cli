package skill

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestOpenCodeExistingJSONProfile(t *testing.T) {
	for _, id := range []string{"opencode", "opencode-v1"} {
		for _, scope := range []string{"global", "project"} {
			t.Run(id+"_"+scope, func(t *testing.T) {
				opts := InstallOptions{Scope: scope, HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
				profile, _ := FindAgent(id)
				defaultPath := profile.ResolveMCPConfigPath(scope, opts.ProjectDir, opts.HomeDir)
				path := strings.TrimSuffix(defaultPath, "c")
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(`{"theme":"custom"}`), 0600); err != nil {
					t.Fatal(err)
				}
				out, err := SetupMCP(id, "stdio", "", opts)
				if err != nil {
					t.Fatal(err)
				}
				if out["config_path"] != path || !HasJSONEntry(path, profile.MCPRootKey, "blazium") {
					t.Fatalf("original %s bypassed, setup returned %v", path, out["config_path"])
				}
				if _, err := RemoveMCP(id, opts); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if err != nil || !strings.Contains(string(data), "custom") || HasJSONEntry(path, profile.MCPRootKey, "blazium") {
					t.Fatalf("removal: %v %s", err, data)
				}
				if _, err := os.Stat(defaultPath); !os.IsNotExist(err) {
					t.Fatalf("unexpected second config %q", defaultPath)
				}
			})
		}
	}
}

func TestZedAgentSettings(t *testing.T) {
	for _, scope := range []string{"project", "global"} {
		t.Run(scope, func(t *testing.T) {
			root := t.TempDir()
			home := filepath.Join(root, "user")
			appData := filepath.Join(root, "roaming")
			t.Setenv("APPDATA", appData)
			t.Setenv("USERPROFILE", home)
			t.Setenv("HOME", home)
			opts := InstallOptions{Scope: scope, ProjectDir: t.TempDir(), BlaziumCLIBin: filepath.Join(root, "CLI Tools", "blazium-cli")}
			profile, _ := FindAgent("zed")
			path := profile.ResolveMCPConfigPath(scope, opts.ProjectDir, "")
			if scope == "global" && runtime.GOOS == "windows" && path != filepath.Join(appData, "Zed", "settings.json") {
				t.Fatal(path)
			}
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			original := "{\n// keep my settings\n" + `"agent_servers":{"personal":{"type":"custom","command":"mine"}}` + ",\n}\n"
			if err := os.WriteFile(path, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := SetupMCP("zed", "stdio", "", opts); err != nil {
				t.Fatal(err)
			}
			for _, preset := range []string{"claude", "gemini"} {
				out, err := SetupACP("zed", preset, opts)
				if err != nil || out["config_path"] != path {
					t.Fatalf("expected shared %s, got %v (error %v)", path, out["config_path"], err)
				}
			}
			raw, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(raw), "keep my settings") || !HasJSONEntry(path, "context_servers", "blazium") || !HasJSONEntry(path, "agent_servers", "personal") {
				t.Fatalf("lost personal or MCP settings: %s (%v)", raw, err)
			}
			var cfg map[string]map[string]struct {
				Type, Command string
				Args          []string
			}
			if err := json.Unmarshal([]byte(StripJSONCComments(string(raw))), &cfg); err != nil {
				t.Fatal(err)
			}
			for id, want := range map[string][]string{"claude": {"acp", "proxy", "--", "claude-agent-acp"}, "gemini": {"acp", "proxy", "--", "gemini", "--acp"}} {
				got := cfg["agent_servers"]["blazium-"+id]
				if got.Type != "custom" || got.Command != opts.BlaziumCLIBin || !reflect.DeepEqual(got.Args, want) {
					t.Errorf("%s preset: %+v", id, got)
				}
			}
			if scope == "global" {
				opts.HomeDir = t.TempDir()
				staged, err := SetupACP("zed", "gemini", opts)
				if err != nil || staged["config_path"] != profile.ResolveMCPConfigPath(scope, opts.ProjectDir, opts.HomeDir) {
					t.Fatal(staged, err)
				}
			}
		})
	}
}

func TestOpenCodeV1ExistingJSONCAndJSON(t *testing.T) {
	opts := InstallOptions{Scope: "project", HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
	plain := filepath.Join(opts.ProjectDir, "opencode.json")
	commented := plain + "c"
	original := []byte(`{"theme":"custom"}`)
	if err := os.WriteFile(plain, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(commented, []byte(`{"mcp":{"blazium":{"type":"remote","url":"https://old.example"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := RemoveMCP("opencode-v1", opts)
	if err != nil || result["removed"] != true || result["config_path"] != commented {
		t.Fatalf("legacy removal: %v %v", result, err)
	}
	if data, err := os.ReadFile(plain); err != nil || string(data) != string(original) {
		t.Fatal(err, string(data))
	}
}

func TestCommentedTOMLServer(t *testing.T) {
	for _, id := range []string{"grok", "codex"} {
		t.Run(id, func(t *testing.T) {
			opts := InstallOptions{Scope: "global", HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
			profile, _ := FindAgent(id)
			path := profile.ResolveMCPConfigPath(opts.Scope, opts.ProjectDir, opts.HomeDir)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			original := "# [mcp_servers.blazium] example\n[ mcp_servers . blazium ]   # editor\ncommand = \"old\"\n\n# Preserve next service\n[mcp_servers.\"personal#one\"]\ncommand = \"mine\"\n"
			if err := os.WriteFile(path, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			if !HasTOMLSection(path, "mcp_servers.blazium") {
				t.Error("existing server was missed")
			}
			if _, err := SetupMCP(id, "stdio", "", opts); err != nil {
				t.Fatal(err)
			}
			updated, err := os.ReadFile(path)
			if err != nil || strings.Contains(string(updated), `command = "old"`) || !strings.Contains(string(updated), "# editor") || !strings.Contains(string(updated), `command = "blazium-cli"`) {
				t.Fatalf("update: %s %v", updated, err)
			}
			if _, err := RemoveMCP(id, opts); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(after), "# Preserve next service") || !strings.Contains(string(after), `command = "mine"`) || HasTOMLSection(path, "mcp_servers.blazium") {
				t.Fatalf("removal: %s %v", after, err)
			}
		})
	}
}

func TestACPRespectsWorkspaceBoundary(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "other")
	opts := InstallOptions{Scope: "project", ProjectDir: filepath.Join(root, "project"), HomeDir: t.TempDir()}
	for _, dir := range []string{opts.ProjectDir, outside} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS == "windows" {
		// Junctions do not require the symlink privilege and Go 1.23+
		// distinguishes them from other symbolic links.
		junction := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", "project\\.zed", "other")
		junction.Dir = root
		if output, err := junction.CombinedOutput(); err != nil {
			t.Fatalf("junction: %s %v", output, err)
		}
	} else if err := os.Symlink(outside, filepath.Join(opts.ProjectDir, ".zed")); err != nil {
		t.Fatal(err)
	}
	if _, err := SetupACP("zed", "gemini", opts); err == nil {
		t.Fatal("setup followed a redirected settings directory")
	}
	if _, err := os.Stat(filepath.Join(outside, "settings.json")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
