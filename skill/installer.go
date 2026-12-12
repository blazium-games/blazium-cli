package skill

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const InstallManifestFile = ".blazium-install.json"

// InstallManifest records every file written into a skill directory with SHA-256 digests
// for deterministic drift and outdated detection.
type InstallManifest struct {
	Version     string            `json:"version"`
	Agent       string            `json:"agent"`
	Scope       string            `json:"scope"`
	Interface   string            `json:"interface"`
	InstalledAt string            `json:"installed_at"`
	Files       map[string]string `json:"files"`
}

// AgentStatus summarizes the installation, drift, and MCP wiring state for one coding agent.
type AgentStatus struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Status        string   `json:"status"` // installed | drifted | outdated | not_installed
	Scope         string   `json:"scope"`
	Interface     string   `json:"interface"`
	SkillDir      string   `json:"skill_dir"`
	MCPConfigPath string   `json:"mcp_config_path"`
	MCPConfigured bool     `json:"mcp_configured"`
	ACPSupported  bool     `json:"acp_supported"`
	DriftedFiles  []string `json:"drifted_files,omitempty"`
	MissingFiles  []string `json:"missing_files,omitempty"`
}

// InstallOptions controls skill installation/listing/removal.
type InstallOptions struct {
	Scope         string
	Interface     string
	ProjectDir    string
	HomeDir       string
	SourceDir     string
	BlaziumCLIBin string
}

func (o *InstallOptions) normalize() error {
	if strings.TrimSpace(o.Scope) == "" {
		o.Scope = "project"
	}
	if !strings.EqualFold(o.Scope, "project") && !strings.EqualFold(o.Scope, "global") {
		return fmt.Errorf("validation: invalid scope %q (use project or global)", o.Scope)
	}
	o.Scope = strings.ToLower(o.Scope)

	normIface, err := NormalizeInterface(o.Interface)
	if err != nil {
		return err
	}
	o.Interface = normIface

	if o.ProjectDir == "" {
		o.ProjectDir, _ = os.Getwd()
	}
	if abs, err := filepath.Abs(o.ProjectDir); err == nil {
		o.ProjectDir = abs
	}
	if o.HomeDir == "" {
		o.HomeDir, _ = os.UserHomeDir()
	}
	if o.BlaziumCLIBin == "" {
		o.BlaziumCLIBin = "blazium-cli"
	}
	return nil
}

// sha256Hex computes lowercase hex SHA-256 of bytes.
func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ensureNoSymlinkInChain rejects any symlink along the path from baseRoot down to targetDir
// so untrusted symlinks cannot hijack skill writes outside the intended directory.
func ensureNoSymlinkInChain(baseRoot, targetDir string) error {
	absRoot, err := filepath.Abs(baseRoot)
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("denied: destination %q escapes root %q", absTarget, absRoot)
	}
	cur := absRoot
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if seg == "" || seg == "." {
			continue
		}
		cur = filepath.Join(cur, seg)
		if info, err := os.Lstat(cur); err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("denied: destination path component %q is a symlink", cur)
			}
		}
	}
	return nil
}

// ListAgents evaluates all 11 supported coding agents for installation status, SHA-256 drift,
// and MCP configuration presence.
func ListAgents(opts InstallOptions) ([]AgentStatus, error) {
	if err := opts.normalize(); err != nil {
		return nil, err
	}
	expectedFiles, err := CollectSkillFiles(opts.SourceDir, opts.Interface)
	if err != nil {
		return nil, err
	}
	expectedHashes := make(map[string]string, len(expectedFiles))
	for rel, data := range expectedFiles {
		expectedHashes[rel] = sha256Hex(data)
	}

	agents := AllAgents()
	out := make([]AgentStatus, 0, len(agents))
	for _, ag := range agents {
		skillDir := ag.ResolveSkillDir(opts.Scope, opts.ProjectDir, opts.HomeDir)
		mcpPath := ag.ResolveMCPConfigPath(opts.Scope, opts.ProjectDir, opts.HomeDir)
		status, drifted, missing := inspectSkillDir(skillDir, opts.Interface, expectedHashes)
		out = append(out, AgentStatus{
			ID:            ag.ID,
			Name:          ag.Name,
			Status:        status,
			Scope:         opts.Scope,
			Interface:     opts.Interface,
			SkillDir:      skillDir,
			MCPConfigPath: mcpPath,
			MCPConfigured: isMCPConfigured(ag, mcpPath),
			ACPSupported:  ag.SupportsACP,
			DriftedFiles:  drifted,
			MissingFiles:  missing,
		})
	}
	return out, nil
}

