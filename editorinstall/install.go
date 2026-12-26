package editorinstall

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// DefaultTemplatesDest returns the folder in which the editor looks for export
// templates: %APPDATA% on Windows (not %LOCALAPPDATA%, which holds its cache),
// and the data folder of the user elsewhere.
func DefaultTemplatesDest() string {
	if v := strings.TrimSpace(os.Getenv("BLAZIUM_EXPORT_TEMPLATES_DIR")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "/root"
	}
	if os.PathSeparator == '\\' {
		roaming := os.Getenv("APPDATA")
		if roaming == "" {
			roaming = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(roaming, "Blazium", "export_templates")
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "blazium", "export_templates")
}

// InstallEditorTree extracts an editor zip into destDir and returns the binary path.
func InstallEditorTree(zipPath, destDir string) (binaryPath string, err error) {
	if err := os.RemoveAll(destDir); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	if err := unzipArchive(zipPath, destDir); err != nil {
		return "", fmt.Errorf("unzip editor: %w", err)
	}
	bin, err := FindBinaryInDir(destDir)
	if err != nil {
		return "", err
	}
	return bin, nil
}

// FindBinaryInDir locates a Blazium editor binary under root.
func FindBinaryInDir(root string) (string, error) {
	var candidates []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		base := strings.ToLower(filepath.Base(path))
		if strings.HasSuffix(base, ".dll") || strings.HasSuffix(base, ".pdb") || strings.HasSuffix(base, ".so") {
			return nil
		}
		if strings.HasSuffix(base, ".exe") && strings.Contains(base, "blazium") {
			candidates = append(candidates, path)
			return nil
		}
		if strings.Contains(base, "blazium") && !strings.Contains(base, ".") {
			candidates = append(candidates, path)
			return nil
		}
		if strings.HasPrefix(base, "blazium.") || strings.HasPrefix(base, "blaziumeditor") {
			candidates = append(candidates, path)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || !info.IsDir() {
			return err
		}
		if strings.HasSuffix(strings.ToLower(info.Name()), ".app") && strings.Contains(strings.ToLower(info.Name()), "blazium") {
			candidates = append(candidates, path)
		}
		return nil
	})
	if len(candidates) == 0 {
		return "", fmt.Errorf("no editor binary found in %s", root)
	}
	best := candidates[0]
	for _, c := range candidates[1:] {
		if strings.HasSuffix(strings.ToLower(c), ".exe") {
			return c, nil
		}
		if strings.Count(filepath.Base(c), ".") < strings.Count(filepath.Base(best), ".") {
			best = c
		}
	}
	return best, nil
}

// InstallTemplatesFromTPZ extracts export template zips from a .tpz into destRoot/version/.
func InstallTemplatesFromTPZ(tpzPath, destRoot string) (string, error) {
	r, err := zip.OpenReader(tpzPath)
	if err != nil {
		return "", fmt.Errorf("open tpz: %w", err)
	}
	defer r.Close()

	version, contentsPrefix, err := readTPZVersion(r.File)
	if err != nil {
		return "", err
	}

	templateDir := filepath.Join(destRoot, version)
	if err := os.MkdirAll(templateDir, 0o755); err != nil {
		return "", fmt.Errorf("mkdir template dir: %w", err)
	}

	for _, f := range r.File {
		name := filepath.ToSlash(f.Name)
		if strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		if strings.HasSuffix(name, "/") {
			continue
		}
		base := filepath.Base(name)
		if base == "" || base == "version.txt" {
			continue
		}
		rel := name
		if contentsPrefix != "" && strings.HasPrefix(rel, contentsPrefix+"/") {
			rel = strings.TrimPrefix(rel, contentsPrefix+"/")
		}
		if rel == "" {
			continue
		}
		outPath := filepath.Join(templateDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return "", fmt.Errorf("mkdir %s: %w", filepath.Dir(outPath), err)
		}
		if err := extractZipFile(f, outPath); err != nil {
			return "", fmt.Errorf("extract %s: %w", name, err)
		}
	}

	if err := ensureTemplateAlias(destRoot, version); err != nil {
		return "", err
	}
	return version, nil
}

