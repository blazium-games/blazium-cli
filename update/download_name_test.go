package update

import (
	"os"
	"strings"
	"testing"
)

// The catalog names the file of an update. It may not be a path.
func TestCatalogFileNamesAreNotPaths(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMP", temp)
	t.Setenv("TMPDIR", temp)
	const url = "http://127.0.0.1:1/file"
	for _, name := range []string{"../../x.exe", `..\x.exe`, "/x", `C:\x`, "x:y", "nul", ".."} {
		for part, err := range map[string]error{
			"hub":            DownloadHubInstaller(&HubPlan{Filename: name, URL: url}),
			"toolchain":      downloadAndReplaceToolchain(&ToolchainPlan{Filename: name, URL: url}),
			"crash reporter": downloadAndReplaceCrashReporter(&CrashReporterPlan{Filename: name, URL: url}),
		} {
			if err == nil || !strings.Contains(err.Error(), "is not a plain file name") {
				t.Errorf("%s, %q: %v", part, name, err)
			}
		}
	}
	if left, _ := os.ReadDir(temp); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	for _, name := range []string{"BlaziumHub-Setup-0.1.54-x86_64.exe", ""} {
		if got, err := downloadName(name, "https://cdn.example/a/blazium-hub_0.1.54_amd64.deb"); err != nil || strings.Contains(got, "/") {
			t.Errorf("%q: %q, %v", name, got, err)
		}
	}
}
