package acp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PermissionPolicy controls how headless ACP clients and proxies evaluate permission requests.
type PermissionPolicy string

const (
	PolicyAutoSafe PermissionPolicy = "auto-safe"
	PolicyAutoAll  PermissionPolicy = "auto-all"
	PolicyReadOnly PermissionPolicy = "read-only"
	PolicyDenyAll  PermissionPolicy = "deny-all"
)

// ParsePermissionPolicy normalizes user-supplied policy names.
func ParsePermissionPolicy(s string) (PermissionPolicy, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto-safe", "safe":
		return PolicyAutoSafe, nil
	case "auto-all", "all", "allow-all":
		return PolicyAutoAll, nil
	case "read-only", "readonly", "verify":
		return PolicyReadOnly, nil
	case "deny-all", "deny":
		return PolicyDenyAll, nil
	default:
		return "", fmt.Errorf("validation: unknown permission policy %q (use auto-safe, auto-all, read-only, or deny-all)", s)
	}
}

// ResolveConfinedPath canonicalizes targetPath (handling symlinks even on missing leaf files)
// and guarantees it remains strictly inside workspaceRoot.
func ResolveConfinedPath(workspaceRoot, targetPath string) (string, error) {
	if strings.TrimSpace(workspaceRoot) == "" {
		return "", fmt.Errorf("validation: workspace root must not be empty")
	}
	if strings.TrimSpace(targetPath) == "" {
		return "", fmt.Errorf("validation: target path must not be empty")
	}

	absRoot, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", fmt.Errorf("validation: invalid workspace root: %w", err)
	}
	realRoot, err := evalSymlinksAllowMissing(absRoot)
	if err != nil {
		return "", fmt.Errorf("validation: cannot resolve workspace root: %w", err)
	}

	var candidate string
	if filepath.IsAbs(targetPath) {
		candidate = filepath.Clean(targetPath)
	} else {
		candidate = filepath.Join(realRoot, targetPath)
	}
	realTarget, err := evalSymlinksAllowMissing(candidate)
	if err != nil {
		return "", fmt.Errorf("validation: cannot resolve path %q: %w", targetPath, err)
	}

	rel, err := filepath.Rel(realRoot, realTarget)
	if err != nil {
		return "", fmt.Errorf("denied: path %q escapes workspace root", targetPath)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("denied: path %q escapes workspace root %q", targetPath, realRoot)
	}
	return realTarget, nil
}

// evalSymlinksAllowMissing resolves symlinks for existing prefixes while preserving
// not-yet-created trailing path segments so symlink-based write escapes fail cleanly.
func evalSymlinksAllowMissing(p string) (string, error) {
	cleaned := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		return resolved, nil
	}
	// Walk upward until an existing ancestor is found.
	var suffix []string
	cur := cleaned
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return cleaned, nil
		}
		suffix = append([]string{filepath.Base(cur)}, suffix...)
		cur = parent
		if _, err := os.Lstat(cur); err == nil {
			base, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", err
			}
			parts := append([]string{base}, suffix...)
			return filepath.Join(parts...), nil
		}
	}
}

// IsHighRiskPath reports whether a workspace-relative path targets sensitive
// configuration, hooks, or executable editor metadata.
func IsHighRiskPath(workspaceRoot, resolvedPath string) bool {
	absRoot, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return true
	}
	if r, err := evalSymlinksAllowMissing(absRoot); err == nil {
		absRoot = r
	}
	rel, err := filepath.Rel(absRoot, resolvedPath)
	if err != nil {
		return true
	}
	norm := strings.ToLower(filepath.ToSlash(rel))
	norm = strings.TrimPrefix(norm, "./")

	highRiskExact := []string{
		".mcp.json",
		"mcp.json",
		"project.godot",
		"export_presets.cfg",
		".env",
		".env.local",
		".cursor/mcp.json",
		".vscode/settings.json",
		".vscode/tasks.json",
		".zed/settings.json",
	}
	for _, exact := range highRiskExact {
		if norm == exact {
			return true
		}
	}
	highRiskPrefixes := []string{
		".git/",
		".github/workflows/",
		".cursor/hooks",
		".claude/",
	}
	for _, pref := range highRiskPrefixes {
		if strings.HasPrefix(norm, pref) {
			return true
		}
	}
	return false
}

// IsDangerousEnvKey reports whether an environment variable could hijack dynamic
// loading, interpreter startup, or shell execution in child processes.
func IsDangerousEnvKey(key string) bool {
	k := strings.ToUpper(strings.TrimSpace(key))
	if k == "" {
		return true
	}
	if strings.HasPrefix(k, "LD_") || strings.HasPrefix(k, "DYLD_") {
		return true
	}
	switch k {
	case "NODE_OPTIONS", "PYTHONPATH", "PYTHONSTARTUP", "BASH_ENV", "ENV",
		"PROMPT_COMMAND", "GCONV_PATH", "PERL5OPT", "RUBYOPT",
		"JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS", "DOTNET_STARTUP_HOOKS",
		"ZDOTDIR", "IFS", "CDPATH", "GLOBIGNORE", "SHELLOPTS", "BASHOPTS":
		return true
	}
	return false
}

// FilterEnv builds a sanitized child-process environment by stripping dangerous keys
// from baseEnv and merging only safe entries from overrides.
func FilterEnv(baseEnv []string, overrides map[string]string) []string {
	merged := make(map[string]string, len(baseEnv)+len(overrides))
	for _, entry := range baseEnv {
		idx := strings.IndexByte(entry, '=')
		if idx <= 0 {
			continue
		}
		k := entry[:idx]
		v := entry[idx+1:]
		if IsDangerousEnvKey(k) {
			continue
		}
		merged[k] = v
	}
	for k, v := range overrides {
		if IsDangerousEnvKey(k) {
			continue
		}
		merged[k] = v
	}
	out := make([]string, 0, len(merged))
	for k, v := range merged {
		out = append(out, k+"="+v)
	}
	return out
}

// TruncateUTF8Tail trims s from the beginning so its byte length does not exceed
// maxBytes, advancing to a valid UTF-8 rune boundary.
func TruncateUTF8Tail(s string, maxBytes int64) (string, bool) {
	if maxBytes <= 0 || int64(len(s)) <= maxBytes {
		return s, false
	}
	start := len(s) - int(maxBytes)
	// Advance past any UTF-8 continuation bytes (10xxxxxx).
	for start < len(s) && (s[start]&0xC0) == 0x80 {
		start++
	}
	return s[start:], true
}
