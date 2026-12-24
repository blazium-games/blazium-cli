package skill

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/blazium-games/blazium-cli/acp"
)

const InstallManifestFile = ".blazium-install.json"

// InstallManifest records every file written into a skill directory with SHA-256 digests
// for deterministic drift and outdated detection.
type InstallManifest struct {
	Version     string            `json:"version"`
	Agent       string            `json:"agent"`
	Owners      []string          `json:"owners,omitempty"`
	Includes    []string          `json:"includes,omitempty"`
	Scope       string            `json:"scope"`
	Interface   string            `json:"interface"`
	InstalledAt string            `json:"installed_at"`
	Files       map[string]string `json:"files"`
}

// AgentStatus summarizes the installation, drift, and MCP wiring state for one coding agent.
type AgentStatus struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Status        string   `json:"status"` // installed | shared | drifted | outdated | not_installed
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
			// Windows junctions appear as irregular files on Go 1.23+.
			// Readlink distinguishes them from other reparse points.
			if info.Mode()&os.ModeIrregular != 0 {
				if _, err := os.Readlink(cur); err == nil {
					return fmt.Errorf("denied: destination path component %q is a junction", cur)
				}
			}
		}
	}
	return nil
}

// ListAgents evaluates the configured coding clients for installation status, SHA-256 drift,
// and MCP configuration presence.
func ListAgents(opts InstallOptions) ([]AgentStatus, error) {
	if err := opts.normalize(); err != nil {
		return nil, err
	}
	expectedFiles, err := CollectSkillFiles(opts.SourceDir, opts.Interface)
	if err != nil {
		return nil, err
	}
	groups, err := layout(expectedFiles, opts.Interface)
	if err != nil {
		return nil, err
	}
	expectedHashes := map[string]map[string]string{}
	for name, files := range groups {
		expectedHashes[name] = map[string]string{}
		for rel, data := range files {
			expectedHashes[name][rel] = sha256Hex(data)
		}
	}

	agents := AllAgents()
	out := make([]AgentStatus, 0, len(agents))
	for _, ag := range agents {
		skillDir := ag.ResolveSkillDir(opts.Scope, opts.ProjectDir, opts.HomeDir)
		mcpPath := ag.ResolveMCPConfigPath(opts.Scope, opts.ProjectDir, opts.HomeDir)
		status, drifted, missing := inspectSkillDir(skillDir, opts.Interface, expectedHashes["blazium"])
		if installed, err := readInstalled(skillDir); err == nil {
			if !slices.Contains(installed.Owners, ag.ID) {
				status = "shared"
			}
			if status == "installed" {
				for name, hashes := range expectedHashes {
					if name == "blazium" {
						continue
					}
					part, changed, lost := inspectSkillDir(filepath.Join(filepath.Dir(skillDir), name), opts.Interface, hashes)
					if part != "installed" {
						status = "outdated"
					}
					for _, file := range changed {
						drifted = append(drifted, name+"/"+file)
					}
					for _, file := range lost {
						missing = append(missing, name+"/"+file)
					}
				}
				if len(drifted)+len(missing) > 0 {
					status = "drifted"
				}
			}
		}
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

var skillName = regexp.MustCompile(`^blazium(-[a-z0-9]+)*$`)

// Editors such as Zed look only one directory below skills/. Keep the entry
// skill as a sibling of each named pack, with its own installation record.
func layout(files map[string][]byte, iface string) (map[string]map[string][]byte, error) {
	if _, ok := files["SKILL.md"]; ok {
		return map[string]map[string][]byte{"blazium": files}, nil
	}
	groups := map[string]map[string][]byte{}
	for rel, data := range files {
		name, file, ok := strings.Cut(rel, "/")
		if !ok || !skillName.MatchString(name) {
			continue
		}
		if _, exists := files[name+"/SKILL.md"]; !exists {
			continue
		}
		if groups[name] == nil {
			groups[name] = map[string][]byte{}
		}
		groups[name][file] = data
	}
	if len(groups) == 0 {
		return nil, fmt.Errorf("no SKILL.md or blazium-*/SKILL.md in source")
	}
	if _, ok := groups["blazium"]; !ok {
		groups["blazium"], _ = CollectSkillFiles("", iface)
	}
	return groups, nil
}

func readInstalled(dir string) (InstallManifest, error) {
	var manifest InstallManifest
	raw, err := os.ReadFile(filepath.Join(dir, InstallManifestFile))
	if err != nil {
		return manifest, err
	}
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return manifest, err
	}
	if manifest.Agent == "" || manifest.Version == "" || len(manifest.Files) == 0 {
		return manifest, fmt.Errorf("invalid installation record in %s", dir)
	}
	for _, name := range manifest.Includes {
		if !skillName.MatchString(name) || name == "blazium" {
			return manifest, fmt.Errorf("invalid skill name %q", name)
		}
	}
	if len(manifest.Owners) == 0 {
		manifest.Owners = []string{manifest.Agent}
	}
	return manifest, nil
}

// A manifest owns only its listed files. Never remove user additions when
// replacing a folder or removing its last installed client.
func checkManaged(dir string) error {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	manifest, err := readInstalled(dir)
	if err != nil {
		return fmt.Errorf("refusing to replace unmanaged skill in %s: %w", dir, err)
	}
	return filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == InstallManifestFile {
			return nil
		}
		if _, ok := manifest.Files[filepath.ToSlash(rel)]; !ok || !entry.Type().IsRegular() {
			return fmt.Errorf("unmanaged file in skill folder: %s", path)
		}
		return nil
	})
}

