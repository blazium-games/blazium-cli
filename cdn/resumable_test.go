package cdn

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDownloadFileResumableWithRangeAndSHA256(t *testing.T) {
	payload := bytes.Repeat([]byte("blazium-engine-binary-chunk-"), 4096)
	sum := sha256.Sum256(payload)
	wantHash := hex.EncodeToString(sum[:])

	var sawRange bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rng := r.Header.Get("Range")
		if strings.HasPrefix(rng, "bytes=") {
			sawRange = true
			var start int
			_, _ = fmt.Sscanf(rng, "bytes=%d-", &start)
			if start >= len(payload) {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)-start))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[start:])
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "editor.zip")

	// Seed a partial download (.part + .part.meta.json) to test resume.
	partLen := len(payload) / 3
	if err := os.WriteFile(dest+".part", payload[:partLen], 0o644); err != nil {
		t.Fatalf("seed part: %v", err)
	}
	metaBytes, _ := json.Marshal(partMeta{URL: srv.URL + "/editor.zip", TotalBytes: int64(len(payload))})
	if err := os.WriteFile(dest+".part.meta.json", metaBytes, 0o644); err != nil {
		t.Fatalf("seed meta: %v", err)
	}

	var prog bytes.Buffer
	err := DownloadFileResumable(context.Background(), DownloadOptions{
		ID:             "editor-0.6.927",
		URL:            srv.URL + "/editor.zip",
		Dest:           dest,
		ExpectedSHA256: wantHash,
		ProgressWriter: &prog,
		Client:         srv.Client(),
	})
	if err != nil {
		t.Fatalf("DownloadFileResumable: %v", err)
	}
	if !sawRange {
		t.Fatal("expected HTTP Range header on resumed download")
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read dest: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("downloaded bytes mismatch: got %d want %d", len(got), len(payload))
	}
	lines := strings.Split(strings.TrimSpace(prog.String()), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected NDJSON progress events, got: %s", prog.String())
	}
	var last ProgressEvent
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatalf("unmarshal progress: %v", err)
	}
	if last.Phase != "verify" {
		t.Fatalf("expected final progress phase=verify, got %q", last.Phase)
	}
}

func TestDownloadFileResumableRejectsBadChecksum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("corrupted-bytes"))
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "bad.zip")
	err := DownloadFileResumable(context.Background(), DownloadOptions{
		URL:            srv.URL + "/bad.zip",
		Dest:           dest,
		ExpectedSHA256: strings.Repeat("0", 64),
		Client:         srv.Client(),
	})
	if err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("expected sha256 mismatch error, got %v", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatal("expected corrupted dest file not to exist")
	}
}
