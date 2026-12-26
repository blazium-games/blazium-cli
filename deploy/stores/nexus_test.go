package stores

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func newNexus(t *testing.T) (*fakeStore, NexusInput) {
	t.Helper()
	f := newFakeStore(t)
	f.etag = true
	swap(t, &nexusAPI, f.URL)
	swap(t, &nexusWait, time.Millisecond)
	swap(t, &playBackoff, time.Millisecond)
	f.answers["POST /uploads/multipart"] = `{"data":{"id":"u-1","state":"created","part_size_bytes":4,"part_presigned_urls":["SERVER/p1?sig=signed","SERVER/p2?sig=signed","SERVER/p3?sig=signed"],"complete_presigned_url":"SERVER/done?sig=signed"}}`
	for _, part := range []string{"PUT /p1", "PUT /p2", "PUT /p3", "POST /done"} {
		f.answers[part] = ""
	}
	f.answers["POST /uploads/u-1/finalise"] = `{"data":{"id":"u-1","state":"created"}}`
	f.answers["GET /uploads/u-1"] = `{"data":{"id":"u-1","state":"available"}}`
	f.answers["POST /mod-files/77/versions"] = `201{"data":{"file":{"id":"77"},"version":{"id":"v-9"}}}`
	file := filepath.Join(t.TempDir(), "mod.zip")
	if err := os.WriteFile(file, []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	return f, NexusInput{File: file, FileID: "77", Key: "very-secret", Version: "1.2.0"}
}

func TestNexusAddsAVersion(t *testing.T) {
	f, in := newNexus(t)
	in.Description, in.Archive = "Fixes", true
	res, err := Nexus(context.Background(), in)
	if err != nil || res.ID != "v-9" || !res.Submitted {
		t.Fatal(res, err, f.calls)
	}
	if f.bodies["PUT /p1"] != "0123" || f.bodies["PUT /p2"] != "4567" || f.bodies["PUT /p3"] != "89" {
		t.Fatal(f.bodies)
	}
	if f.bodies["POST /uploads/multipart"] != `{"filename":"mod.zip","size_bytes":10}` {
		t.Fatal(f.bodies["POST /uploads/multipart"])
	}
	if want := "<CompleteMultipartUpload><Part><PartNumber>1</PartNumber><ETag>tag</ETag></Part>"; !strings.HasPrefix(f.bodies["POST /done"], want) {
		t.Fatal(f.bodies["POST /done"])
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /mod-files/77/versions"]), &body); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]any{"upload_id": "u-1", "name": "mod.zip", "version": "1.2.0", "file_category": "main",
		"description": "Fixes", "archive_existing_file": true, "update_mod_version": false} {
		if body[name] != want {
			t.Fatal(name, body[name])
		}
	}
	// The key goes to the API and never to the storage addresses.
	if f.heads["POST /mod-files/77/versions"].Get("apikey") != "very-secret" || f.heads["PUT /p1"].Get("apikey") != "" || f.heads["POST /done"].Get("apikey") != "" {
		t.Fatal(f.heads)
	}
}

func TestNexusFailures(t *testing.T) {
	for name, c := range map[string]struct{ call, answer, want string }{
		"key":         {"POST /uploads/multipart", `403{"title":"Forbidden"}`, "start the upload: HTTP 403"},
		"few parts":   {"POST /uploads/multipart", `{"data":{"id":"u-1","part_size_bytes":4,"part_presigned_urls":["SERVER/p1"],"complete_presigned_url":"SERVER/done"}}`, "cannot be used"},
		"odd address": {"POST /uploads/multipart", `{"data":{"id":"u-1","part_size_bytes":10,"part_presigned_urls":["file:///x"],"complete_presigned_url":"SERVER/done"}}`, "cannot be used"},
		"part":        {"PUT /p2", "403expired", "upload part 2 of 3: HTTP 403"},
		"join":        {"POST /done", "400", "join the parts"},
		"refused":     {"POST /mod-files/77/versions", "404", "add the version: HTTP 404"},
		"unclear":     {"POST /mod-files/77/versions", "502", "outcome_unknown:"},
	} {
		f, in := newNexus(t)
		f.answers[c.call] = c.answer
		_, err := Nexus(context.Background(), in)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "signed") {
			t.Errorf("%s: %v", name, err)
		}
		if added := slices.Contains(f.calls, "POST /mod-files/77/versions"); added != strings.HasPrefix(c.call, "POST /mod-files") {
			t.Errorf("%s: %v", name, f.calls)
		}
	}
}

func TestNexusRefusesBadInputAndDryRun(t *testing.T) {
	f, in := newNexus(t)
	for name, change := range map[string]func(*NexusInput){
		"file id":     func(i *NexusInput) { i.FileID = "../1" },
		"version":     func(i *NexusInput) { i.Version = " " },
		"category":    func(i *NexusInput) { i.Category = "old" },
		"description": func(i *NexusInput) { i.Description = strings.Repeat("a", 256) },
		"kind":        func(i *NexusInput) { i.File = "game.exe" },
		"missing":     func(i *NexusInput) { i.File = "missing.zip" },
		"key":         func(i *NexusInput) { i.Key = "" },
	} {
		bad := in
		change(&bad)
		if _, err := Nexus(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Errorf("%s: %v", name, err)
		}
	}
	in.Key, in.DryRun = "", true
	if res, err := Nexus(context.Background(), in); err != nil || !res.DryRun || res.Bytes != 10 {
		t.Fatal(res, err)
	}
	if len(f.calls) != 0 {
		t.Fatal(f.calls)
	}
}