func inspectSkillDir(skillDir, desiredInterface string, expectedHashes map[string]string) (status string, drifted []string, missing []string) {
	manifestPath := filepath.Join(skillDir, InstallManifestFile)
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		// Check if legacy SKILL.md exists without manifest -> drifted
		if _, statErr := os.Stat(filepath.Join(skillDir, "SKILL.md")); statErr == nil {
			return "drifted", []string{"SKILL.md"}, nil
		}
		return "not_installed", nil, nil
	}
	var m InstallManifest
	if err := json.Unmarshal(b, &m); err != nil {
		return "drifted", []string{InstallManifestFile}, nil
	}

	for rel, recordedHash := range m.Files {
		diskPath := filepath.Join(skillDir, filepath.FromSlash(rel))
		diskBytes, err := os.ReadFile(diskPath)
		if err != nil {
			missing = append(missing, rel)
			continue
		}
		if sha256Hex(diskBytes) != recordedHash {
			drifted = append(drifted, rel)
		}
	}
	sort.Strings(drifted)
	sort.Strings(missing)
	if len(drifted) > 0 || len(missing) > 0 {
		return "drifted", drifted, missing
	}

	if !strings.EqualFold(m.Interface, desiredInterface) {
		return "outdated", nil, nil
	}
	if len(m.Files) != len(expectedHashes) {
		return "outdated", nil, nil
	}
	for rel, wantHash := range expectedHashes {
		if m.Files[rel] != wantHash {
			return "outdated", nil, nil
		}
	}
	return "installed", nil, nil
}

// InstallAgent atomically stages, validates symlink confinement, checksums, and installs
// the rendered Blazium skill pack for agentID (or "all").
func InstallAgent(agentID string, opts InstallOptions) ([]AgentStatus, error) {
	if err := opts.normalize(); err != nil {
		return nil, err
	}
	targets, err := resolveTargets(agentID)
	if err != nil {
		return nil, err
	}
	files, err := CollectSkillFiles(opts.SourceDir, opts.Interface)
	if err != nil {
		return nil, err
	}

	baseRoot := opts.ProjectDir
	if opts.Scope == "global" {
		baseRoot = opts.HomeDir
	}

	results := make([]AgentStatus, 0, len(targets))
	for _, ag := range targets {
		destDir := ag.ResolveSkillDir(opts.Scope, opts.ProjectDir, opts.HomeDir)
		if err := ensureNoSymlinkInChain(baseRoot, destDir); err != nil {
			return nil, err
		}
		parentDir := filepath.Dir(destDir)
		if err := os.MkdirAll(parentDir, 0o755); err != nil {
			return nil, err
		}

		// Atomic staging into sibling temp dir.
		stageDir, err := os.MkdirTemp(parentDir, ".blazium-stage-*")
		if err != nil {
			return nil, err
		}
		cleanupStage := true
		defer func(d string, cleanup *bool) {
			if *cleanup {
				_ = os.RemoveAll(d)
			}
		}(stageDir, &cleanupStage)

		hashes := make(map[string]string, len(files))
		for rel, content := range files {
			outPath := filepath.Join(stageDir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(outPath, content, 0o644); err != nil {
				return nil, err
			}
			hashes[rel] = sha256Hex(content)
		}

		manifest := InstallManifest{
			Version:     "1.0.0",
			Agent:       ag.ID,
			Scope:       opts.Scope,
			Interface:   opts.Interface,
			InstalledAt: time.Now().UTC().Format(time.RFC3339),
			Files:       hashes,
		}
		mb, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(stageDir, InstallManifestFile), append(mb, '\n'), 0o644); err != nil {
			return nil, err
		}

		// Swap staged directory into destDir safely (backup old directory in case rename fails).
		backupDir := fmt.Sprintf("%s.bak.%d", destDir, time.Now().UnixNano())
		hadOld := false
		if _, err := os.Stat(destDir); err == nil {
			if err := os.Rename(destDir, backupDir); err != nil {
				return nil, fmt.Errorf("backup existing skill dir %q: %w", destDir, err)
			}
			hadOld = true
		}
		if err := os.Rename(stageDir, destDir); err != nil {
			if hadOld {
				_ = os.Rename(backupDir, destDir)
			}
			return nil, fmt.Errorf("activate staged skill dir %q: %w", destDir, err)
		}
		cleanupStage = false
		if hadOld {
			_ = os.RemoveAll(backupDir)
		}

		mcpPath := ag.ResolveMCPConfigPath(opts.Scope, opts.ProjectDir, opts.HomeDir)
		results = append(results, AgentStatus{
			ID:            ag.ID,
			Name:          ag.Name,
			Status:        "installed",
			Scope:         opts.Scope,
			Interface:     opts.Interface,
			SkillDir:      destDir,
			MCPConfigPath: mcpPath,
			MCPConfigured: isMCPConfigured(ag, mcpPath),
			ACPSupported:  ag.SupportsACP,
		})
	}
	return results, nil
}

