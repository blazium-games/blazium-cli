package stores

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNimbleFox(t *testing.T) {
	tool, args := fakeTool(t)
	dir := filepath.Clean(t.TempDir())
	in := NimbleFoxInput{Dir: dir, Title: "-x", Tool: tool, DryRun: true, Progress: io.Discard}
	if _, err := NimbleFox(context.Background(), in); err == nil || !strings.Contains(err.Error(), "index.html") {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("x"), 0o600)
	want := []string{"deploy", "--dir=" + dir, "--origin=https://nimblefox.ai", "--json", "--title=-x"}
	if res, err := NimbleFox(context.Background(), in); err != nil || args() != nil || !slices.Equal(res.Command[1:], want) {
		t.Fatal(res, err)
	}
	in.DryRun = false
	if _, err := NimbleFox(context.Background(), in); err != nil || !slices.Equal(args(), want) {
		t.Fatal(err, args())
	}
	in.Visibility = "everyone"
	if _, err := NimbleFox(context.Background(), in); err == nil {
		t.Fatal("a wrong visibility is accepted")
	}
	// Without a sign-in nothing may be deployed, because the tool would create an account.
	in.Visibility = "public"
	t.Setenv("FAKE_STORE_FAIL", "1")
	if _, err := NimbleFox(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "not_ready:") || args()[0] != "whoami" {
		t.Fatal(err, args())
	}
}
