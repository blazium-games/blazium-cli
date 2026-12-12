package skill

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	condStartRe = regexp.MustCompile(`^\s*<!--\s*blazium:if\s+([a-zA-Z0-9_,\s-]+)\s*-->\s*$`)
	condEndRe   = regexp.MustCompile(`^\s*<!--\s*blazium:endif\s*-->\s*$`)
)

// NormalizeInterface normalizes the requested skill interface mode ("mcp", "cli", or "direct").
func NormalizeInterface(iface string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(iface)) {
	case "", "mcp", "codemode", "code-mode":
		return "mcp", nil
	case "cli":
		return "cli", nil
	case "direct", "http":
		return "direct", nil
	default:
		return "", fmt.Errorf("validation: unknown interface %q (use mcp, cli, or direct)", iface)
	}
}

// RenderConditionalMarkdown evaluates `<!-- blazium:if mcp|cli|direct -->` blocks in markdown content,
// keeping only blocks whose condition includes targetInterface and stripping the marker comments.
func RenderConditionalMarkdown(content, targetInterface string) string {
	target := strings.ToLower(strings.TrimSpace(targetInterface))
	if target == "" {
		target = "mcp"
	}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var out []string
	var stack []bool

	isActive := func() bool {
		for _, ok := range stack {
			if !ok {
				return false
			}
		}
		return true
	}

	for _, line := range lines {
		if m := condStartRe.FindStringSubmatch(line); m != nil {
			matched := false
			for _, tok := range strings.Split(m[1], ",") {
				if strings.EqualFold(strings.TrimSpace(tok), target) {
					matched = true
					break
				}
			}
			stack = append(stack, matched)
			continue
		}
		if condEndRe.MatchString(line) {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if isActive() {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// CollectSkillFiles returns a map of relative-slash-path -> rendered file bytes for installation.
// If sourceDir is non-empty and exists, it renders all files from sourceDir; otherwise it emits
// the built-in Blazium agent skill bundle rendered for iface.
func CollectSkillFiles(sourceDir, iface string) (map[string][]byte, error) {
	normIface, err := NormalizeInterface(iface)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(sourceDir) != "" {
		info, err := os.Stat(sourceDir)
		if err != nil {
			return nil, fmt.Errorf("validation: skill source %q not accessible: %w", sourceDir, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("validation: skill source %q must be a directory", sourceDir)
		}
		files := make(map[string][]byte)
		err = filepath.WalkDir(sourceDir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				name := d.Name()
				if name == ".git" || name == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			// Never copy symlinks from untrusted source trees.
			if d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			rel, err := filepath.Rel(sourceDir, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if strings.HasSuffix(strings.ToLower(rel), ".md") {
				data = []byte(RenderConditionalMarkdown(string(data), normIface))
			}
			files[rel] = data
			return nil
		})
		if err != nil {
			return nil, err
		}
		if len(files) > 0 {
			return files, nil
		}
	}

	return map[string][]byte{
		"SKILL.md": []byte(RenderConditionalMarkdown(defaultSkillTemplate, normIface)),
	}, nil
}

const defaultSkillTemplate = `---
name: blazium
description: Author, inspect, debug, and verify Blazium Engine projects using Blazium MCP, Code-Mode, and CLI tools.
---

# Blazium Engine AI Workflow

<!-- blazium:if mcp -->
## Code-Mode MCP Interface

Use the 3 Blazium Code-Mode MCP tools exposed by ` + "`blazium-cli mcp`" + `:

1. ` + "`blazium_search`" + ` — discover tools by keyword or namespace (` + "`debug`" + `, ` + "`scene`" + `, ` + "`node`" + `, ` + "`spriteframes`" + `, ` + "`tilemap`" + `, ` + "`shader`" + `).
2. ` + "`blazium_inspect`" + ` — read exact JSON input schemas and JS signatures (` + "`blazium.<ns>.<method>(args)`" + `).
3. ` + "`blazium_execute`" + ` — compose multi-step editor queries and edits in JavaScript with automatic image handle attachment.
<!-- blazium:endif -->

<!-- blazium:if cli -->
## Blazium CLI Interface

Drive running Blazium Editors directly from the terminal:

- ` + "`blazium-cli doctor --json`" + ` — check editors, MCP/ACP wiring, and skill drift.
- ` + "`blazium-cli api search <query>`" + ` / ` + "`blazium-cli api inspect <tool>`" + ` — discover tool schemas.
- ` + "`blazium-cli js 'return blazium.editor.state();'`" + ` — run Code-Mode scripts from the shell.
- ` + "`blazium-cli remote logs --follow`" + ` — stream editor NDJSON logs.
<!-- blazium:endif -->

<!-- blazium:if direct -->
## Direct Editor JustAMCP HTTP Interface

Connect directly to the Blazium Editor JustAMCP Streamable HTTP server (` + "`http://127.0.0.1:6506/mcp`" + `):

- Use ` + "`batch_execute`" + ` with ` + "`dry_run: true`" + ` to pre-validate multi-step scene edits before committing.
- Use ` + "`validate_shader`" + ` / ` + "`create_shader`" + ` / ` + "`edit_shader`" + ` for compile-before-write validation.
- Use ` + "`debug_*`" + ` tools for breakpoints, stepping, stack frames, and variable inspection.
<!-- blazium:endif -->
`