// RemoveAgent deletes installed Blazium skill directories safely within the scope root.
func RemoveAgent(agentID string, opts InstallOptions) ([]map[string]any, error) {
	if err := opts.normalize(); err != nil {
		return nil, err
	}
	targets, err := resolveTargets(agentID)
	if err != nil {
		return nil, err
	}
	baseRoot := opts.ProjectDir
	if opts.Scope == "global" {
		baseRoot = opts.HomeDir
	}

	out := make([]map[string]any, 0, len(targets))
	for _, ag := range targets {
		destDir := ag.ResolveSkillDir(opts.Scope, opts.ProjectDir, opts.HomeDir)
		if err := ensureNoSymlinkInChain(baseRoot, destDir); err != nil {
			return nil, err
		}
		removed := false
		if _, err := os.Stat(destDir); err == nil {
			if err := os.RemoveAll(destDir); err != nil {
				return nil, err
			}
			removed = true
		}
		out = append(out, map[string]any{
			"id":        ag.ID,
			"name":      ag.Name,
			"skill_dir": destDir,
			"removed":   removed,
		})
	}
	return out, nil
}

// SetupMCP surgically configures the Blazium MCP server entry for agentID.
func SetupMCP(agentID, transport, httpURL string, opts InstallOptions) (map[string]any, error) {
	if err := opts.normalize(); err != nil {
		return nil, err
	}
	ag, ok := FindAgent(agentID)
	if !ok {
		return nil, fmt.Errorf("validation: unknown agent %q", agentID)
	}
	t := strings.ToLower(strings.TrimSpace(transport))
	if t == "" {
		t = "stdio"
	}
	if t != "stdio" && t != "http" {
		return nil, fmt.Errorf("validation: unsupported transport %q (use stdio or http)", transport)
	}
	if httpURL == "" {
		httpURL = "http://127.0.0.1:6506/mcp"
	}

	cfgPath := ag.ResolveMCPConfigPath(opts.Scope, opts.ProjectDir, opts.HomeDir)
	if ag.MCPFormat == FormatTOML {
		var body []string
		if t == "http" {
			body = []string{
				fmt.Sprintf("url = %q", httpURL),
			}
		} else {
			body = []string{
				fmt.Sprintf("command = %q", opts.BlaziumCLIBin),
				`args = ["mcp"]`,
			}
		}
		if err := UpsertTOMLSection(cfgPath, ag.MCPRootKey+".blazium", body); err != nil {
			return nil, err
		}
	} else {
		var entry map[string]any
		if t == "http" {
			entry = map[string]any{
				"type": "http",
				"url":  httpURL,
			}
		} else {
			entry = map[string]any{
				"command": opts.BlaziumCLIBin,
				"args":    []string{"mcp"},
			}
			if ag.ID == "zed" {
				entry = map[string]any{
					"command": map[string]any{
						"path": opts.BlaziumCLIBin,
						"args": []string{"mcp"},
					},
				}
			}
		}
		if err := UpsertJSONEntry(cfgPath, ag.MCPRootKey, "blazium", entry); err != nil {
			return nil, err
		}
	}

	return map[string]any{
		"ok":          true,
		"agent":       ag.ID,
		"name":        ag.Name,
		"scope":       opts.Scope,
		"transport":   t,
		"config_path": cfgPath,
		"message":     fmt.Sprintf("Configured Blazium MCP (%s) for %s at %s", t, ag.Name, cfgPath),
	}, nil
}

