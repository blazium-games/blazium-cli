package codemode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/blazium-games/blazium-cli/output"
)

func TestMCPAccessDenied(t *testing.T) {
	for i, method := range []string{"initialize", "notifications/initialized", "tools/list", "tools/call"} {
		for _, status := range []int{401, 403} {
			t.Run(fmt.Sprintf("%s/%d", method, status), func(t *testing.T) {
				var calls atomic.Int32
				var allow atomic.Bool
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					var q struct {
						Method string
						ID     int
					}
					if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
						t.Error(err)
						return
					}
					if q.Method == method && !allow.Load() {
						w.Header().Set("Content-Type", "text/event-stream")
						w.Header().Set("Mcp-Session-Id", "rejected")
						w.WriteHeader(status)
						fmt.Fprint(w, "sample-hidden-body")
						return
					}
					if q.Method == "initialize" {
						if r.Header.Get("Mcp-Session-Id") != "" {
							t.Error("unexpected prior session")
						}
						w.Header().Set("Mcp-Session-Id", "accepted")
					}
					if q.Method == "notifications/initialized" {
						w.WriteHeader(202)
						return
					}
					fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[]}}`, q.ID)
				}))
				defer server.Close()
				client := NewMCPClient(ClientConfig{Endpoint: server.URL + "/mcp", Token: "sample-hidden-token", CachePath: filepath.Join(t.TempDir(), "catalog.json"), MaxRetries: 2})
				_, err := client.CallTool(context.Background(), "get_project_info", map[string]any{})
				if !isAccessError(err) || isTransientNetErr(err) || output.ExitCodeForError(err) != output.ExitDenied ||
					!strings.Contains(err.Error(), fmt.Sprint(status)) || strings.Contains(err.Error(), "sample-hidden-") || strings.Contains(err.Error(), server.URL) {
					t.Fatalf("wrong diagnostic: %v", err)
				}
				if calls.Load() != int32(i+1) || client.initialized || client.sessionID != "" {
					t.Fatalf("request count %d or stale session", calls.Load())
				}
				allow.Store(true)
				if err := client.EnsureConnected(context.Background()); err != nil || !client.initialized {
					t.Fatalf("reconnect: %v", err)
				}
			})
		}
	}
}

func TestStdioRefreshAndInspectSurfaceAccessDenial(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "sample-hidden-body", 403)
	}))
	defer server.Close()
	s := NewStdioServer(NewMCPClient(ClientConfig{Endpoint: server.URL, CachePath: filepath.Join(t.TempDir(), "catalog.json")}), "test")
	ctx := context.Background()
	id := json.RawMessage("1")
	for _, reply := range []rpcResponse{s.callSearch(ctx, id, map[string]any{"refresh": true}), s.callInspect(ctx, id, map[string]any{"tool": "unknown_fixture_tool"})} {
		out, _ := json.Marshal(reply)
		if !strings.Contains(string(out), "HTTP 403") || !strings.Contains(string(out), `"isError":true`) || strings.Contains(string(out), "sample-hidden-") {
			t.Fatalf("reply %s", out)
		}
	}
	s.callSearch(ctx, id, map[string]any{"query": "project"})
	if requests.Load() != 2 {
		t.Fatalf("request count %d", requests.Load())
	}
}

func TestOfflineEditorStillReturnsNoInstance(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	client := NewMCPClient(ClientConfig{Endpoint: server.URL, CachePath: filepath.Join(t.TempDir(), "catalog.json")})
	if err := client.EnsureConnected(context.Background()); output.ExitCodeForError(err) != output.ExitNoInstance {
		t.Fatalf("offline error %v", err)
	}
}
