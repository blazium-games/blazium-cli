package exporttemplates

import "testing"

// The catalog names the files and the version folder. Neither may be a path.
func TestCatalogNamesAreNotPaths(t *testing.T) {
	good := Entry{Filename: "web_release.zip", DownloadURL: "http://127.0.0.1:1/", Version: "1.2.3"}
	file, version := good, good
	file.Filename = "../../web_release.zip"
	version.Version = "../../1.2.3"
	for _, e := range []Entry{file, version} {
		_, err := DownloadAndInstall([]Entry{e}, t.TempDir(), "1.2.3", false)
		if want := `"../../`; err == nil || err.Error()[:len(want)] != want {
			t.Errorf("%+v: %v", e, err)
		}
	}
}
