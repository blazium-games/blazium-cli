package hub

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	ProjectFileBlazium = "project.blazium"
	ProjectFileGodot   = "project.godot"
)

// ProjectSettingsFile returns project.blazium or project.godot in dir (prefer blazium).
func ProjectSettingsFile(dir string) string {
	for _, name := range []string{ProjectFileBlazium, ProjectFileGodot} {
		st, err := os.Stat(filepath.Join(dir, name))
		if err == nil && !st.IsDir() {
			return name
		}
	}
	return ""
}

// ReadProjectSettingsText reads the preferred project settings file in dir.
func ReadProjectSettingsText(dir string) (string, error) {
	name := ProjectSettingsFile(dir)
	if name == "" {
		return "", fmt.Errorf("missing project.blazium or project.godot in %s", dir)
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", name, err)
	}
	return string(data), nil
}

// FindProject returns a project by absolute path or name (case-insensitive).
func (f *File) FindProject(pathOrName string) *Project {
	want := strings.TrimSpace(pathOrName)
	if want == "" {
		return nil
	}
	abs, absErr := filepath.Abs(want)
	for i := range f.Projects {
		p := &f.Projects[i]
		if absErr == nil && samePath(p.Path, abs) {
			return p
		}
		if strings.EqualFold(p.Name, want) {
			return p
		}
	}
	return nil
}

// AddProject registers a project directory that contains project.blazium or project.godot.
func (f *File) AddProject(path string) (Project, error) {
	abs, err := NormalizeProjectDir(path)
	if err != nil {
		return Project{}, err
	}
	name := projectDisplayName(abs)
	for i := range f.Projects {
		if samePath(f.Projects[i].Path, abs) {
			f.Projects[i].Name = name
			return f.Projects[i], nil
		}
	}
	p := Project{Path: abs, Name: name}
	f.Projects = append(f.Projects, p)
	return p, nil
}

