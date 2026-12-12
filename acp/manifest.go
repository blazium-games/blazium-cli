package acp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	acpsdk "github.com/coder/acp-go-sdk"
)

// ManifestMode defines an ACP session mode exposed by Blazium ACP proxies.
type ManifestMode struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	ReadOnly     bool   `json:"read_only,omitempty"`
	SystemPrompt string `json:"system_prompt,omitempty"`
}

// ManifestCommand defines an ACP slash command exposed to ACP clients.
type ManifestCommand struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputHint   string `json:"input_hint,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
}

// Manifest describes modes, slash commands, and agent presets loaded from acp/manifest.json.
type Manifest struct {
	Version  string            `json:"version"`
	Modes    []ManifestMode    `json:"modes"`
	Commands []ManifestCommand `json:"commands"`
}

// DefaultManifest provides built-in Blazium ACP modes and slash commands when no external manifest is found.
func DefaultManifest() Manifest {
	return Manifest{
		Version: "1.0.0",
		Modes: []ManifestMode{
			{ID: "code", Name: "Code", Description: "Full Blazium implementation mode with editor MCP tools, file edits, and verification"},
			{ID: "architect", Name: "Architect", Description: "Design and plan scenes, scripts, shaders, and architecture before editing"},
			{ID: "ask", Name: "Ask", Description: "Answer questions and inspect the Blazium project without unnecessary changes", ReadOnly: true},
			{ID: "verify", Name: "Verify", Description: "Read-only verification, diagnostics, scene validation, and debugger inspection", ReadOnly: true},
			{ID: "readonly", Name: "Read-Only", Description: "Strict read-only exploration mode; blocks file writes and destructive tools", ReadOnly: true},
		},
		Commands: []ManifestCommand{
			{Name: "start", Description: "Inspect the current Blazium project, open scene, and editor health", Prompt: "Use Blazium MCP to inspect editor_state, the active scene tree, and any recent errors, then summarize current project status."},
			{Name: "help", Description: "List available Blazium ACP modes, slash commands, and MCP namespaces", Prompt: "Summarize the available Blazium ACP modes, slash commands, and blazium_search namespaces for this project."},
			{Name: "setup-blazium", Description: "Check Blazium CLI, MCP, ACP, and AI skills configuration", Prompt: "Run blazium-cli doctor --json and report any missing editors, MCP wiring, or skill drift."},
			{Name: "agent/scene", Description: "Focus on Blazium scene tree, nodes, physics, UI, and tilemaps", InputHint: "<scene task>", Prompt: "Act as the Blazium Scene specialist using blazium_search/blazium_execute and batch_execute with dry_run pre-validation."},
			{Name: "agent/script", Description: "Focus on GDScript authoring, script outlines, and debugging", InputHint: "<script task>", Prompt: "Act as the Blazium GDScript specialist using script_outline, editor debugger breakpoints, and headless validation."},
			{Name: "agent/shader", Description: "Focus on .gdshader and VisualShader authoring with compile-before-write", InputHint: "<shader task>", Prompt: "Act as the Blazium Shader specialist using validate_shader, create_shader/edit_shader, and visual_shader_edit."},
			{Name: "agent/verify", Description: "Run read-only project verification and playtest diagnostics", InputHint: "<target>", Prompt: "Run a read-only Blazium verification pass: inspect editor errors, validate shaders, check scene structure, and report findings."},
			{Name: "agent/debug", Description: "Attach to the editor debugger, set breakpoints, step, and inspect frames", InputHint: "<debug target>", Prompt: "Use the Blazium debug_* tools (debug_status, debug_breakpoint_set, debug_stack, debug_frame_vars) to diagnose the issue."},
		},
	}
}

// LoadManifest searches manifestPath, then <cwd>/acp/manifest.json, then falls back to DefaultManifest.
func LoadManifest(manifestPath, cwd string) Manifest {
	candidates := []string{}
	if strings.TrimSpace(manifestPath) != "" {
		candidates = append(candidates, manifestPath)
	}
	if strings.TrimSpace(cwd) != "" {
		candidates = append(candidates,
			filepath.Join(cwd, "acp", "manifest.json"),
			filepath.Join(cwd, ".blazium", "acp-manifest.json"),
		)
	}
	for _, p := range candidates {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var m Manifest
		if err := json.Unmarshal(b, &m); err == nil && (len(m.Modes) > 0 || len(m.Commands) > 0) {
			return m
		}
	}
	return DefaultManifest()
}

// IsReadOnlyMode reports whether modeID is marked read-only in the manifest.
func (m Manifest) IsReadOnlyMode(modeID string) bool {
	id := strings.ToLower(strings.TrimSpace(modeID))
	if id == "readonly" || id == "read-only" || id == "verify" {
		return true
	}
	for _, mode := range m.Modes {
		if strings.EqualFold(mode.ID, id) {
			return mode.ReadOnly
		}
	}
	return false
}

// ToACPAvailableCommands converts manifest commands to ACP SDK AvailableCommand entries.
func (m Manifest) ToACPAvailableCommands() []acpsdk.AvailableCommand {
	out := make([]acpsdk.AvailableCommand, 0, len(m.Commands))
	for _, c := range m.Commands {
		ac := acpsdk.AvailableCommand{
			Name:        c.Name,
			Description: c.Description,
		}
		if c.InputHint != "" {
			ac.Input = &acpsdk.AvailableCommandInput{
				Unstructured: &acpsdk.UnstructuredCommandInput{
					Hint: c.InputHint,
				},
			}
		}
		out = append(out, ac)
	}
	return out
}

// ExpandSlashCommand expands a leading `/command [args]` block if it matches the manifest.
func (m Manifest) ExpandSlashCommand(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, "/") {
		return text, false
	}
	rest := trimmed[1:]
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return text, false
	}
	cmdName := fields[0]
	argTail := strings.TrimSpace(strings.TrimPrefix(rest, cmdName))
	for _, c := range m.Commands {
		if strings.EqualFold(c.Name, cmdName) {
			if c.Prompt == "" {
				return text, false
			}
			if argTail != "" {
				return c.Prompt + "\n\nUser request: " + argTail, true
			}
			return c.Prompt, true
		}
	}
	return text, false
}

// ToACPSessionModes converts manifest modes into an ACP SessionModeState.
func (m Manifest) ToACPSessionModes(currentMode string) *acpsdk.SessionModeState {
	if len(m.Modes) == 0 {
		return nil
	}
	if currentMode == "" {
		currentMode = m.Modes[0].ID
	}
	avail := make([]acpsdk.SessionMode, 0, len(m.Modes))
	for _, mode := range m.Modes {
		desc := mode.Description
		avail = append(avail, acpsdk.SessionMode{
			Id:          acpsdk.SessionModeId(mode.ID),
			Name:        mode.Name,
			Description: &desc,
		})
	}
	return &acpsdk.SessionModeState{
		CurrentModeId:  acpsdk.SessionModeId(currentMode),
		AvailableModes: avail,
	}
}
