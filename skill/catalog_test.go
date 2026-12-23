package skill

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestPublishedPackCatalogs(t *testing.T) {
	if os.Getenv("BLAZIUM_LIVE_CATALOGS") != "1" {
		t.Skip("release-only network check")
	}
	client := http.Client{Timeout: 20 * time.Second}
	for _, pack := range DefaultPacks() {
		t.Run(pack.ID, func(t *testing.T) {
			r, err := client.Get(pack.ManifestURL)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			if r.StatusCode != http.StatusOK {
				t.Fatal(r.Status)
			}
			var manifest struct {
				Latest   string
				Versions map[string]struct {
					Hosts map[string]struct {
						File, SHA256 string
						Size         int
					}
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&manifest); err != nil {
				t.Fatal(err)
			}
			for _, host := range []string{"claude", "cursor", "codex"} {
				artifact := manifest.Versions[manifest.Latest].Hosts[host]
				if artifact.File == "" || artifact.Size <= 0 || len(artifact.SHA256) != 64 {
					t.Fatalf("%s: no complete %s archive", pack.ManifestURL, host)
				}
				// A valid manifest may still point at an unpublished archive.
				// Check the versioned object without downloading or installing it.
				archive, err := packArchiveURL(pack.ManifestURL, manifest.Latest, artifact.File)
				if err != nil {
					t.Fatal(err)
				}
				head, err := client.Head(archive)
				if err != nil {
					t.Fatal(err)
				}
				head.Body.Close()
				if head.StatusCode != http.StatusOK || head.ContentLength != int64(artifact.Size) {
					t.Fatalf("%s: %s, got %d bytes, expected %d", archive, head.Status, head.ContentLength, artifact.Size)
				}
				t.Logf("%s: %d bytes", archive, head.ContentLength)
			}
			t.Log(pack.ManifestURL, manifest.Latest)
		})
	}
}

func packArchiveURL(catalog, version, file string) (string, error) {
	base, err := url.Parse(catalog)
	if err != nil {
		return "", err
	}
	for _, part := range []string{version, file} {
		if part == "" || part == "." || part == ".." || path.Base(part) != part || strings.ContainsAny(part, "\\%?#") {
			return "", fmt.Errorf("invalid archive path component %q", part)
		}
	}
	return base.JoinPath("..", version, file).String(), nil
}

func TestPackArchiveURL(t *testing.T) {
	got, err := packArchiveURL("https://cdn.example.org/packs/index.json", "1.2.3", "pack.zip")
	if err != nil || got != "https://cdn.example.org/packs/1.2.3/pack.zip" {
		t.Fatal(got, err)
	}
	for _, invalid := range []string{"", "..", "/other", "../elsewhere", "%2f", "file?param", "pack\\part"} {
		if _, err := packArchiveURL(EngineSkillsManifestURL, invalid, "pack.zip"); err == nil {
			t.Fatal(invalid)
		}
		if _, err := packArchiveURL(EngineSkillsManifestURL, "1.2.3", invalid); err == nil {
			t.Fatal(invalid)
		}
	}
}

func TestConfigLifecycle(t *testing.T) {
	for _, agent := range AllAgents() {
		for _, scope := range []string{"project", "global"} {
			t.Run(agent.ID+"/"+scope, func(t *testing.T) {
				opts := InstallOptions{ProjectDir: t.TempDir(), HomeDir: t.TempDir(), Scope: scope}
				path := agent.ResolveMCPConfigPath(scope, opts.ProjectDir, opts.HomeDir)
				if path == "" {
					if _, err := SetupMCP(agent.ID, "stdio", "", opts); err == nil {
						t.Fatal("unsupported scope silently accepted")
					}
					return
				}
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				raw := "{\"unrelated\":{\"model\":\"user-choice\"}}"
				switch agent.MCPFormat {
				case FormatTOML:
					raw = "# note\n[other]\nmodel = \"user-choice\"\n"
				case FormatYAML:
					raw = "# note\nother:\n  model: user-choice\n"
				case FormatJSONC:
					raw = "{\n// note\n\"unrelated\":{\"model\":\"user-choice\"},\n}"
				}
				if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
					t.Fatal(err)
				}
				for _, transport := range []string{"http", "stdio", "http"} {
					if _, err := SetupMCP(agent.ID, transport, GamesDeveloperMCPEndpoint, opts); err != nil {
						t.Fatal(err)
					}
					if !isMCPConfigured(agent, path) {
						t.Fatal("entry not detected")
					}
					data, err := os.ReadFile(path)
					if err != nil {
						t.Fatal(err)
					}
					want := GamesDeveloperMCPEndpoint
					if transport == "stdio" {
						want = "blazium-cli"
					}
					text := string(data)
					if !strings.Contains(text, want) || !strings.Contains(text, "user-choice") || strings.Contains(text, "BLAZIUM_MCP_TOKEN") {
						t.Fatalf("%s config invalid: %s", transport, text)
					}
					if agent.MCPFormat == FormatJSON && !json.Valid(data) {
						t.Fatalf("strict JSON invalid: %s", text)
					}
				}
				if _, err := RemoveMCP(agent.ID, opts); err != nil {
					t.Fatal(err)
				}
				if isMCPConfigured(agent, path) {
					t.Fatal("server lingered after removal")
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(data), "user-choice") || strings.Contains(raw, "note") && !strings.Contains(string(data), "note") {
					t.Fatalf("unrelated config changed: %s", data)
				}
				if _, err := RemoveMCP(agent.ID, opts); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestNativeTransportShapes(t *testing.T) {
	for id, expect := range map[string]string{
		"claude": "/type", "copilot": "/type", "vscode": "/type", "cline": "/transport/type", "roo": "/type", "opencode": "/type", "opencode-v1": "/type", "openclaw": "/transport", "gemini": "/httpUrl", "antigravity": "/serverUrl", "amp": "/url", "zed": "/url", "devin": "/url", "cursor": "/url", "kiro": "/url",
	} {
		t.Run(id, func(t *testing.T) {
			profile, _ := FindAgent(id)
			opts := InstallOptions{Scope: "global", ProjectDir: t.TempDir(), HomeDir: t.TempDir()}
			if profile.GlobalMCPFile == "" {
				opts.Scope = "project"
			}
			path := profile.ResolveMCPConfigPath(opts.Scope, opts.ProjectDir, opts.HomeDir)
			if _, err := SetupMCP(id, "http", GamesDeveloperMCPEndpoint, opts); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			object := map[string]any{}
			if err := json.Unmarshal(data, &object); err != nil {
				t.Fatal(err)
			}
			var val any = object
			for _, key := range strings.Split(configRoot(profile.MCPRootKey)[1:]+"/blazium"+expect, "/") {
				parent, ok := val.(map[string]any)
				if !ok {
					t.Fatalf("missing %s in %s", key, data)
				}
				val = parent[key]
			}
			want := GamesDeveloperMCPEndpoint
			switch id {
			case "claude", "copilot", "vscode":
				want = "http"
			case "cline":
				want = "streamableHttp"
			case "roo", "openclaw":
				want = "streamable-http"
			case "opencode", "opencode-v1":
				want = "remote"
			}
			if val != want {
				t.Fatalf("got %v, want %s", val, want)
			}
		})
	}
	for _, id := range []string{"hermes", "goose"} {
		p, _ := FindAgent(id)
		opts := InstallOptions{Scope: "global", HomeDir: t.TempDir(), ProjectDir: t.TempDir()}
		result, err := SetupMCP(id, "http", GamesDeveloperMCPEndpoint, opts)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(result["config_path"].(string))
		var values map[string]map[string]map[string]any
		if err := yaml.Unmarshal(raw, &values); err != nil {
			t.Fatal(err)
		}
		server := values[p.MCPRootKey]["blazium"]
		if id == "goose" && (server["type"] != "streamable_http" || server["uri"] != GamesDeveloperMCPEndpoint) || id == "hermes" && server["url"] != GamesDeveloperMCPEndpoint {
			t.Fatalf("%s: %s", id, raw)
		}
	}
}

func TestConfigSafety(t *testing.T) {
	opts := InstallOptions{Scope: "project", ProjectDir: t.TempDir(), HomeDir: t.TempDir()}
	invalid := []byte("{\"mcp\": {\"servers\": [1]}}")
	path := filepath.Join(opts.ProjectDir, "opencode.json")
	if err := os.WriteFile(path, invalid, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := SetupMCP("opencode", "http", "", opts); err == nil {
		t.Fatal("discarded existing non-map config")
	}
	if data, _ := os.ReadFile(path); string(data) != string(invalid) {
		t.Fatal("changed invalid profile")
	}
	for _, id := range []string{"codex", "grok"} {
		if _, err := SetupMCP(id, "http", "https://user:token@example.com", opts); err == nil {
			t.Fatal("accepted credential URL")
		}
		result, err := SetupMCP(id, "http", "", opts)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(result["config_path"].(string))
		if !strings.Contains(string(data), "[mcp_servers.blazium]") || id == "codex" && !strings.Contains(string(data), "bearer_token_env_var") {
			t.Fatalf("incorrect TOML: %s", data)
		}
	}
}

func TestAgentPresets(t *testing.T) {
	if c, _ := acpPresetCommand("claude"); c != "claude-agent-acp" {
		t.Fatal(c)
	}
	if c, args := acpPresetCommand("gemini"); c != "gemini" || len(args) != 1 || args[0] != "--acp" {
		t.Fatal(c, args)
	}
	for _, ag := range AllAgents() {
		if ag.SupportsACP {
			c, args := acpPresetCommand(ag.DefaultACPPreset)
			if c == ag.DefaultACPPreset && len(args) == 0 {
				t.Fatalf("missing preset for %s", ag.ID)
			}
		}
	}
}

func TestSharedSkillsAndDirectChildren(t *testing.T) {
	opts := InstallOptions{ProjectDir: t.TempDir(), HomeDir: t.TempDir(), SourceDir: t.TempDir()}
	name := "blazium-editor"
	if err := os.Mkdir(filepath.Join(opts.SourceDir, name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(opts.SourceDir, name, "SKILL.md"), []byte("# companion"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"codex", "zed"} {
		if _, err := InstallAgent(id, opts); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(opts.ProjectDir, ".agents", "skills", name, "SKILL.md")
	if _, err := RemoveAgent("zed", opts); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "# companion" {
		t.Fatalf("shared pack disappeared: %v", err)
	}
	extra := filepath.Join(filepath.Dir(file), "NOTES.md")
	if err := os.WriteFile(extra, []byte("personal notes"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallAgent("codex", opts); err == nil {
		t.Fatal("replaced unmanaged notes")
	}
	if _, err := RemoveAgent("codex", opts); err == nil {
		t.Fatal("removed unmanaged notes")
	}
	if data, err := os.ReadFile(extra); err != nil || string(data) != "personal notes" {
		t.Fatal("lost personal notes")
	}
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveAgent("codex", opts); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("orphaned companion")
	}
	// Preflight the full pack before changing any folder.
	primary := filepath.Join(opts.ProjectDir, ".agents", "skills", "blazium")
	if err := os.MkdirAll(primary, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallAgent("zed", opts); err == nil {
		t.Fatal("overwrote unmanaged skill")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("partial install")
	}
}

func TestSharedServerOwnership(t *testing.T) {
	opts := InstallOptions{ProjectDir: t.TempDir(), HomeDir: t.TempDir()}
	for _, id := range []string{"claude", "copilot"} {
		if _, err := SetupMCP(id, "stdio", "", opts); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(opts.ProjectDir, ".mcp.json")
	if _, err := RemoveMCP("copilot", opts); err != nil {
		t.Fatal(err)
	}
	if !HasJSONEntry(path, "mcpServers", "blazium") {
		t.Fatal("removed another client's server")
	}
	if _, err := RemoveMCP("claude", opts); err != nil {
		t.Fatal(err)
	}
	if HasJSONEntry(path, "mcpServers", "blazium") {
		t.Fatal("entry survived last owner")
	}
}

func TestYamlStarterConfigs(t *testing.T) {
	for _, raw := range []string{"# personal settings\n", "# personal settings\nextensions:\n"} {
		path := filepath.Join(t.TempDir(), "config.yaml")
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := editYAMLServer(path, "extensions", map[string]any{"type": "stdio"}); err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		if !strings.Contains(string(data), "personal settings") || !hasYAMLServer(path, "extensions") {
			t.Fatalf("bad YAML: %s", data)
		}
	}
}

func TestProfilePaths(t *testing.T) {
	cases := map[string][2]string{
		"codex":       {".codex/config.toml", ".codex/config.toml"},
		"copilot":     {".mcp.json", ".copilot/mcp-config.json"},
		"vscode":      {".vscode/mcp.json", ".config/Code/User/mcp.json"},
		"antigravity": {".agents/mcp_config.json", ".gemini/config/mcp_config.json"},
		"grok":        {".grok/config.toml", ".grok/config.toml"},
		"cline":       {"", ".cline/data/settings/cline_mcp_settings.json"},
		"devin":       {".devin/mcp_config.json", ".config/devin/mcp_config.json"},
		"hermes":      {"", ".hermes/config.yaml"},
		"goose":       {"", ".config/goose/config.yaml"},
	}
	for id, paths := range cases {
		a, ok := FindAgent(id)
		if !ok || a.ProjectMCPFile != paths[0] || a.GlobalMCPFile != paths[1] {
			t.Fatalf("%s profile drift: %+v", id, a)
		}
	}
	for _, id := range []string{"zed", "amp", "codex"} {
		a, _ := FindAgent(id)
		if a.ProjectSkillRelDir != ".agents/skills/blazium" || a.GlobalSkillRelDir != ".agents/skills/blazium" {
			t.Fatalf("incorrect shared skill path for %s", id)
		}
	}
}
