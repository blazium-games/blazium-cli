package skill

import (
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
)

// AgentTarget describes one of the 11 supported coding agents for skill and MCP management.
type AgentTarget struct {
	ID                  string       `json:"id"`
	Name                string       `json:"name"`
	ProjectSkillRelDir  string       `json:"project_skill_dir"`
	GlobalSkillRelDir   string       `json:"global_skill_dir"`
	ProjectMCPFile      string       `json:"project_mcp_file,omitempty"`
	GlobalMCPFile       string       `json:"global_mcp_file,omitempty"`
	MCPFormat           ConfigFormat `json:"mcp_format"`
	MCPRootKey          string       `json:"mcp_root_key"`
	SupportsACP         bool         `json:"supports_acp"`
	DefaultACPPreset    string       `json:"default_acp_preset,omitempty"`
}

// AllAgents returns the 11 supported coding agent targets.
func AllAgents() []AgentTarget {
	return []AgentTarget{
		{
			ID:                 "claude",
			Name:               "Claude Code",
			ProjectSkillRelDir: ".claude/skills/blazium",
			GlobalSkillRelDir:  ".claude/skills/blazium",
			ProjectMCPFile:     ".mcp.json",
			GlobalMCPFile:      ".claude.json",
			MCPFormat:          FormatJSON,
			MCPRootKey:         "mcpServers",
			SupportsACP:        true,
			DefaultACPPreset:   "claude",
		},
		{
			ID:                 "cursor",
			Name:               "Cursor",
			ProjectSkillRelDir: ".cursor/skills/blazium",
			GlobalSkillRelDir:  ".cursor/skills/blazium",
			ProjectMCPFile:     ".cursor/mcp.json",
			GlobalMCPFile:      ".cursor/mcp.json",
			MCPFormat:          FormatJSON,
			MCPRootKey:         "mcpServers",
			SupportsACP:        false,
		},
		{
			ID:                 "codex",
			Name:               "Codex CLI",
			ProjectSkillRelDir: ".codex/skills/blazium",
			GlobalSkillRelDir:  ".codex/skills/blazium",
			ProjectMCPFile:     ".codex/config.toml",
			GlobalMCPFile:      ".codex/config.toml",
			MCPFormat:          FormatTOML,
			MCPRootKey:         "mcp_servers",
			SupportsACP:        true,
			DefaultACPPreset:   "codex",
		},
		{
			ID:                 "copilot",
			Name:               "GitHub Copilot / VS Code",
			ProjectSkillRelDir: ".github/skills/blazium",
			GlobalSkillRelDir:  ".copilot/skills/blazium",
			ProjectMCPFile:     ".vscode/mcp.json",
			GlobalMCPFile:      ".config/Code/User/mcp.json",
			MCPFormat:          FormatJSONC,
			MCPRootKey:         "servers",
			SupportsACP:        true,
		},
		{
			ID:                 "windsurf",
			Name:               "Windsurf",
			ProjectSkillRelDir: ".windsurf/skills/blazium",
			GlobalSkillRelDir:  ".codeium/windsurf/skills/blazium",
			ProjectMCPFile:     ".windsurf/mcp_config.json",
			GlobalMCPFile:      ".codeium/windsurf/mcp_config.json",
			MCPFormat:          FormatJSON,
			MCPRootKey:         "mcpServers",
			SupportsACP:        false,
		},
		{
			ID:                 "cline",
			Name:               "Cline",
			ProjectSkillRelDir: ".cline/skills/blazium",
			GlobalSkillRelDir:  ".cline/skills/blazium",
			ProjectMCPFile:     ".cline/mcp_settings.json",
			GlobalMCPFile:      ".cline/mcp_settings.json",
			MCPFormat:          FormatJSON,
			MCPRootKey:         "mcpServers",
			SupportsACP:        false,
		},
		{
			ID:                 "roo",
			Name:               "Roo Code",
			ProjectSkillRelDir: ".roo/skills/blazium",
			GlobalSkillRelDir:  ".roo/skills/blazium",
			ProjectMCPFile:     ".roo/mcp.json",
			GlobalMCPFile:      ".roo/mcp.json",
			MCPFormat:          FormatJSON,
			MCPRootKey:         "mcpServers",
			SupportsACP:        false,
		},
		{
			ID:                 "opencode",
			Name:               "OpenCode",
			ProjectSkillRelDir: ".opencode/skills/blazium",
			GlobalSkillRelDir:  ".config/opencode/skills/blazium",
			ProjectMCPFile:     "opencode.jsonc",
			GlobalMCPFile:      ".config/opencode/opencode.jsonc",
			MCPFormat:          FormatJSONC,
			MCPRootKey:         "mcp",
			SupportsACP:        true,
			DefaultACPPreset:   "opencode",
		},
		{
			ID:                 "gemini",
			Name:               "Gemini CLI",
			ProjectSkillRelDir: ".gemini/skills/blazium",
			GlobalSkillRelDir:  ".gemini/skills/blazium",
			ProjectMCPFile:     ".gemini/settings.json",
			GlobalMCPFile:      ".gemini/settings.json",
			MCPFormat:          FormatJSON,
			MCPRootKey:         "mcpServers",
			SupportsACP:        true,
			DefaultACPPreset:   "gemini",
		},
		{
			ID:                 "amp",
			Name:               "Amp",
			ProjectSkillRelDir: ".agents/skills/blazium",
			GlobalSkillRelDir:  ".config/agents/skills/blazium",
			ProjectMCPFile:     ".amp/settings.json",
			GlobalMCPFile:      ".config/amp/settings.json",
			MCPFormat:          FormatJSONC,
			MCPRootKey:         "amp.mcpServers",
			SupportsACP:        false,
		},
		{
			ID:                 "zed",
			Name:               "Zed",
			ProjectSkillRelDir: ".zed/skills/blazium",
			GlobalSkillRelDir:  ".config/zed/skills/blazium",
			ProjectMCPFile:     ".zed/settings.json",
			GlobalMCPFile:      ".config/zed/settings.json",
			MCPFormat:          FormatJSONC,
			MCPRootKey:         "context_servers",
			SupportsACP:        true,
		},
		{
			ID:                 "grok",
			Name:               "Grok",
			ProjectSkillRelDir: ".grok/skills/blazium",
			GlobalSkillRelDir:  ".grok/skills/blazium",
			ProjectMCPFile:     ".grok/mcp.json",
			GlobalMCPFile:      ".grok/mcp.json",
			MCPFormat:          FormatJSON,
			MCPRootKey:         "mcpServers",
			SupportsACP:        false,
		},
	}
}

// FindAgent looks up an agent target by ID (case-insensitive).
func FindAgent(id string) (AgentTarget, bool) {
	needle := strings.ToLower(strings.TrimSpace(id))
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
	if strings.EqualFold(scope, "global") {
		if homeDir == "" {
			homeDir, _ = os.UserHomeDir()
		}
		if a.ID == "copilot" && runtime.GOOS == "windows" {
			if appData := os.Getenv("APPDATA"); appData != "" && homeDir == "" {
				return filepath.Join(appData, "Code", "User", "mcp.json")
			}
		}
		return filepath.Join(homeDir, filepath.FromSlash(a.GlobalMCPFile))
	}
	return filepath.Join(projectDir, filepath.FromSlash(a.ProjectMCPFile))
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
