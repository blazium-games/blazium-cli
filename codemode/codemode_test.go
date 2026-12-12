package codemode

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCatalogSearchInspectAndCache(t *testing.T) {
	cacheFile := filepath.Join(t.TempDir(), "catalog.json")
	cat := NewCatalog(cacheFile)

	// Builtin fallback should already support offline search.
	res := cat.Search("breakpoint", "debug", false, 10)
	if len(res) == 0 {
		t.Fatalf("expected fallback debug breakpoint results, got none")
	}

	// Update with custom schema and verify disk persistence.
	ro := true
	cat.Update([]ToolDef{
		{
			Name:        "spriteframes_add_frame",
			Description: "Add a texture frame to an animation",
			Annotations: &ToolAnnotations{ReadOnlyHint: &ro},
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"animation"},
				"properties": map[string]any{
					"animation": map[string]any{"type": "string"},
					"duration":  map[string]any{"type": "number"},
				},
			},
		},
	}, "http://127.0.0.1:6506/mcp", true)

	// Reload in a fresh Catalog from cacheFile.
	cat2 := NewCatalog(cacheFile)
	info, ok := cat2.Inspect("spriteframes.addFrame")
	if !ok {
		t.Fatalf("expected to inspect cached tool via namespace.method notation")
	}
	if info.Name != "spriteframes_add_frame" || info.JSSignature != "blazium.spriteframes.addFrame(args)" {
		t.Fatalf("unexpected inspect result: %+v", info)
	}
}

func TestValidateAndNormalizeArgs(t *testing.T) {
	tool := ToolDef{
		Name: "node_set_position",
		InputSchema: map[string]any{
			"type":     "object",
			"required": []string{"path", "pos"},
			"properties": map[string]any{
				"path": map[string]any{"type": "string"},
				"pos": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"x": map[string]any{"type": "number"},
						"y": map[string]any{"type": "number"},
					},
				},
				"layer": map[string]any{"type": "integer"},
			},
		},
	}

	// Missing required field fails.
	if _, err := ValidateAndNormalizeArgs(tool, map[string]any{"path": "/root"}); err == nil {
		t.Fatalf("expected missing required parameter error")
	}

	// Array [10, 20] coerces cleanly to {x: 10, y: 20}.
	out, err := ValidateAndNormalizeArgs(tool, map[string]any{
		"path":  "/root/Player",
		"pos":   []any{10.0, 20.0},
		"layer": 2.0,
	})
	if err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	posMap, ok := out["pos"].(map[string]any)
	if !ok || posMap["x"] != 10.0 || posMap["y"] != 20.0 {
		t.Fatalf("expected coerced vector map, got %#v", out["pos"])
	}
	if _, ok := out["layer"].(int64); !ok {
		t.Fatalf("expected integer coercion, got %T", out["layer"])
	}
}

func TestPolicyEnforcement(t *testing.T) {
	roTrue := true
	roFalse := false
	readTool := ToolDef{Name: "editor_state", Annotations: &ToolAnnotations{ReadOnlyHint: &roTrue}}
	writeTool := ToolDef{Name: "scene_reload", Annotations: &ToolAnnotations{ReadOnlyHint: &roFalse}}
	evalTool := ToolDef{Name: "debug_eval", Annotations: &ToolAnnotations{ReadOnlyHint: &roFalse}}
	quitTool := ToolDef{Name: "editor_quit", Annotations: &ToolAnnotations{ReadOnlyHint: &roFalse}}

	p := Policy{ReadOnly: true, NoEval: true, AllowQuit: false}
	if err := p.Check(readTool.Name, readTool, true); err != nil {
		t.Fatalf("read tool should be allowed: %v", err)
	}
	if err := p.Check(writeTool.Name, writeTool, true); err == nil || !strings.HasPrefix(err.Error(), "denied:") {
		t.Fatalf("expected denied error for write tool, got %v", err)
	}
	if err := p.Check(evalTool.Name, evalTool, true); err == nil {
		t.Fatalf("expected denied error for eval tool")
	}
	if err := p.Check(quitTool.Name, quitTool, true); err == nil {
		t.Fatalf("expected denied error for quit tool")
	}

	p2 := Policy{AllowTools: []string{"debug_*"}, DenyTools: []string{"debug_eval"}}
	if err := p2.Check("debug_status", ToolDef{Name: "debug_status"}, true); err != nil {
		t.Fatalf("expected debug_status allowed: %v", err)
	}
	if err := p2.Check("debug_eval", evalTool, true); err == nil {
		t.Fatalf("expected debug_eval denied by deny-tool precedence")
	}
}

func TestImageStoreRedaction(t *testing.T) {
	store := NewImageStore()
	fakePNG := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x89, 0x50, 0x4E, 0x47}, 64))
	var attached []StoredImage
	redacted := store.RedactValue(map[string]any{
		"width":        320,
		"height":       180,
		"image_base64": fakePNG,
	}, &attached)

	m := redacted.(map[string]any)
	handle, ok := m["image_base64"].(map[string]any)
	if !ok || handle["__blazium_image_id"] == "" {
		t.Fatalf("expected redacted image handle map, got %#v", m["image_base64"])
	}
	if len(attached) != 1 || attached[0].Width != 320 || attached[0].Height != 180 {
		t.Fatalf("expected 1 attached image with dims, got %+v", attached)
	}
}

