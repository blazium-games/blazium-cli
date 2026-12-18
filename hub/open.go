package hub

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reEditorVersion = regexp.MustCompile(`(?m)^blazium/editor_version\s*=\s*"?([^"\r\n]+)"?`)
	reConfigName    = regexp.MustCompile(`(?m)^config/name\s*=\s*"([^"]*)"`)
	reFeatures      = regexp.MustCompile(`(?m)^config/features\s*=\s*PackedStringArray\(([^)]*)\)`)
)

// ResolveProjectPath turns a path or registered project name into an absolute project dir.
func (f *File) ResolveProjectPath(pathOrName string) (string, error) {
	pathOrName = strings.TrimSpace(pathOrName)
	if pathOrName == "" {
		return "", fmt.Errorf("project path or name is required")
	}
	if abs, err := NormalizeProjectDir(pathOrName); err == nil {
		return abs, nil
	}
	if p := f.FindProject(pathOrName); p != nil {
		return NormalizeProjectDir(p.Path)
	}
	return "", fmt.Errorf("project not found: %s (need a directory with project.blazium or project.godot, or a registered name)", pathOrName)
}

// MissingEditorError is returned when a project pins an editor version that is not installed.
type MissingEditorError struct {
	RequiredVersion string
	Channel         string
}

func (e *MissingEditorError) Error() string {
	return fmt.Sprintf("project requests editor %q but it is not installed", e.RequiredVersion)
}

// ResolveEditorForProject picks an installed editor for a project.
// Order: blazium/editor_version → config/features match → default editor.
func (f *File) ResolveEditorForProject(projectPath string) (*Editor, string, error) {
	return f.ResolveEditorForProjectWithOverride(projectPath, "")
}

// ResolveEditorForProjectWithOverride resolves an editor for a project, honoring an explicit --version override first.
func (f *File) ResolveEditorForProjectWithOverride(projectPath, versionOverride string) (*Editor, string, error) {
	if ov := strings.TrimSpace(versionOverride); ov != "" {
		if ed := f.FindEditor(ov); ed != nil {
			return ed, "override", nil
		}
		return nil, "", &MissingEditorError{
			RequiredVersion: ov,
			Channel:         inferChannelFromVersion(ov),
		}
	}

	text, err := ReadProjectSettingsText(projectPath)
	if err != nil {
		return nil, "", err
	}

	raw := parseSectionSettings(text)
	if ver := firstString(raw, "blazium/editor_version"); ver != "" {
		if ed := f.FindEditor(ver); ed != nil {
			return ed, "blazium/editor_version", nil
		}
		return nil, "", &MissingEditorError{
			RequiredVersion: ver,
			Channel:         inferChannelFromVersion(ver),
		}
	}
	if m := reEditorVersion.FindStringSubmatch(text); len(m) == 2 {
		ver := strings.TrimSpace(m[1])
		if ed := f.FindEditor(ver); ed != nil {
			return ed, "blazium/editor_version", nil
		}
		return nil, "", &MissingEditorError{
			RequiredVersion: ver,
			Channel:         inferChannelFromVersion(ver),
		}
	}

	if feats := parseFeatures(text); len(feats) > 0 {
		for _, feat := range feats {
			if ed := f.matchEditorByFeature(feat); ed != nil {
				return ed, "config/features", nil
			}
		}
	}

	ed, err := f.ResolveDefault()
	if err != nil {
		return nil, "", err
	}
	return ed, "default", nil
}

func inferChannelFromVersion(ver string) string {
	low := strings.ToLower(strings.TrimSpace(ver))
	if strings.Contains(low, "nightly") {
		return ChannelNightly
	}
	if strings.Contains(low, "pre") || strings.Contains(low, "rc") || strings.Contains(low, "beta") || strings.Contains(low, "alpha") {
		return ChannelPrerelease
	}
	return ChannelRelease
}

func (f *File) matchEditorByFeature(feat string) *Editor {
	feat = strings.TrimSpace(feat)
	if feat == "" {
		return nil
	}
	for i := range f.Editors {
		v := f.Editors[i].Version
		if v == feat || strings.HasPrefix(v, feat+".") || strings.HasPrefix(v, feat+"-") {
			return &f.Editors[i]
		}
		// feature "4.3" vs editor "0.6.0" won't match — also try contains for blazium versions
		if strings.HasPrefix(feat, v) {
			return &f.Editors[i]
		}
	}
	return nil
}

func parseFeatures(text string) []string {
	m := reFeatures.FindStringSubmatch(text)
	if len(m) != 2 {
		return nil
	}
	inner := m[1]
	var out []string
	for _, part := range strings.Split(inner, ",") {
		part = strings.TrimSpace(part)
		part = strings.Trim(part, `"`)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func parseGodotSetting(text, key string) string {
	if key == "config/name" {
		if m := reConfigName.FindStringSubmatch(text); len(m) == 2 {
			return m[1]
		}
	}
	return ""
}
