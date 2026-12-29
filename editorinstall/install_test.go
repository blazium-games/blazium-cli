package editorinstall

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blazium-games/blazium-cli/internal/ziptest"
)

func TestInstallTemplatesFromTPZ(t *testing.T) {
	dir := t.TempDir()
	tpz := filepath.Join(dir, "templates.tpz")
	destRoot := filepath.Join(dir, "export_templates")

	if err := writeFixtureTPZ(tpz, map[string][]byte{
		"version.txt":                []byte("0.6.707 stable"),
		"web_nothreads_release.zip":  []byte("web"),
		"linux_release.x86_64.zip":   []byte("linux"),
		"windows_release.x86_64.zip": []byte("win"),
	}); err != nil {
		t.Fatal(err)
	}

	version, err := InstallTemplatesFromTPZ(tpz, destRoot)
	if err != nil {
		t.Fatal(err)
	}
	if version != "0.6.707 stable" {
		t.Fatalf("version %q", version)
	}
	for _, name := range []string{
		"0.6.707 stable/web_nothreads_release.zip",
		"0.6.707 stable/linux_release.x86_64.zip",
		"0.6.707/web_nothreads_release.zip",
	} {
		if _, err := os.Stat(filepath.Join(destRoot, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
}

func TestInstallEditorTree(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "editor.zip")
	destDir := filepath.Join(dir, "0.6.707")

	binDir := filepath.Join(dir, "extract", "Blazium_v0.6.707_linux.x86_64")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(binDir, "blazium.linuxbsd.editor.x86_64")
	if err := os.WriteFile(binPath, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := createZip(zipPath, map[string]string{
		"Blazium_v0.6.707_linux.x86_64/blazium.linuxbsd.editor.x86_64": binPath,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := InstallEditorTree(zipPath, destDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("binary missing: %v", err)
	}
}

func TestTemplateShortVersion(t *testing.T) {
	if got := TemplateShortVersion("0.6.707.stable.custom"); got != "0.6.707.stable.custom" {
		t.Fatalf("got %q", got)
	}
	if got := TemplateShortVersion("0.6.707 stable custom"); got != "0.6.707" {
		t.Fatalf("got %q want 0.6.707", got)
	}
}

func TestInstallTemplateFilesAlias(t *testing.T) {
	dir := t.TempDir()
	destRoot := filepath.Join(dir, "export_templates")
	src := filepath.Join(dir, "linux_release.x86_64.zip")
	if err := writeFixtureTPZ(src, map[string][]byte{"linux_release.x86_64": []byte("linux")}); err != nil {
		t.Fatal(err)
	}
	if err := InstallTemplateFiles(destRoot, "0.6.707 stable (4.3.2.stable.custom_build).abc123", []string{src}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(destRoot, "0.6.707/linux_release.x86_64")); err != nil {
		t.Fatal(err)
	}
}

// The editor finds only templates with its own names, in the folder of its version.
func TestInstallTemplateFilesNames(t *testing.T) {
	dir := t.TempDir()
	want := map[string]string{
		"linux_release.x86_64.zip":        "0.9.142.release/linux_release.x86_64",
		"linux_release.x86_64.mono.zip":   "0.9.142.release.mono/linux_release.x86_64",
		"windows_release_x86_64.exe":      "0.9.142.release/windows_release_x86_64.exe",
		"windows_release_x86_64.mono.exe": "0.9.142.release.mono/windows_release_x86_64.exe",
		"android_release.apk.mono":        "0.9.142.release.mono/android_release.apk",
		"web_release.zip":                 "0.9.142.release/web_release.zip",
		"macos.mono.zip":                  "0.9.142.release.mono/macos.zip",
	}
	var files []string
	for name := range want {
		src := filepath.Join(dir, name)
		if err := writeFixtureTPZ(src, map[string][]byte{"linux_release.x86_64": []byte(name)}); err != nil {
			t.Fatal(err)
		}
		files = append(files, src)
	}
	root := filepath.Join(dir, "export_templates")
	if err := InstallTemplateFiles(root, "0.9.142.release", files); err != nil {
		t.Fatal(err)
	}
	for name, path := range want {
		got, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(name, "linux_") && string(got) != name {
			t.Errorf("%s is still packed", path)
		}
	}
	for dir, version := range map[string]string{"0.9.142.release": "0.9.142.release", "0.9.142.release.mono": "0.9.142.release.mono"} {
		if got, _ := os.ReadFile(filepath.Join(root, dir, "version.txt")); string(got) != version {
			t.Errorf("version.txt in %s says %q", dir, got)
		}
	}

	two := filepath.Join(dir, "linux_debug.x86_64.zip")
	if err := writeFixtureTPZ(two, map[string][]byte{"a": nil, "b": nil}); err != nil {
		t.Fatal(err)
	}
	if err := InstallTemplateFiles(root, "0.9.142.release", []string{two}); err == nil {
		t.Error("an archive with two files was installed as a template")
	}
}

func writeFixtureTPZ(path string, files map[string][]byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	for name, data := range files {
		entry, err := w.Create(name)
		if err != nil {
			_ = w.Close()
			_ = f.Close()
			return err
		}
		if _, err := entry.Write(data); err != nil {
			_ = w.Close()
			_ = f.Close()
			return err
		}
	}
	if err := w.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func createZip(zipPath string, src map[string]string) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	for name, srcPath := range src {
		data, err := os.ReadFile(srcPath)
		if err != nil {
			_ = w.Close()
			_ = f.Close()
			return err
		}
		entry, err := w.Create(name)
		if err != nil {
			_ = w.Close()
			_ = f.Close()
			return err
		}
		if _, err := entry.Write(data); err != nil {
			_ = w.Close()
			_ = f.Close()
			return err
		}
	}
	if err := w.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func TestTemplatesGoWhereTheEditorLooks(t *testing.T) {
	data := t.TempDir()
	t.Setenv("BLAZIUM_EXPORT_TEMPLATES_DIR", "")
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("APPDATA", data)
	t.Setenv("XDG_DATA_HOME", data)
	name := "blazium"
	if os.PathSeparator == '\\' {
		name = "Blazium"
	}
	if got, want := DefaultTemplatesDest(), filepath.Join(data, name, "export_templates"); got != want {
		t.Fatalf("templates go to %q, the editor looks in %q", got, want)
	}
}

// Every archive is tried as an editor and as a template bundle. The reasons are checked in safezip.
func TestOddArchivesStayInTheirFolder(t *testing.T) {
	for _, c := range ziptest.Cases() {
		t.Run(c.Name, func(t *testing.T) {
			dir := t.TempDir()
			root := filepath.Join(dir, "root")
			editor, archive := filepath.Join(root, "editor"), filepath.Join(dir, "test.zip")
			if err := os.MkdirAll(editor, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(editor, "before.txt"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			ziptest.Write(t, archive, append([]ziptest.Entry{{Name: "blazium.exe"}}, c.Entries...))
			if _, err := InstallEditorTree(archive, editor); (err == nil) != (c.Reason == "") {
				t.Errorf("editor: %v", err)
			}
			_, err := os.Stat(filepath.Join(editor, "before.txt"))
			if kept := err == nil; kept != (c.Reason != "" && c.Reason != "damaged") {
				t.Errorf("the installed editor was kept: %v", kept)
			}
			ziptest.Write(t, archive, append([]ziptest.Entry{{Name: "templates/version.txt", Body: "1.2.3"}}, c.Entries...))
			if _, err := InstallTemplatesFromTPZ(archive, filepath.Join(root, "templates")); (err == nil) != (c.Reason == "") {
				t.Errorf("templates: %v", err)
			}
			if out := append(ziptest.Outside(t, dir, "root", "test.zip"), ziptest.Outside(t, root, "editor", "templates")...); len(out) > 0 {
				t.Errorf("written outside the folder: %v", out)
			}
			if out := ziptest.Outside(t, filepath.Join(root, "templates"), "1.2.3"); len(out) > 0 {
				t.Errorf("written outside the version folder: %v", out)
			}
		})
	}
}

func TestTemplateVersionIsOneFolder(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "test.zip")
	for _, version := range []string{"../../1.2.3", `..\1.2.3`, "/1.2.3", "a/1.2.3"} {
		ziptest.Write(t, archive, []ziptest.Entry{{Name: "templates/version.txt", Body: version}, {Name: "templates/a.txt"}})
		if _, err := InstallTemplatesFromTPZ(archive, filepath.Join(dir, "in", "templates")); err == nil {
			t.Errorf("version %q was accepted", version)
		}
	}
	if out := ziptest.Outside(t, dir, "test.zip"); len(out) > 0 {
		t.Errorf("written: %v", out)
	}
}
