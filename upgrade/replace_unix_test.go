//go:build !windows

package upgrade

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// writeCLI writes a small script that stands for blazium-cli.
func writeCLI(t *testing.T, path, version string, exit string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho "+version+"\nexit "+exit+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func assertInstalled(t *testing.T, path, version string, mode os.FileMode) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "echo "+version+"\n") {
		t.Fatalf("installed %q, want version %s", got, version)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != mode {
		t.Fatalf("mode is %o, want %o", info.Mode().Perm(), mode)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("leftover files: %v", entries)
	}
}

func TestReplaceCLIKeepsItExecutable(t *testing.T) {
	downloads := map[string]string{"same disk": t.TempDir()}
	if dir, err := os.MkdirTemp("/dev/shm", "blazium-cli-test-*"); err == nil {
		defer os.RemoveAll(dir)
		downloads["other disk"] = dir
	}
	for name, dir := range downloads {
		for _, old := range []os.FileMode{0o755, 0o775, 0o600} {
			dest := filepath.Join(t.TempDir(), "blazium-cli")
			writeCLI(t, dest, "1", "0", old)
			src := filepath.Join(dir, "blazium-cli.download")
			writeCLI(t, src, "2", "0", 0o600)
			sha, err := fileSHA256(src)
			if err != nil {
				t.Fatal(err)
			}
			if err := ReplaceCLI(dest, src, sha); err != nil {
				t.Fatalf("%s, old mode %o: %v", name, old, err)
			}
			assertInstalled(t, dest, "2", old|0o755)
		}
	}
}

func TestReplaceCLIKeepsTheInstalledOne(t *testing.T) {
	for name, c := range map[string]struct{ exit, sha string }{
		"does not start": {"1", ""},
		"wrong checksum": {"0", "00"},
	} {
		dest := filepath.Join(t.TempDir(), "blazium-cli")
		writeCLI(t, dest, "1", "0", 0o755)
		src := filepath.Join(t.TempDir(), "blazium-cli.download")
		writeCLI(t, src, "2", c.exit, 0o600)
		err := ReplaceCLI(dest, src, c.sha)
		if err == nil {
			t.Fatalf("%s: no error", name)
		}
		if IsPermissionError(err) {
			t.Fatalf("%s: asks for administrator rights: %v", name, err)
		}
		assertInstalled(t, dest, "1", 0o755)
	}
}

func TestReplaceExecutableDoesNotStartIt(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "crash_reporter")
	src := filepath.Join(t.TempDir(), "crash_reporter.download")
	writeCLI(t, src, "2", "1", 0o600)
	if err := ReplaceExecutable(dest, src); err != nil {
		t.Fatal(err)
	}
	assertInstalled(t, dest, "2", 0o755)
}

func TestReplaceCLIAsRootKeepsTheOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	dest := filepath.Join(t.TempDir(), "blazium-cli")
	writeCLI(t, dest, "1", "0", 0o755)
	if err := os.Chown(dest, 0, 0); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "blazium-cli.download")
	writeCLI(t, src, "2", "0", 0o600)
	if err := os.Chown(src, 1000, 1000); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceCLI(dest, src, ""); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if uid := info.Sys().(*syscall.Stat_t).Uid; uid != 0 {
		t.Fatalf("owner is %d, want 0", uid)
	}
	assertInstalled(t, dest, "2", 0o755)
}
