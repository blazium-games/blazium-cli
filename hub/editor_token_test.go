package hub

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditorReadsTokenFromEnv(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// The name crosses the border between two read blocks.
	for _, at := range []int{0, 1<<20 - 5, 1<<20 - len(EditorTokenEnv), 1 << 20, 3<<20 + 7} {
		data := append(bytes.Repeat([]byte{'x'}, at), EditorTokenEnv...)
		if !editorReadsTokenFromEnv(write("new", append(data, 0, 'y'))) {
			t.Errorf("name at %d not found", at)
		}
	}
	if editorReadsTokenFromEnv(write("old", bytes.Repeat([]byte("BLAZIUM_REMOTE_CONTROL_"), 100000))) {
		t.Error("an editor without the name must get the argument")
	}
	if editorReadsTokenFromEnv(filepath.Join(dir, "missing")) || editorReadsTokenFromEnv(write("empty", nil)) {
		t.Error("a missing or empty file must get the argument")
	}
	if editorReadsTokenFromEnv(write("Editor.app", []byte(EditorTokenEnv))) {
		t.Error(".app is started through open and must get the argument")
	}
}

func TestBuildEditorArgsWithoutToken(t *testing.T) {
	args := strings.Join(BuildEditorArgs("/p", 6508, "", true, 0, false, ""), " ")
	if !strings.Contains(args, "--enable-remote-control --remote-control-port=6508") || strings.Contains(args, "token") {
		t.Errorf("args = %s", args)
	}
}

func TestEnvironWithToken(t *testing.T) {
	got := editorEnviron([]string{"A=1", EditorTokenEnv + "=old", "B=2"}, "new", false)
	if strings.Join(got, " ") != "A=1 B=2 "+EditorTokenEnv+"=new" {
		t.Errorf("env = %v", got)
	}
}

func TestNoCrashReporterReachesTheEditor(t *testing.T) {
	if got := editorEnviron([]string{"A=1"}, "", false); got != nil {
		t.Errorf("env = %v, want the inherited one", got)
	}
	got := editorEnviron([]string{"A=1", CrashReportsEnv + "=1"}, "tok", true)
	if strings.Join(got, " ") != "A=1 "+EditorTokenEnv+"=tok "+CrashReportsEnv+"=0" {
		t.Errorf("env = %v", got)
	}
}