func installSkill(destDir string, files map[string][]byte, ag AgentTarget, opts InstallOptions, includes []string) error {
	owners := []string{ag.ID}
	if _, err := os.Stat(destDir); err == nil {
		old, err := readInstalled(destDir)
		if err != nil {
			return fmt.Errorf("refusing to replace an unmanaged skill in %s: %w", destDir, err)
		}
		owners = old.Owners
		if !slices.Contains(owners, ag.ID) {
			owners = append(owners, ag.ID)
		}
		for _, name := range old.Includes {
			if !slices.Contains(includes, name) {
				includes = append(includes, name)
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	parentDir := filepath.Dir(destDir)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return err
	}

	// Atomic staging into sibling temp dir.
	stageDir, err := os.MkdirTemp(parentDir, ".blazium-stage-*")
	if err != nil {
		return err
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
			return err
		}
		if err := os.WriteFile(outPath, content, 0o644); err != nil {
			return err
		}
		hashes[rel] = sha256Hex(content)
	}

	manifest := InstallManifest{
		Version: "1.0.0",
		Agent:   ag.ID,
		Owners:  owners, Includes: includes,
		Scope:       opts.Scope,
		Interface:   opts.Interface,
		InstalledAt: time.Now().UTC().Format(time.RFC3339),
		Files:       hashes,
	}
	mb, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stageDir, InstallManifestFile), append(mb, '\n'), 0o644); err != nil {
		return err
	}

	// Swap staged directory into destDir safely (backup old directory in case rename fails).
	backupDir := fmt.Sprintf("%s.bak.%d", destDir, time.Now().UnixNano())
	hadOld := false
	if _, err := os.Stat(destDir); err == nil {
		if err := os.Rename(destDir, backupDir); err != nil {
			return fmt.Errorf("backup existing skill dir %q: %w", destDir, err)
		}
		hadOld = true
	}
	if err := os.Rename(stageDir, destDir); err != nil {
		if hadOld {
			_ = os.Rename(backupDir, destDir)
		}
		return fmt.Errorf("activate staged skill dir %q: %w", destDir, err)
	}
	cleanupStage = false
	if hadOld {
		_ = os.RemoveAll(backupDir)
	}

	return nil
}

