package hub

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetProjectEditorVersion(t *testing.T) {
	dir := t.TempDir()
	abs, err := CreateProjectDir(dir, "PinTest")
	if err != nil {
		t.Fatalf("CreateProjectDir: %v", err)
	}

	// Set initial version pin (creates [blazium] section).
	path, err := SetProjectEditorVersion(abs, "0.6.927")
	if err != nil {
		t.Fatalf("SetProjectEditorVersion: %v", err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), `editor_version="0.6.927"`) {
		t.Fatalf("expected editor_version pin, got:\n%s", string(raw))
	}
	if !strings.Contains(string(raw), `config/name="PinTest"`) {
		t.Fatalf("expected config/name preserved, got:\n%s", string(raw))
	}

	// Update existing version pin without duplicating.
	if _, err := SetProjectEditorVersion(abs, "0.6.950"); err != nil {
		t.Fatalf("update pin: %v", err)
	}
	raw, _ = os.ReadFile(path)
	if strings.Count(string(raw), "editor_version=") != 1 || !strings.Contains(string(raw), `editor_version="0.6.950"`) {
		t.Fatalf("expected single updated pin, got:\n%s", string(raw))
	}

	// InspectProjectMetadata reads it back.
	meta := InspectProjectMetadata(abs)
	if meta.MissingDir {
		t.Fatal("expected MissingDir=false")
	}
	if meta.EditorVersion != "0.6.950" {
		t.Fatalf("got EditorVersion=%q, want 0.6.950", meta.EditorVersion)
	}
}

func TestInspectProjectMetadataMissingAndCSharpAndGit(t *testing.T) {
	missing := InspectProjectMetadata(filepath.Join(t.TempDir(), "does-not-exist"))
	if !missing.MissingDir {
		t.Fatal("expected MissingDir=true for non-existent dir")
	}

	dir := t.TempDir()
	abs, err := CreateProjectDir(dir, "CSharpGame")
	if err != nil {
		t.Fatalf("CreateProjectDir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(abs, "CSharpGame.csproj"), []byte("<Project/>"), 0o644); err != nil {
		t.Fatalf("write csproj: %v", err)
	}
	gitDir := filepath.Join(abs, ".git")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/feat/gameplay\n"), 0o644); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}

	meta := InspectProjectMetadata(abs)
	if !meta.UsesCSharp {
		t.Fatal("expected UsesCSharp=true")
	}
	if meta.GitBranch != "feat/gameplay" {
		t.Fatalf("got GitBranch=%q, want feat/gameplay", meta.GitBranch)
	}
}

func TestResolveEditorForProjectWithOverrideMissing(t *testing.T) {
	dir := t.TempDir()
	abs, err := CreateProjectDir(dir, "MissingPin")
	if err != nil {
		t.Fatalf("CreateProjectDir: %v", err)
	}
	if _, err := SetProjectEditorVersion(abs, "0.6.927"); err != nil {
		t.Fatalf("SetProjectEditorVersion: %v", err)
	}

	f := &File{
		Editors: []Editor{{Version: "0.6.900", Path: "/fake/blazium"}},
	}
	_, _, err = f.ResolveEditorForProjectWithOverride(abs, "")
	var miss *MissingEditorError
	if !errors.As(err, &miss) {
		t.Fatalf("expected MissingEditorError, got %v", err)
	}
	if miss.RequiredVersion != "0.6.927" || miss.Channel != ChannelRelease {
		t.Fatalf("unexpected MissingEditorError: %+v", miss)
	}

	// Explicit override resolves installed editor.
	ed, reason, err := f.ResolveEditorForProjectWithOverride(abs, "0.6.900")
	if err != nil {
		t.Fatalf("override failed: %v", err)
	}
	if ed.Version != "0.6.900" || reason != "override" {
		t.Fatalf("got (%s, %s), want (0.6.900, override)", ed.Version, reason)
	}
}

func TestInitGitRepoWritesGitignore(t *testing.T) {
	dir := t.TempDir()
	_, err := InitGitRepo(dir)
	if err != nil {
		t.Fatalf("InitGitRepo: %v", err)
	}
	gi, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if !strings.Contains(string(gi), ".godot/") {
		t.Fatalf("expected .godot/ in .gitignore, got:\n%s", string(gi))
	}
}