func TestGojaRuntimeAndStdioMCPServer(t *testing.T) {
	fakePNG := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x89, 0x50, 0x4E, 0x47}, 48))
	var readRetries atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "sess-test-1")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result":  map[string]any{"protocolVersion": "2025-03-26"},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"tools": []map[string]any{
						{
							"name":        "editor_state",
							"description": "Read editor state",
							"annotations": map[string]any{"readOnlyHint": true},
						},
						{
							"name":        "viewport_capture",
							"description": "Capture viewport PNG",
							"annotations": map[string]any{"readOnlyHint": true},
						},
						{
							"name":        "scene_reload",
							"description": "Reload scene",
							"annotations": map[string]any{"readOnlyHint": false},
						},
					},
				},
			})
		case "tools/call":
			name, _ := req.Params["name"].(string)
			switch name {
			case "editor_state":
				if readRetries.Add(1) == 1 {
					// Simulate transient 503 once; read-only tool should retry automatically!
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = w.Write([]byte("editor busy"))
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": `{"active_scene":"res://main.tscn","playing":false}`},
						},
					},
				})
			case "viewport_capture":
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"content": []map[string]any{
							{"type": "text", "text": `{"width":640,"height":360,"image_base64":"` + fakePNG + `"}`},
						},
					},
				})
			case "scene_reload":
				// Mutating tool failing with 503 must NOT retry; should surface outcome_unknown.
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("transient drop"))
			}
		}
	}))
	defer srv.Close()

	cfg := DefaultClientConfig()
	cfg.Endpoint = srv.URL
	cfg.CachePath = filepath.Join(t.TempDir(), "cache.json")
	client := NewMCPClient(cfg)

	// 1. Verify safe read-only retry + image redaction via goja Code-Mode.
	rt := NewRuntime(client)
	execRes, err := rt.Execute(context.Background(), `
		const st = blazium.editor.state();
		const shot = blazium.viewport.capture();
		console.log("scene:", st.active_scene);
		return { scene: st.active_scene, hasHandle: !!shot.image_base64.__blazium_image_id };
	`, 10*time.Second)
	if err != nil {
		t.Fatalf("goja execute failed: %v", err)
	}
	valMap := execRes.Value.(map[string]any)
	if valMap["scene"] != "res://main.tscn" || valMap["hasHandle"] != true {
		t.Fatalf("unexpected execute value: %#v", valMap)
	}
	if len(execRes.Images) != 1 {
		t.Fatalf("expected 1 attached image, got %d", len(execRes.Images))
	}
	if len(execRes.Logs) != 1 || !strings.Contains(execRes.Logs[0], "res://main.tscn") {
		t.Fatalf("unexpected logs: %#v", execRes.Logs)
	}

	// 2. Verify mutating tool does NOT retry and returns outcome_unknown.
	if _, err := client.CallTool(context.Background(), "scene_reload", nil); err == nil || !strings.HasPrefix(err.Error(), "outcome_unknown:") {
		t.Fatalf("expected outcome_unknown error for dropped mutating call, got %v", err)
	}

	// 3. Verify infinite loop timeout interrupt in goja.
	if _, err := rt.Execute(context.Background(), `while (true) {}`, 120*time.Millisecond); err == nil || !strings.Contains(err.Error(), "timeout:") {
		t.Fatalf("expected timeout error on infinite loop, got %v", err)
	}

	// 4. Verify full StdioServer JSON-RPC round-trip (3 tools + native MCP image attachment).
	var inBuf bytes.Buffer
	inBuf.WriteString(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}` + "\n")
	inBuf.WriteString(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}` + "\n")
	inBuf.WriteString(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"blazium_search","arguments":{"query":"viewport"}}}` + "\n")
	inBuf.WriteString(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"blazium_execute","arguments":{"code":"return blazium.viewport.capture();"}}}` + "\n")

	var outBuf bytes.Buffer
	stdioSrv := NewStdioServer(client, "test")
	if err := stdioSrv.Serve(context.Background(), &inBuf, &outBuf); err != nil {
		t.Fatalf("stdio serve failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(outBuf.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 JSON-RPC responses, got %d:\n%s", len(lines), outBuf.String())
	}

	byID := map[float64]map[string]any{}
	for _, line := range lines {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("invalid json response: %v", err)
		}
		byID[m["id"].(float64)] = m
	}

	toolsList := byID[2]["result"].(map[string]any)["tools"].([]any)
	if len(toolsList) != 3 {
		t.Fatalf("expected exactly 3 Code-Mode MCP tools, got %d", len(toolsList))
	}

	execContent := byID[4]["result"].(map[string]any)["content"].([]any)
	if len(execContent) != 2 {
		t.Fatalf("expected text + native image content blocks, got %d", len(execContent))
	}
	imgBlock := execContent[1].(map[string]any)
	if imgBlock["type"] != "image" || imgBlock["mimeType"] != "image/png" {
		t.Fatalf("unexpected MCP image block: %#v", imgBlock)
	}
}