func removeSkill(dir, id string) (bool, error) {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return false, nil
	}
	manifest, err := readInstalled(dir)
	if err != nil {
		return false, fmt.Errorf("refusing to remove unmanaged skill in %s: %w", dir, err)
	}
	index := slices.Index(manifest.Owners, id)
	if index < 0 {
		return false, nil
	}
	if len(manifest.Owners) == 1 {
		if err := checkManaged(dir); err != nil {
			return false, err
		}
		return true, os.RemoveAll(dir)
	}
	manifest.Owners = slices.Delete(manifest.Owners, index, index+1)
	manifest.Agent = manifest.Owners[0]
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return false, err
	}
	return true, atomicWriteFile(filepath.Join(dir, InstallManifestFile), append(data, '\n'))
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
		groups, err := layout(files, opts.Interface)
		if err != nil {
			return nil, err
		}
		names := make([]string, 0, len(groups))
		for name := range groups {
			if name != "blazium" {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		parts := append(slices.Clone(names), "blazium")
		for _, name := range parts {
			folder := filepath.Join(filepath.Dir(destDir), name)
			if err := ensureNoSymlinkInChain(baseRoot, folder); err != nil {
				return nil, err
			}
			if err := checkManaged(folder); err != nil {
				return nil, err
			}
		}
		for _, name := range parts {
			folder := filepath.Join(filepath.Dir(destDir), name)
			if err := ensureNoSymlinkInChain(baseRoot, folder); err != nil {
				return nil, err
			}
			var includes []string
			if name == "blazium" {
				includes = names
			}
			if err := installSkill(folder, groups[name], ag, opts, includes); err != nil {
				return nil, err
			}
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

// retiredSkillDirs lists folders an earlier CLI installed into for a client that
// now uses another one, so skill remove still finds those copies.
func retiredSkillDirs(id, scope, root string) []string {
	switch {
	case id == "kiro":
		return []string{filepath.Join(root, ".agents", "skills", "blazium")}
	case id == "devin" && scope == "global":
		return []string{filepath.Join(root, ".devin", "skills", "blazium")}
	}
	return nil
}

func removePack(root, dir, id string) (bool, error) {
	if err := ensureNoSymlinkInChain(root, dir); err != nil {
		return false, err
	}
	if manifest, err := readInstalled(dir); err == nil && slices.Contains(manifest.Owners, id) {
		for _, name := range manifest.Includes {
			folder := filepath.Join(filepath.Dir(dir), name)
			if err := ensureNoSymlinkInChain(root, folder); err != nil {
				return false, err
			}
			if _, err := removeSkill(folder, id); err != nil {
				return false, err
			}
		}
	}
	return removeSkill(dir, id)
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
		removed, err := removePack(baseRoot, destDir, ag.ID)
		if err != nil {
			return nil, err
		}
		for _, dir := range retiredSkillDirs(ag.ID, opts.Scope, baseRoot) {
			// Leave a folder that this agent's install did not create.
			if manifest, err := readInstalled(dir); err != nil || !slices.Contains(manifest.Owners, ag.ID) {
				continue
			}
			found, err := removePack(baseRoot, dir, ag.ID)
			if err != nil {
				return nil, err
			}
			removed = removed || found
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
	if err := checkScope(ag, cfgPath, opts); err != nil {
		return nil, err
	}
	if err := configureServer(ag, cfgPath, t, httpURL, opts.BlaziumCLIBin); err != nil {
		return nil, err
	}
	if _, err := sharedProfile(ag, cfgPath, opts, true); err != nil {
		return nil, err
	}

	return map[string]any{
		"ok":          true,
		"agent":       ag.ID,
		"name":        ag.Name,
		"scope":       opts.Scope,
		"transport":   t,
		"config_path": cfgPath,
		"message":     setupMessage(ag, cfgPath, t, httpURL),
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

	if err := checkScope(ag, cfgPath, opts); err != nil {
		return nil, err
	}
	if keep, err := sharedProfile(ag, cfgPath, opts, false); err != nil {
		return nil, err
	} else if keep {
		return map[string]any{"ok": true, "agent": ag.ID, "name": ag.Name, "scope": opts.Scope, "config_path": cfgPath, "removed": false, "message": "Kept the project server because another client uses it."}, nil
	}
	var removed bool
	var err error
	if ag.MCPFormat == FormatYAML {
		removed, err = editYAMLServer(cfgPath, ag.MCPRootKey, nil)
	} else if ag.MCPFormat == FormatTOML {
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
	agentPreset = strings.TrimSpace(agentPreset)
	if agentPreset == "" {
		agentPreset = "claude"
	}

	agentCmd, agentArgs := acpPresetCommand(agentPreset)
	proxyArgs := append([]string{"acp", "proxy", "--", agentCmd}, agentArgs...)

	var cfgPath string
	if ide.ID == "zed" {
		// Zed keeps both features in one settings file, including under
		// RoamingAppData on Windows. Honor explicit staging homes, too.
		profile, _ := FindAgent(ide.ID)
		cfgPath = profile.ResolveMCPConfigPath(opts.Scope, opts.ProjectDir, opts.HomeDir)
	} else if opts.Scope == "global" {
		cfgPath = filepath.Join(opts.HomeDir, filepath.FromSlash(ide.GlobalFile))
	} else {
		cfgPath = filepath.Join(opts.ProjectDir, filepath.FromSlash(ide.ProjectFile))
	}

	if err := checkConfigDestination(cfgPath, opts); err != nil {
		return nil, err
	}
	entryName := "blazium-" + strings.ToLower(agentPreset)
	entryVal := map[string]any{
		"command": opts.BlaziumCLIBin,
		"args":    proxyArgs,
	}
	if ide.ID == "zed" {
		entryVal["type"] = "custom"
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
	for _, p := range acp.BuiltinPresets() {
		if strings.EqualFold(p.Name, strings.TrimSpace(preset)) && p.Command != "" {
			return p.Command, p.Args
		}
	}
	return preset, nil
}

func isMCPConfigured(ag AgentTarget, cfgPath string) bool {
	if cfgPath == "" {
		return false
	}
	if ag.MCPFormat == FormatYAML {
		return hasYAMLServer(cfgPath, ag.MCPRootKey)
	}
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
