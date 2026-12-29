package cdn

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadsStopAtTheLimit(t *testing.T) {
	old := maxDownload
	defer func() { maxDownload = old }()
	maxDownload = 1000
	for size, ok := range map[int]bool{1000: true, 1001: false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(make([]byte, size))
		}))
		dir := t.TempDir()
		for name, err := range map[string]error{
			"plain":     DownloadFile(srv.URL, filepath.Join(dir, "plain")),
			"resumable": DownloadFileResumable(context.Background(), DownloadOptions{URL: srv.URL, Dest: filepath.Join(dir, "resumable")}),
		} {
			if ok != (err == nil) || !ok && !strings.Contains(err.Error(), "larger than") {
				t.Errorf("%s, %d bytes: %v", name, size, err)
			}
		}
		srv.Close()
		if left, _ := os.ReadDir(dir); (len(left) == 2) != ok || (len(left) == 0) == ok {
			t.Errorf("%d bytes: files %v", size, left)
		}
	}
}
