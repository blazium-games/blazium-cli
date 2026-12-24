package skill

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func checkScope(client AgentTarget, path string, opts InstallOptions) error {
	if path == "" {
		other := "global"
		if opts.Scope == "global" {
			other = "project"
		}
		return fmt.Errorf("%s has no %s MCP config. Use --scope %s", client.Name, opts.Scope, other)
	}
	return checkConfigDestination(path, opts)
}

func checkConfigDestination(path string, opts InstallOptions) error {
	base := opts.ProjectDir
	if opts.Scope == "global" {
		base = opts.HomeDir
		if runtime.GOOS == "windows" {
			if data := os.Getenv("APPDATA"); data != "" {
				if rel, err := filepath.Rel(data, path); err == nil && filepath.IsLocal(rel) {
					base = data
				}
			}
		}
	}
	return ensureNoSymlinkInChain(base, path)
}

func configureServer(client AgentTarget, path, transport, address, binary string) error {
	if transport == "http" {
		target, err := url.Parse(address)
		if err != nil || (target.Scheme != "http" && target.Scheme != "https") || target.Hostname() == "" || target.User != nil || target.Fragment != "" {
			return fmt.Errorf("use an HTTP or HTTPS server URL without credentials or fragments")
		}
	}
	if client.MCPFormat == FormatTOML {
		body := []string{fmt.Sprintf("command = %q", binary), `args = ["mcp"]`}
		if client.ID == "codex" && transport == "stdio" && address == EngineJustAMCPEndpoint {
			// Codex filters the environment of local MCP servers. Keep
			// editor settings out of profiles set up for other addresses.
			body = append(body, `env_vars = ["BLAZIUM_MCP_URL", "BLAZIUM_MCP_TOKEN"]`)
		}
		if transport == "http" {
			body = []string{fmt.Sprintf("url = %q", address)}
			if client.ID == "codex" && address == EngineJustAMCPEndpoint {
				body = append(body, `bearer_token_env_var = "BLAZIUM_MCP_TOKEN"`)
			}
		}
		return UpsertTOMLSection(path, client.MCPRootKey+".blazium", body)
	}
	entry := serverEntry(client.MCPShape, transport, address, binary)
	if transport == "stdio" && address == EngineJustAMCPEndpoint {
		if env := editorEnv(client.ID, path); env != nil {
			entry["env"] = env
		}
	}
	// The shared project file is also read by Claude Code. Only use the
	// Copilot-specific local type in its private configuration.
	if client.ID == "copilot" && transport == "stdio" && filepath.Base(path) == ".mcp.json" {
		delete(entry, "type")
	}
	if client.ID == "opencode" && HasJSONEntry(path, "mcp", "blazium") {
		return fmt.Errorf("found an OpenCode v1 Blazium entry. Use --agent opencode-v1 or remove it before configuring v2")
	}
	if client.ID == "opencode-v1" && HasJSONEntry(path, "mcp", "servers") {
		return fmt.Errorf("found an OpenCode v2 profile. Use --agent opencode")
	}
	if client.MCPFormat == FormatYAML {
		_, err := editYAMLServer(path, client.MCPRootKey, entry)
		return err
	}
	return UpsertJSONEntry(path, client.MCPRootKey, "blazium", entry)
}

// editorEnv references the two editor variables for clients that start local
// servers with a filtered environment. Without it the bridge starts, lists its
// tools and then gets HTTP 401 from the editor. Only references are written,
// never values. Codex has its own env_vars list. The bridge ignores a reference
// that a client left unexpanded, see remote.ClearUnexpandedEditorEnv.
func editorEnv(id, path string) map[string]string {
	format := ""
	switch id {
	case "gemini", "hermes":
		format = "${%s}"
	case "roo":
		format = "${env:%s}"
	case "copilot", "openclaw":
		format = "${%s:-}"
	case "claude":
		// Claude Code passes its environment on, but shares this file with Copilot CLI.
		if filepath.Base(path) == ".mcp.json" {
			format = "${%s:-}"
		}
	}
	if format == "" {
		return nil
	}
	env := map[string]string{}
	for _, name := range []string{"BLAZIUM_MCP_URL", "BLAZIUM_MCP_TOKEN"} {
		env[name] = fmt.Sprintf(format, name)
	}
	return env
}

func serverEntry(shape, transport, address, binary string) map[string]any {
	if transport == "stdio" {
		switch shape {
		case "opencode":
			return map[string]any{"type": "local", "command": []string{binary, "mcp"}}
		case "goose":
			return map[string]any{"name": "blazium", "type": "stdio", "enabled": true, "cmd": binary, "args": []string{"mcp"}}
		default:
			entry := map[string]any{"command": binary, "args": []string{"mcp"}}
			if shape == "copilot" {
				entry["type"] = "local"
			}
			if shape == "vscode" || shape == "cline" || shape == "roo" {
				entry["type"] = "stdio"
			}
			if shape == "cline" {
				return map[string]any{"transport": entry}
			}
			return entry
		}
	}
	switch shape {
	case "goose":
		return map[string]any{"name": "blazium", "type": "streamable_http", "uri": address, "enabled": true}
	case "serverUrl", "httpUrl":
		return map[string]any{shape: address}
	case "opencode":
		return map[string]any{"type": "remote", "url": address}
	case "openclaw":
		// Same config as openclaw mcp add ... --url ... --transport streamable-http.
		return map[string]any{"transport": "streamable-http", "url": address}
	case "cline":
		return map[string]any{"transport": map[string]any{"type": "streamableHttp", "url": address}}
	case "roo":
		return map[string]any{"type": "streamable-http", "url": address}
	case "http", "copilot", "vscode":
		return map[string]any{"type": "http", "url": address}
	default:
		return map[string]any{"url": address}
	}
}

func setupMessage(client AgentTarget, path, transport, address string) string {
	msg := fmt.Sprintf("Configured Blazium MCP (%s) for %s at %s", transport, client.Name, path)
	if transport == "http" && strings.TrimSuffix(address, "/") == EngineJustAMCPEndpoint {
		if client.ID == "codex" {
			return msg + ". Set BLAZIUM_MCP_TOKEN in your client environment."
		}
		return msg + ". Set the editor bearer token in your client's private header settings, or use stdio with BLAZIUM_MCP_TOKEN."
	}
	return msg
}

// Claude Code and Copilot CLI share one project-level entry. Record client
// IDs separately so the second uninstall cannot break the first client.
// The marker never contains a server URL, token or command.
func sharedProfile(client AgentTarget, path string, opts InstallOptions, install bool) (bool, error) {
	if opts.Scope != "project" || filepath.Base(path) != ".mcp.json" {
		return false, nil
	}
	marker := filepath.Join(opts.ProjectDir, ".blazium", "mcp-clients.json")
	if err := ensureNoSymlinkInChain(opts.ProjectDir, marker); err != nil {
		return false, err
	}
	data, err := os.ReadFile(marker)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	owners := map[string]bool{}
	if err == nil {
		if err := json.Unmarshal(data, &owners); err != nil {
			return false, err
		}
		if owners == nil {
			return false, fmt.Errorf("invalid client record in %s", marker)
		}
	}
	if install {
		owners[client.ID] = true
	} else {
		delete(owners, client.ID)
		if len(owners) == 0 {
			if err == nil {
				return false, os.Remove(marker)
			}
			return false, nil
		}
	}
	encoded, err := json.Marshal(owners)
	if err != nil {
		return false, err
	}
	return len(owners) > 0, atomicWriteFile(marker, append(encoded, '\n'))
}