// RemoveProject removes a project by path or name.
func (f *File) RemoveProject(pathOrName string) error {
	p := f.FindProject(pathOrName)
	if p == nil {
		return fmt.Errorf("project %q is not registered", pathOrName)
	}
	for i := range f.Projects {
		if samePath(f.Projects[i].Path, p.Path) {
			f.Projects = append(f.Projects[:i], f.Projects[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("project %q is not registered", pathOrName)
}

// TouchProjectLastOpened updates last_opened and ensures the project is registered.
func (f *File) TouchProjectLastOpened(path string) error {
	p, err := f.AddProject(path)
	if err != nil {
		return err
	}
	for i := range f.Projects {
		if samePath(f.Projects[i].Path, p.Path) {
			f.Projects[i].LastOpened = NowRFC3339()
			return nil
		}
	}
	return nil
}

// IsProjectSettingsFile reports whether name is project.blazium or project.godot.
func IsProjectSettingsFile(name string) bool {
	base := filepath.Base(name)
	return base == ProjectFileBlazium || base == ProjectFileGodot
}

// NormalizeProjectDir accepts a project folder or a project.blazium/project.godot file.
func NormalizeProjectDir(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		if !IsProjectSettingsFile(abs) {
			return "", fmt.Errorf("not a directory: %s", path)
		}
		abs = filepath.Dir(abs)
	}
	if err := ValidateProjectDir(abs); err != nil {
		return "", err
	}
	return abs, nil
}

// ValidateProjectDir ensures path is a directory containing project.blazium or project.godot.
// CreateProjectDir writes a minimal project.blazium in dir. Fails if a project file already exists.
func CreateProjectDir(dir, name string) (string, error) {
	abs, err := filepath.Abs(strings.TrimSpace(dir))
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(abs); err == nil && !st.IsDir() {
		return "", fmt.Errorf("not a directory: %s", dir)
	}
	if ProjectSettingsFile(abs) != "" {
		return "", fmt.Errorf("already a project: %s", abs)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = filepath.Base(abs)
	}
	name = strings.ReplaceAll(name, `"`, "")
	body := fmt.Sprintf("; Engine configuration file.\nconfig_version=5\n\n[application]\n\nconfig/name=\"%s\"\nconfig/features=PackedStringArray(\"4.5\", \"Forward Plus\")\n\n[rendering]\n\nrenderer/rendering_method=\"forward_plus\"\n", name)
	if err := os.WriteFile(filepath.Join(abs, ProjectFileBlazium), []byte(body), 0o644); err != nil {
		return "", err
	}
	return abs, nil
}

func ValidateProjectDir(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("not a directory: %s", path)
	}
	if ProjectSettingsFile(path) == "" {
		return fmt.Errorf("missing project.blazium or project.godot in %s", path)
	}
	return nil
}

func projectDisplayName(abs string) string {
	text, err := ReadProjectSettingsText(abs)
	if err == nil {
		if name := parseGodotSetting(text, "config/name"); name != "" {
			return strings.Trim(name, `"`)
		}
	}
	return filepath.Base(abs)
}

func samePath(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if runtimeEqualFoldPaths() {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func runtimeEqualFoldPaths() bool {
	return filepath.Separator == '\\'
}

// ProjectMetadata captures on-disk inspection data for a registered project.
type ProjectMetadata struct {
	MissingDir    bool
	EditorVersion string
	GitBranch     string
	UsesCSharp    bool
}

// InspectProjectMetadata inspects a project folder without failing if the folder is missing.
func InspectProjectMetadata(dir string) ProjectMetadata {
	meta := ProjectMetadata{}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() || ProjectSettingsFile(dir) == "" {
		meta.MissingDir = true
		return meta
	}
	if text, err := ReadProjectSettingsText(dir); err == nil {
		raw := parseSectionSettings(text)
		if v := firstString(raw, "blazium/editor_version"); v != "" {
			meta.EditorVersion = v
		} else if m := reEditorVersion.FindStringSubmatch(text); len(m) == 2 {
			meta.EditorVersion = strings.TrimSpace(m[1])
		}
	}
	meta.GitBranch = readGitBranch(dir)
	meta.UsesCSharp = hasCSharpProject(dir)
	return meta
}

func readGitBranch(dir string) string {
	headPath := filepath.Join(dir, ".git", "HEAD")
	data, err := os.ReadFile(headPath)
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(string(data))
	const prefix = "ref: refs/heads/"
	if strings.HasPrefix(line, prefix) {
		return strings.TrimPrefix(line, prefix)
	}
	if len(line) >= 7 {
		return line[:7]
	}
	return line
}

func hasCSharpProject(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".csproj") {
			return true
		}
	}
	return false
}

// SetProjectEditorVersion writes or updates blazium/editor_version in project.blazium or project.godot
// without clobbering any other keys or sections. Passing an empty version removes the pin.
func SetProjectEditorVersion(projectDir, version string) (string, error) {
	abs, err := NormalizeProjectDir(projectDir)
	if err != nil {
		return "", err
	}
	fileName := ProjectSettingsFile(abs)
	if fileName == "" {
		return "", fmt.Errorf("missing project.blazium or project.godot in %s", abs)
	}
	fullPath := filepath.Join(abs, fileName)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return "", err
	}
	ver := strings.TrimSpace(strings.ReplaceAll(version, `"`, ""))
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")

	var out []string
	section := ""
	inBlazium := false
	foundBlaziumSection := false
	written := false

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if m := reSection.FindStringSubmatch(trim); len(m) == 2 {
			if inBlazium && !written && ver != "" {
				out = append(out, fmt.Sprintf(`editor_version="%s"`, ver))
				written = true
			}
			section = m[1]
			inBlazium = (section == "blazium")
			if inBlazium {
				foundBlaziumSection = true
			}
			out = append(out, line)
			continue
		}
		if strings.HasPrefix(trim, "blazium/editor_version") && strings.Contains(trim, "=") {
			if ver != "" && !written {
				out = append(out, fmt.Sprintf(`blazium/editor_version="%s"`, ver))
				written = true
			}
			continue
		}
		if inBlazium && strings.HasPrefix(trim, "editor_version") && strings.Contains(trim, "=") {
			if ver != "" && !written {
				out = append(out, fmt.Sprintf(`editor_version="%s"`, ver))
				written = true
			}
			continue
		}
		out = append(out, line)
	}

	if ver != "" && !written {
		if foundBlaziumSection {
			out = append(out, fmt.Sprintf(`editor_version="%s"`, ver))
		} else {
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
				out = append(out, "")
			}
			out = append(out, "[blazium]", "", fmt.Sprintf(`editor_version="%s"`, ver))
		}
	}

	result := strings.Join(out, "\n")
	if !strings.HasSuffix(result, "\n") {
		result += "\n"
	}
	if err := os.WriteFile(fullPath, []byte(result), 0o644); err != nil {
		return "", err
	}
	return fullPath, nil
}

const defaultBlaziumGitignore = `# Blazium / Godot 4+ ignores
.godot/
.blazium/
*.translation
export_presets.cfg
export.cfg
*.tmp
*.log
.DS_Store
Thumbs.db
`

// InitGitRepo writes a standard Blazium .gitignore and runs `git init` if git is on PATH.
// Returns (true, nil) if git init succeeded, (false, nil) if git is not installed.
func InitGitRepo(dir string) (bool, error) {
	giPath := filepath.Join(dir, ".gitignore")
	if _, err := os.Stat(giPath); os.IsNotExist(err) {
		if err := os.WriteFile(giPath, []byte(defaultBlaziumGitignore), 0o644); err != nil {
			return false, fmt.Errorf("write .gitignore: %w", err)
		}
	}
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return false, nil
	}
	cmd := exec.Command(gitBin, "init")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return false, fmt.Errorf("git init: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return true, nil
}
