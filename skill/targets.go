package skill

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ConfigFormat identifies how an agent's MCP configuration file is structured.
type ConfigFormat string

const (
	FormatJSON  ConfigFormat = "json"
	FormatJSONC ConfigFormat = "jsonc"
	FormatTOML  ConfigFormat = "toml"
	FormatYAML  ConfigFormat = "yaml"
)

// AgentTarget describes one local coding client for skill and MCP management.
type AgentTarget struct {
	ID                 string       `json:"id"`
	Name               string       `json:"name"`
	ProjectSkillRelDir string       `json:"project_skill_dir"`
	GlobalSkillRelDir  string       `json:"global_skill_dir"`
	ProjectMCPFile     string       `json:"project_mcp_file,omitempty"`
	GlobalMCPFile      string       `json:"global_mcp_file,omitempty"`
	MCPFormat          ConfigFormat `json:"mcp_format"`
	MCPShape           string       `json:"mcp_shape"`
	MCPRootKey         string       `json:"mcp_root_key"`
	SupportsACP        bool         `json:"supports_acp"`
	DefaultACPPreset   string       `json:"default_acp_preset,omitempty"`
}

// Generated from games_docs/connectors.json. Keep a local snapshot so CLI setup
// never depends on a network request or a remote configuration file.
//
//go:embed targets.json
var targetCatalog []byte

// AllAgents returns an independent copy of the local client catalog.
func AllAgents() []AgentTarget {
	var targets []AgentTarget
	if err := json.Unmarshal(targetCatalog, &targets); err != nil {
		panic("invalid embedded client catalog: " + err.Error())
	}
	return targets
}

// FindAgent looks up an agent target by ID (case-insensitive).
func FindAgent(id string) (AgentTarget, bool) {
	needle := strings.ToLower(strings.TrimSpace(id))
	if needle == "windsurf" {
		needle = "devin"
	}
	for _, a := range AllAgents() {
		if a.ID == needle {
			return a, true
		}
	}
	return AgentTarget{}, false
}

// ResolveSkillDir computes the absolute skill directory for an agent and scope.
func (a AgentTarget) ResolveSkillDir(scope, projectDir, homeDir string) string {
	if strings.EqualFold(scope, "global") {
		if homeDir == "" {
			homeDir, _ = os.UserHomeDir()
		}
		return filepath.Join(homeDir, filepath.FromSlash(a.GlobalSkillRelDir))
	}
	return filepath.Join(projectDir, filepath.FromSlash(a.ProjectSkillRelDir))
}

// ResolveMCPConfigPath computes the absolute MCP config file path for an agent and scope.
func (a AgentTarget) ResolveMCPConfigPath(scope, projectDir, homeDir string) string {
	if !strings.EqualFold(scope, "global") {
		if a.ProjectMCPFile == "" {
			return ""
		}
		return preferExisting(a.ID, filepath.Join(projectDir, filepath.FromSlash(a.ProjectMCPFile)))
	}
	if a.GlobalMCPFile == "" {
		return ""
	}
	home, _ := os.UserHomeDir()
	if homeDir == "" {
		homeDir = home
	}
	// Explicit test or staging homes must never be redirected into a real profile.
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Clean(homeDir), filepath.Clean(home)) {
		if appData := os.Getenv("APPDATA"); appData != "" {
			switch a.ID {
			case "vscode":
				return filepath.Join(appData, "Code", "User", "mcp.json")
			case "devin":
				return filepath.Join(appData, "devin", "mcp_config.json")
			case "goose":
				return filepath.Join(appData, "Block", "goose", "config", "config.yaml")
			case "zed":
				return filepath.Join(appData, "Zed", "settings.json")
			}
		}
	}
	if runtime.GOOS == "darwin" && a.ID == "vscode" {
		return filepath.Join(homeDir, "Library", "Application Support", "Code", "User", "mcp.json")
	}
	return preferExisting(a.ID, filepath.Join(homeDir, filepath.FromSlash(a.GlobalMCPFile)))
}

func preferExisting(id, path string) string {
	if id == "opencode" || id == "opencode-v1" {
		// Earlier v1 installs always wrote JSONC. Keep those entries
		// reachable for updates/removal when both formats already exist.
		if id == "opencode-v1" {
			if _, err := os.Stat(path); err == nil {
				return path
			}
		}
		jsonPath := strings.TrimSuffix(path, "c")
		if _, err := os.Stat(jsonPath); err == nil {
			return jsonPath
		}
	}
	return path
}

// ACPIDETarget describes an ACP-capable IDE/editor that can be configured with `skill acp-setup`.
type ACPIDETarget struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	ProjectFile string       `json:"project_file"`
	GlobalFile  string       `json:"global_file"`
	Format      ConfigFormat `json:"format"`
	RootKey     string       `json:"root_key"`
}

// AllACPIDEs returns the supported ACP IDE targets.
func AllACPIDEs() []ACPIDETarget {
	return []ACPIDETarget{
		{
			ID:          "zed",
			Name:        "Zed",
			ProjectFile: ".zed/settings.json",
			GlobalFile:  ".config/zed/settings.json",
			Format:      FormatJSONC,
			RootKey:     "agent_servers",
		},
		{
			ID:          "jetbrains",
			Name:        "JetBrains IDEs",
			ProjectFile: ".idea/acp.json",
			GlobalFile:  ".jetbrains/acp.json",
			Format:      FormatJSON,
			RootKey:     "agent_servers",
		},
		{
			ID:          "neovim",
			Name:        "Neovim (CodeCompanion / avante)",
			ProjectFile: ".nvim/blazium-acp.json",
			GlobalFile:  ".config/nvim/blazium-acp.json",
			Format:      FormatJSON,
			RootKey:     "acp_servers",
		},
		{
			ID:          "vscode",
			Name:        "VS Code",
			ProjectFile: ".vscode/blazium-acp.json",
			GlobalFile:  ".config/Code/User/blazium-acp.json",
			Format:      FormatJSONC,
			RootKey:     "acp_servers",
		},
		{
			ID:          "blazium",
			Name:        "Blazium Editor (JustAACP)",
			ProjectFile: ".blazium/acp.json",
			GlobalFile:  ".config/blazium/acp.json",
			Format:      FormatJSON,
			RootKey:     "agent_servers",
		},
	}
}

// FindACPIDE looks up an ACP IDE target by ID.
func FindACPIDE(id string) (ACPIDETarget, bool) {
	needle := strings.ToLower(strings.TrimSpace(id))
	for _, ide := range AllACPIDEs() {
		if ide.ID == needle {
			return ide, true
		}
	}
	return ACPIDETarget{}, false
}
