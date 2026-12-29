package hub

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blazium-games/blazium-cli/internal/ziptest"
)

type files map[string][]byte

func (f files) RoundTrip(r *http.Request) (*http.Response, error) {
	body, ok := f[r.URL.Path]
	code := http.StatusOK
	if !ok {
		code = http.StatusNotFound
	}
	return &http.Response{StatusCode: code, Status: fmt.Sprint(code), Header: http.Header{}, Request: r,
		ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}, nil
}

// An editor and its templates that differ from the catalog are not installed.
func TestRunInstallComparesChecksums(t *testing.T) {
	transport := http.DefaultTransport
	defer func() { http.DefaultTransport = transport }()
	pack := func(entries ...ziptest.Entry) []byte {
		path := filepath.Join(t.TempDir(), "a.zip")
		ziptest.Write(t, path, entries)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	editorName := "BlaziumEditor_v1.2.3_linux.x86_64"
	editor := pack(ziptest.Entry{Name: editorName, Body: "editor"})
	templates := pack(ziptest.Entry{Name: "version.txt", Body: "1.2.3.release"}, ziptest.Entry{Name: "web_release.zip", Body: "web"})
	sum := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	wrong := strings.Repeat("0", 64)
	for _, c := range []struct{ name, editor, templates, want string }{
		{"both match", sum(editor), sum(templates), ""},
		{"catalog without checksums", "", "", ""},
		{"other editor", wrong, sum(templates), "sha256 mismatch"},
		{"other templates", sum(editor), wrong, "checksum mismatch"},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "TMP", "TEMP", "TMPDIR"} {
				t.Setenv(key, home)
			}
			t.Setenv("BLAZIUM", filepath.Join(home, "blazium"))
			t.Setenv("BLAZIUM_EXPORT_TEMPLATES_DIR", filepath.Join(home, "templates"))
			http.DefaultTransport = files{
				"/release/1.2.3/editors.json":                        fmt.Appendf(nil, `[{"filename":"%s.zip","download_url":"https://cdn.example/editor.zip","sha256":%q}]`, editorName, c.editor),
				"/release/1.2.3/templates.json":                      fmt.Appendf(nil, `{"base":{"filename":"Blazium_v1.2.3_export_templates.tpz","checksum":{"256":%q}}}`, c.templates),
				"/editor.zip":                                        editor,
				"/release/1.2.3/Blazium_v1.2.3_export_templates.tpz": templates,
			}
			_, err := RunInstall(InstallParams{VersionArg: "1.2.3", Channel: "release", Platform: "linux", Arch: "x86_64", WithTemplates: true})
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
			installs, err := DefaultInstallPath()
			if err != nil {
				t.Fatal(err)
			}
			_, editorErr := os.Stat(filepath.Join(EditorInstallDir(installs, "release", "1.2.3"), editorName))
			_, templateErr := os.Stat(filepath.Join(home, "templates", "1.2.3.release", "web_release.zip"))
			if (editorErr == nil) != (c.editor != wrong) || (templateErr == nil) != (c.want == "") {
				t.Errorf("installed: editor %v, templates %v", editorErr, templateErr)
			}
		})
	}
}