// RemoveMCP surgically removes the Blazium MCP server entry for agentID.
func RemoveMCP(agentID string, opts InstallOptions) (map[string]any, error) {
	if err := opts.normalize(); err != nil {
		return nil, err
	}
	ag, ok := FindAgent(agentID)
	if !ok {
		return nil, fmt.Errorf("validation: unknown agent %q", agentID)
	}
	cfgPath := ag.ResolveMCPConfigPath(opts.Scope, opts.ProjectDir, opts.HomeDir)

	var removed bool
	var err error
	if ag.MCPFormat == FormatTOML {
		removed, err = RemoveTOMLSection(cfgPath, ag.MCPRootKey+".blazium")
	} else {
		removed, err = RemoveJSONEntry(cfgPath, ag.MCPRootKey, "blazium")
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"ok":          true,
		"agent":       ag.ID,
		"name":        ag.Name,
		"scope":       opts.Scope,
		"config_path": cfgPath,
		"removed":     removed,
		"message":     fmt.Sprintf("Removed Blazium MCP config for %s (%s)", ag.Name, cfgPath),
	}, nil
}

// SetupACP writes a Blazium ACP proxy entry for the specified IDE and downstream agent preset.
func SetupACP(ideID, agentPreset string, opts InstallOptions) (map[string]any, error) {
	if err := opts.normalize(); err != nil {
		return nil, err
	}
	ide, ok := FindACPIDE(ideID)
	if !ok {
		return nil, fmt.Errorf("validation: unknown ACP IDE %q (use zed, jetbrains, neovim, vscode, or blazium)", ideID)
	}
	if strings.TrimSpace(agentPreset) == "" {
		agentPreset = "claude"
	}

	agentCmd, agentArgs := acpPresetCommand(agentPreset)
	proxyArgs := append([]string{"acp", "proxy", "--", agentCmd}, agentArgs...)

	var cfgPath string
	if opts.Scope == "global" {
		cfgPath = filepath.Join(opts.HomeDir, filepath.FromSlash(ide.GlobalFile))
	} else {
		cfgPath = filepath.Join(opts.ProjectDir, filepath.FromSlash(ide.ProjectFile))
	}

	entryName := "blazium-" + strings.ToLower(agentPreset)
	entryVal := map[string]any{
		"command": opts.BlaziumCLIBin,
		"args":    proxyArgs,
	}
	if err := UpsertJSONEntry(cfgPath, ide.RootKey, entryName, entryVal); err != nil {
		return nil, err
	}

	return map[string]any{
		"ok":          true,
		"ide":         ide.ID,
		"ide_name":    ide.Name,
		"agent":       agentPreset,
		"entry":       entryName,
		"scope":       opts.Scope,
		"config_path": cfgPath,
		"message":     fmt.Sprintf("Configured Blazium ACP proxy (%s) for %s at %s", entryName, ide.Name, cfgPath),
	}, nil
}

func acpPresetCommand(preset string) (string, []string) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "claude":
		return "claude-code-acp", nil
	case "codex":
		return "codex-acp", nil
	case "opencode":
		return "opencode", []string{"acp"}
	case "gemini":
		return "gemini", []string{"--experimental-acp"}
	default:
		return preset, nil
	}
}

func isMCPConfigured(ag AgentTarget, cfgPath string) bool {
	if ag.MCPFormat == FormatTOML {
		return HasTOMLSection(cfgPath, ag.MCPRootKey+".blazium")
	}
	return HasJSONEntry(cfgPath, ag.MCPRootKey, "blazium")
}

func resolveTargets(agentID string) ([]AgentTarget, error) {
	if strings.EqualFold(strings.TrimSpace(agentID), "all") || strings.TrimSpace(agentID) == "" {
		return AllAgents(), nil
	}
	ag, ok := FindAgent(agentID)
	if !ok {
		return nil, fmt.Errorf("validation: unknown agent %q", agentID)
	}
	return []AgentTarget{ag}, nil
}
