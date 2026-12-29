package cdn

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ProgressEvent is emitted as one NDJSON line when --progress-jsonl is active.
type ProgressEvent struct {
	Type       string  `json:"type"`
	ID         string  `json:"id"`
	Phase      string  `json:"phase"` // download | verify | extract | done | error
	BytesDone  int64   `json:"bytes_done"`
	BytesTotal int64   `json:"bytes_total"`
	BPS        float64 `json:"bps"`
	Message    string  `json:"message,omitempty"`
}

// DownloadOptions controls resumable downloading, SHA-256 verification, and NDJSON progress output.
type DownloadOptions struct {
	ID             string
	URL            string
	Dest           string
	ExpectedSHA256 string
	ExpectedSize   int64
	ProgressWriter io.Writer // nil disables NDJSON progress
	Client         *http.Client
}

type partMeta struct {
	URL        string `json:"url"`
	ETag       string `json:"etag,omitempty"`
	TotalBytes int64  `json:"total_bytes,omitempty"`
}

// EmitProgress writes a single NDJSON progress event if w != nil.
func EmitProgress(w io.Writer, ev ProgressEvent) {
	if w == nil {
		return
	}
	if ev.Type == "" {
		ev.Type = "progress"
	}
	if b, err := json.Marshal(ev); err == nil {
		_, _ = w.Write(append(b, '\n'))
	}
}

// DownloadFileResumable downloads opts.URL to opts.Dest using a .part file + HTTP Range resume,
// verifies SHA-256 when opts.ExpectedSHA256 is non-empty, and emits NDJSON progress events.
// If ctx is canceled, the .part file is retained so a later call can resume from the last byte.
func DownloadFileResumable(ctx context.Context, opts DownloadOptions) error {
	if strings.TrimSpace(opts.URL) == "" || strings.TrimSpace(opts.Dest) == "" {
		return errors.New("url and dest are required")
	}
	if err := os.MkdirAll(filepath.Dir(opts.Dest), 0o755); err != nil {
		return err
	}
	client := opts.Client
	if client == nil {
		client = http.DefaultClient
	}
	id := opts.ID
	if id == "" {
		id = filepath.Base(opts.Dest)
	}

	partPath := opts.Dest + ".part"
	metaPath := opts.Dest + ".part.meta.json"

	var existing int64
	if st, err := os.Stat(partPath); err == nil && !st.IsDir() {
		// Only resume if meta matches the same URL.
		if metaBytes, mErr := os.ReadFile(metaPath); mErr == nil {
			var pm partMeta
			if json.Unmarshal(metaBytes, &pm) == nil && pm.URL == opts.URL {
				existing = st.Size()
			}
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, opts.URL, nil)
	if err != nil {
		return err
	}
	if existing > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", existing))
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var flag int
	var offset int64
	var total int64 = opts.ExpectedSize

	switch resp.StatusCode {
	case http.StatusPartialContent:
		flag = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		offset = existing
		if resp.ContentLength > 0 {
			total = existing + resp.ContentLength
		}
	case http.StatusOK:
		flag = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		offset = 0
		if resp.ContentLength > 0 {
			total = resp.ContentLength
		}
	case http.StatusRequestedRangeNotSatisfiable:
		// Already complete on disk if existing > 0.
		if existing > 0 {
			offset = existing
			total = existing
			goto verifyPhase
		}
		return fmt.Errorf("failed to download file: %s", resp.Status)
	default:
		return fmt.Errorf("failed to download file: %s", resp.Status)
	}

	{
		pm := partMeta{
			URL:        opts.URL,
			ETag:       resp.Header.Get("ETag"),
			TotalBytes: total,
		}
		if b, mErr := json.Marshal(pm); mErr == nil {
			_ = os.WriteFile(metaPath, b, 0o644)
		}

		f, err := os.OpenFile(partPath, flag, 0o644)
		if err != nil {
			return err
		}
		buf := make([]byte, 64*1024)
		start := time.Now()
		lastEmit := time.Time{}
		sessionBytes := int64(0)
		done := offset

		for {
			if ctx.Err() != nil {
				_ = f.Close()
				return ctx.Err()
			}
			n, rErr := resp.Body.Read(buf)
			if done+int64(n) > maxDownload {
				_ = f.Close()
				CancelPartDownload(opts.Dest)
				return errTooLarge(opts.URL)
			}
			if n > 0 {
				if _, wErr := f.Write(buf[:n]); wErr != nil {
					_ = f.Close()
					return wErr
				}
				done += int64(n)
				sessionBytes += int64(n)
				now := time.Now()
				if lastEmit.IsZero() || now.Sub(lastEmit) >= 150*time.Millisecond {
					elapsed := now.Sub(start).Seconds()
					bps := 0.0
					if elapsed > 0 {
						bps = float64(sessionBytes) / elapsed
					}
					EmitProgress(opts.ProgressWriter, ProgressEvent{
						ID:         id,
						Phase:      "download",
						BytesDone:  done,
						BytesTotal: total,
						BPS:        bps,
					})
					lastEmit = now
				}
			}
			if rErr == io.EOF {
				break
			}
			if rErr != nil {
				_ = f.Close()
				return rErr
			}
		}
		if err := f.Close(); err != nil {
			return err
		}
		EmitProgress(opts.ProgressWriter, ProgressEvent{
			ID:         id,
			Phase:      "download",
			BytesDone:  done,
			BytesTotal: total,
		})
	}

verifyPhase:
	if want := strings.ToLower(strings.TrimSpace(opts.ExpectedSHA256)); want != "" {
		EmitProgress(opts.ProgressWriter, ProgressEvent{
			ID:         id,
			Phase:      "verify",
			BytesDone:  total,
			BytesTotal: total,
		})
		got, err := FileSHA256(partPath)
		if err != nil {
			return err
		}
		if got != want {
			_ = os.Remove(partPath)
			_ = os.Remove(metaPath)
			return fmt.Errorf("sha256 mismatch for %s: got %s want %s", filepath.Base(opts.Dest), got, want)
		}
	}

	_ = os.Remove(opts.Dest)
	if err := os.Rename(partPath, opts.Dest); err != nil {
		return err
	}
	_ = os.Remove(metaPath)
	return nil
}

// CancelPartDownload deletes any in-progress .part and .part.meta.json files for dest.
func CancelPartDownload(dest string) {
	_ = os.Remove(dest + ".part")
	_ = os.Remove(dest + ".part.meta.json")
}

// FileSHA256 computes the lowercase hex SHA-256 digest of a file.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
