package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCatalogPages(t *testing.T) {
	var pages atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string
			Params map[string]any
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if req.Method != "tools/list" {
			t.Errorf("method %s", req.Method)
			return
		}
		seq := pages.Add(1)
		switch seq {
		case 1:
			if _, ok := req.Params["cursor"]; ok {
				t.Error("unexpected first cursor")
			}
			w.Header().Set("Mcp-Session-Id", "page-session")
			fmt.Fprint(w, `{"result":{"tools":[{"name":"first"}],"nextCursor":" +/= one "}}`)
		case 2:
			if req.Params["cursor"] != " +/= one " || r.Header.Get("Mcp-Session-Id") != "page-session" {
				t.Error("lost cursor or session")
			}
			fmt.Fprint(w, `{"result":{"tools":[],"nextCursor":"third"}}`)
		case 3:
			if req.Params["cursor"] != "third" {
				t.Error("missing last cursor")
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: "+`{"result":{"tools":[{"name":"blazium_get_project_info"}]}}`+"\n\n")
		default:
			t.Errorf("extra request %d", seq)
		}
	}))
	defer srv.Close()
	file := filepath.Join(t.TempDir(), "catalog.json")
	c := NewMCPClient(ClientConfig{Endpoint: srv.URL, CachePath: file})
	if err := c.RefreshCatalog(t.Context()); err != nil {
		t.Fatal(err)
	}
	if pages.Load() != 3 {
		t.Fatalf("got %d pages, want 3", pages.Load())
	}
	for _, cat := range []*Catalog{c.Catalog, NewCatalog(file)} {
		if _, ok := cat.Inspect("get_project_info"); !ok {
			t.Error("cannot inspect last page")
		}
		if _, ok := cat.Get("first"); !ok {
			t.Error("lost first page")
		}
		if n := len(cat.Search("get_project_info", "", false, 5)); n != 1 {
			t.Errorf("got %d results", n)
		}
	}
}

func TestCatalogPartialRefresh(t *testing.T) {
	for _, mode := range []string{"repeat", "invalid cursor", "bad page", "denied", "unavailable", "cancelled", "limit"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct{ Method string }
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if req.Method == "notifications/cancelled" {
					w.WriteHeader(202)
					return
				}
				n := requests.Add(1)
				if n == 1 {
					fmt.Fprint(w, `{"result":{"tools":[{"name":"partial"}],"nextCursor":"private-page"}}`)
					return
				}
				if n > 130 {
					t.Error("never stopped")
					w.WriteHeader(500)
					return
				}
				switch mode {
				case "repeat":
					fmt.Fprint(w, `{"result":{"tools":[],"nextCursor":"private-page"}}`)
				case "invalid cursor":
					fmt.Fprint(w, `{"result":{"tools":[],"nextCursor":42}}`)
				case "bad page":
					fmt.Fprint(w, `{"result":{}}`)
				case "denied":
					http.Error(w, "private-page", 403)
				case "unavailable":
					w.WriteHeader(503)
				case "cancelled":
					cancel()
					fmt.Fprint(w, `{"result":{"tools":[]}}`)
				case "limit":
					fmt.Fprintf(w, `{"result":{"tools":[],"nextCursor":"page-%d"}}`, n)
				}
			}))
			defer srv.Close()
			file := filepath.Join(t.TempDir(), "tools.json")
			c := NewMCPClient(ClientConfig{Endpoint: srv.URL, CachePath: file})
			c.Catalog.Update([]ToolDef{{Name: "saved"}}, "before", true)
			prev, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			err = c.RefreshCatalog(ctx)
			if err == nil || strings.Contains(err.Error(), "private-page") || isAccessError(err) != (mode == "denied") {
				t.Fatalf("unexpected refresh result: %v", err)
			}
			if _, ok := c.Catalog.Get("saved"); !ok {
				t.Error("lost prior catalog")
			}
			if _, ok := c.Catalog.Get("partial"); ok {
				t.Error("exposed partial list")
			}
			after, err := os.ReadFile(file)
			if err != nil || string(after) != string(prev) {
				t.Error("replaced working offline catalog")
			}
		})
	}
}

// A cold explicit refresh used to enumerate twice. Each sync should make one
// trip through the editor's list, even if another refresh follows in-session.
func TestCatalogRefreshOnce(t *testing.T) {
	var pages atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ Method string }
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
			return
		}
		switch q.Method {
		case "notifications/initialized":
			w.WriteHeader(202)
		case "initialize":
			fmt.Fprint(w, `{"result":{}}`)
		case "tools/list":
			n := pages.Add(1)
			fmt.Fprintf(w, `{"result":{"tools":[{"name":"round_%d"}]}}`, n)
		default:
			t.Errorf("unexpected method %q", q.Method)
		}
	}))
	defer srv.Close()
	c := NewMCPClient(ClientConfig{Endpoint: srv.URL, CachePath: filepath.Join(t.TempDir(), "catalog.json")})
	for _, round := range []int32{1, 2} {
		if err := c.connect(t.Context(), true); err != nil {
			t.Fatal(err)
		}
		if err := c.EnsureConnected(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := pages.Load(); got != round {
			t.Fatalf("after refresh %d, listed %d times", round, got)
		}
		if _, ok := c.Catalog.Get(fmt.Sprintf("round_%d", round)); !ok {
			t.Fatal("outdated result")
		}
	}
}

func TestCatalogStreamNeedsResponse(t *testing.T) {
	const progress = "data: " + `{"jsonrpc":"2.0","method":"notifications/progress","params":{"progress":1}}` + "\n\n"
	if _, err := readFirstSSEResponse(strings.NewReader(progress)); !errors.Is(err, io.EOF) {
		t.Fatalf("notification treated as response: %v", err)
	}
	const result = `{"jsonrpc":"2.0","id":42,"result":{"tools":[]}}`
	frame, err := readFirstSSEResponse(strings.NewReader(progress + "data: " + result + "\n\n"))
	if err != nil || string(frame) != result {
		t.Errorf("response after progress: %s %v", frame, err)
	}
}
