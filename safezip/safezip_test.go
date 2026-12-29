package safezip

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blazium-games/blazium-cli/internal/ziptest"
)

// unpack checks an archive and writes it to <dir>/in.
func unpack(t *testing.T, dir string, entries []ziptest.Entry, lim Limits) error {
	t.Helper()
	path, dest := filepath.Join(dir, "test.zip"), filepath.Join(dir, "in")
	ziptest.Write(t, path, entries)
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer r.Close()
	checked, err := Check(r.File, dest, lim)
	for _, e := range checked {
		if err := e.Write(dest, 0o644); err != nil {
			return err
		}
	}
	return err
}

func TestArchivesThatAreRefused(t *testing.T) {
	for _, c := range ziptest.Cases() {
		t.Run(c.Name, func(t *testing.T) {
			dir := t.TempDir()
			err := unpack(t, dir, c.Entries, Engine)
			if c.Reason == "" && err != nil {
				t.Fatalf("a harmless archive was refused: %v", err)
			}
			if c.Reason != "" && (err == nil || !strings.Contains(err.Error(), c.Reason)) {
				t.Fatalf("got %v, want a reason with %q", err, c.Reason)
			}
			if out := ziptest.Outside(t, dir, "in", "test.zip"); len(out) > 0 {
				t.Fatalf("written outside the folder: %v", out)
			}
			if in := ziptest.Outside(t, filepath.Join(dir, "in")); c.Reason != "" && len(in) > 0 {
				t.Fatalf("a refused archive left files: %v", in)
			}
		})
	}
}

func TestLimits(t *testing.T) {
	many := make([]ziptest.Entry, 50)
	for i := range many {
		many[i].Name = strings.Repeat("a", i+1)
	}
	huge := []ziptest.Entry{{Name: "zeros", Body: strings.Repeat("\x00", 1<<20)}}
	if err := unpack(t, t.TempDir(), many, Limits{Files: 49, Bytes: 1}); err == nil || !strings.Contains(err.Error(), "more than 49 files") {
		t.Errorf("many files: %v", err)
	}
	if err := unpack(t, t.TempDir(), many, Limits{Files: 50, Bytes: 1}); err != nil {
		t.Errorf("exactly at the limit: %v", err)
	}
	if err := unpack(t, t.TempDir(), huge, Limits{Files: 1, Bytes: 1<<20 - 1}); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("too large: %v", err)
	}
	freeBytes = func(string) (uint64, bool) { return 1000, true }
	defer func() { freeBytes = diskFree }()
	if err := unpack(t, t.TempDir(), huge, Engine); err == nil || !strings.Contains(err.Error(), "are free in") {
		t.Errorf("full disk: %v", err)
	}
}

func TestLongNameIsAnErrorAndLinksAreNotMade(t *testing.T) {
	if err := unpack(t, t.TempDir(), []ziptest.Entry{{Name: strings.Repeat("a", 5000)}}, Engine); err == nil {
		t.Error("a name that no disk can store was accepted")
	}
	dir := t.TempDir()
	link := ziptest.Entry{Name: "link", Body: "../..", Mode: os.ModeSymlink | 0o777}
	if err := unpack(t, dir, []ziptest.Entry{link}, Engine); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(filepath.Join(dir, "in", "link")); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("the link was made: %v, %v", fi, err)
	}
	if err := unpack(t, t.TempDir(), []ziptest.Entry{link, {Name: "link/x.txt"}}, Engine); err == nil {
		t.Error("a file below a link was written")
	}
}

func TestCheckFileName(t *testing.T) {
	for _, name := range []string{"", ".", "..", "a/b", `a\b`, "../a", "C:a", "nul.zip", "com1", "a."} {
		if CheckFileName(name) == nil {
			t.Errorf("%q was accepted", name)
		}
	}
	for _, name := range []string{"BlaziumEditor_v0.6.927_linux.x86_64.zip", "0.6.707 stable", "0.9.141", "com10", "console"} {
		if err := CheckFileName(name); err != nil {
			t.Error(err)
		}
	}
}
