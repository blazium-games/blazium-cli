package doctor

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/blazium-games/blazium-cli/output"
	"github.com/blazium-games/blazium-cli/remote"
	"github.com/spf13/cobra"
)

func TestPingReturnsAccessDenied(t *testing.T) {
	dir := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(k, dir)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "sample-hidden-token", 401) }))
	defer srv.Close()
	root := &cobra.Command{Use: "test", SilenceUsage: true, SilenceErrors: true}
	AddCommands(root, Options{})
	root.SetArgs([]string{"ping", "--url", srv.URL})
	err := root.Execute()
	if output.ExitCodeForError(err) != output.ExitDenied || strings.Contains(err.Error(), "sample-hidden-") || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("ping error %v", err)
	}
}

func TestRedactInstanceTokens(t *testing.T) {
	live := []remote.RemoteInstance{{ID: "a", RemoteToken: "sample-hidden-token"}, {ID: "b", RemoteToken: "other"}}
	selected := remote.ResolvedInstance{InstanceID: "b", Token: "other"}
	redactInstanceTokens(live, &selected)
	if selected.Token != "" || selected.InstanceID != "b" || live[0].RemoteToken != "" || live[1].RemoteToken != "" || live[0].ID != "a" {
		t.Fatal("unexpected diagnostic view")
	}
}