func readTPZVersion(files []*zip.File) (version, contentsPrefix string, err error) {
	for _, f := range files {
		if !strings.HasSuffix(filepath.ToSlash(f.Name), "version.txt") {
			continue
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return "", "", fmt.Errorf("open version.txt: %w", openErr)
		}
		data, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			return "", "", fmt.Errorf("read version.txt: %w", readErr)
		}
		version = strings.TrimSpace(string(data))
		if strings.Count(version, ".") < 2 {
			return "", "", fmt.Errorf("invalid version.txt: %q", version)
		}
		dir := filepath.ToSlash(filepath.Dir(f.Name))
		dir = strings.TrimSuffix(dir, "/")
		return version, dir, nil
	}
	return "", "", fmt.Errorf("version.txt not found in tpz")
}

// TemplateShortVersion returns the version prefix before a space.
func TemplateShortVersion(version string) string {
	if idx := strings.Index(version, " "); idx >= 0 {
		return version[:idx]
	}
	return version
}

func templateShortVersion(version string) string {
	return TemplateShortVersion(version)
}

// TemplateTarget says where the editor looks for a template from the CDN: in
// the folder of its version, and for .NET in the one that ends in ".mono". On
// the CDN, .NET templates carry ".mono" in their own name instead, and Linux
// templates are packed because they have no file extension.
func TemplateTarget(engineVersion, filename string) (version, name string) {
	version, name = engineVersion, strings.Replace(filename, ".mono", "", 1)
	if name != filename && !strings.HasSuffix(version, ".mono") {
		version += ".mono"
	}
	if strings.HasPrefix(name, "linux_") {
		name = strings.TrimSuffix(name, ".zip")
	}
	return version, name
}

// InstallTemplateFiles puts downloaded templates where the editor looks for them.
func InstallTemplateFiles(destRoot, engineVersion string, files []string) error {
	if len(files) == 0 {
		return fmt.Errorf("no template files to install")
	}
	var versions []string
	for _, src := range files {
		base := filepath.Base(src)
		if base == "" || base == "." {
			return fmt.Errorf("invalid template file path: %s", src)
		}
		version, name := TemplateTarget(engineVersion, base)
		if !slices.Contains(versions, version) {
			versions = append(versions, version)
			if err := os.MkdirAll(filepath.Join(destRoot, version), 0o755); err != nil {
				return fmt.Errorf("mkdir template dir: %w", err)
			}
		}
		install := copyFile
		if strings.HasSuffix(base, ".zip") && !strings.HasSuffix(name, ".zip") {
			install = extractOnlyFile
		}
		if err := install(src, filepath.Join(destRoot, version, name)); err != nil {
			return fmt.Errorf("install %s: %w", base, err)
		}
	}
	for _, version := range versions {
		if err := finishTemplateDir(destRoot, version); err != nil {
			return err
		}
	}
	return nil
}

func finishTemplateDir(destRoot, engineVersion string) error {
	templateDir := filepath.Join(destRoot, engineVersion)
	versionFile := filepath.Join(templateDir, "version.txt")
	if _, err := os.Stat(versionFile); os.IsNotExist(err) {
		if err := os.WriteFile(versionFile, []byte(engineVersion), 0o644); err != nil {
			return fmt.Errorf("write version.txt: %w", err)
		}
	}
	return ensureTemplateAlias(destRoot, engineVersion)
}

// extractOnlyFile unpacks an archive that holds one file.
func extractOnlyFile(src, dst string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	if len(r.File) != 1 {
		return fmt.Errorf("expected one file in the archive, found %d", len(r.File))
	}
	return extractZipFile(r.File[0], dst)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode()|0o644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func ensureTemplateAlias(destRoot, version string) error {
	short := templateShortVersion(version)
	if short == version {
		return nil
	}
	src := filepath.Join(destRoot, version)
	dst := filepath.Join(destRoot, short)
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	return copyDir(src, dst)
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

func extractZipFile(f *zip.File, dest string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode()|0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, rc)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func unzipArchive(zipPath, dest string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		name := filepath.FromSlash(f.Name)
		if strings.HasPrefix(name, "__MACOSX") {
			continue
		}
		target := filepath.Join(dest, name)
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := extractZipFile(f, target); err != nil {
			return err
		}
	}
	return nil
}
