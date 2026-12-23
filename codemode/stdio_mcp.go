package codemode

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// StdioServer serves the 3-tool Blazium Code-Mode MCP surface over NDJSON stdio
// (`blazium_search`, `blazium_inspect`, `blazium_execute`), with cancellation tracking
// and native MCP ImageContent attachment.
type StdioServer struct {
	Client  *MCPClient
	Runtime *Runtime
	Version string

	writeMu  sync.Mutex
	cancelMu sync.Mutex
	inFlight map[string]context.CancelFunc
}

// NewStdioServer constructs a stdio MCP server backed by client and runtime.
func NewStdioServer(client *MCPClient, version string) *StdioServer {
	if version == "" {
		version = "1.0.0"
	}
	return &StdioServer{
		Client:   client,
		Runtime:  NewRuntime(client),
		Version:  version,
		inFlight: make(map[string]context.CancelFunc),
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve runs the NDJSON MCP stdio loop until EOF or ctx cancellation.
func (s *StdioServer) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	scanner := bufio.NewScanner(r)
	// Support large Code-Mode scripts / responses up to 16 MB per line.
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	var wg sync.WaitGroup
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.writeJSON(w, rpcResponse{
				JSONRPC: "2.0",
				ID:      json.RawMessage("null"),
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}

		// Handle cancellation immediately on the reader goroutine so in-flight tools abort fast.
		if req.Method == "notifications/cancelled" {
			s.handleCancelNotification(req.Params)
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			// Other notifications (e.g. notifications/initialized) require no response.
			continue
		}

		reqCtx, cancel := context.WithCancel(ctx)
		idKey := string(req.ID)
		s.trackCancel(idKey, cancel)

		wg.Add(1)
		go func(rq rpcRequest, rCtx context.Context, key string, doneCancel context.CancelFunc) {
			defer wg.Done()
			defer doneCancel()
			defer s.untrackCancel(key)
			resp := s.handleRequest(rCtx, rq)
			s.writeJSON(w, resp)
		}(req, reqCtx, idKey, cancel)
	}
	wg.Wait()
	return scanner.Err()
}

func (s *StdioServer) trackCancel(idKey string, cancel context.CancelFunc) {
	s.cancelMu.Lock()
	s.inFlight[idKey] = cancel
	s.cancelMu.Unlock()
}

func (s *StdioServer) untrackCancel(idKey string) {
	s.cancelMu.Lock()
	delete(s.inFlight, idKey)
	s.cancelMu.Unlock()
}

func (s *StdioServer) handleCancelNotification(params json.RawMessage) {
	var p struct {
		RequestID json.RawMessage `json:"requestId"`
	}
	if err := json.Unmarshal(params, &p); err != nil || len(p.RequestID) == 0 {
		return
	}
	s.cancelMu.Lock()
	cancel := s.inFlight[string(p.RequestID)]
	s.cancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *StdioServer) writeJSON(w io.Writer, resp rpcResponse) {
	b, err := json.Marshal(resp)
	if err != nil {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, _ = w.Write(append(b, '\n'))
}

func (s *StdioServer) handleRequest(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities": map[string]any{
					"tools": map[string]any{"listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    "blazium-cli-codemode",
					"version": s.Version,
				},
			},
		}
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "resources/list":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"resources": []any{}}}
	case "prompts/list":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"prompts": []any{}}}
	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": s.codeModeTools()},
		}
	case "tools/call":
		return s.handleToolsCall(ctx, req)
	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func (s *StdioServer) codeModeTools() []map[string]any {
	return []map[string]any{
		{
			"name":        "blazium_search",
			"description": "Search the Blazium Editor MCP tool catalog by keyword, namespace, or read-only filter. Works offline from cached catalog and syncs automatically when an editor is running.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":     map[string]any{"type": "string", "description": "Search keywords (e.g. 'breakpoint', 'spriteframes', 'shader', 'tilemap')"},
					"namespace": map[string]any{"type": "string", "description": "Optional namespace filter (e.g. 'debug', 'scene', 'node', 'spriteframes', 'tilemap')"},
					"read_only": map[string]any{"type": "boolean", "description": "If true, return only read-only tools"},
					"limit":     map[string]any{"type": "integer", "description": "Max results (default 20, max 100)"},
					"refresh":   map[string]any{"type": "boolean", "description": "If true, attempt to refresh tool catalog from the live editor first"},
				},
			},
			"annotations": map[string]any{
				"readOnlyHint":    true,
				"destructiveHint": false,
				"idempotentHint":  true,
				"openWorldHint":   false,
			},
		},
		{
			"name":        "blazium_inspect",
			"description": "Inspect the full JSON input schema, annotations, and JavaScript call signature (blazium.<namespace>.<method>) for one or more Blazium MCP tools.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"tool":  map[string]any{"type": "string", "description": "Single tool name or namespace.method (e.g. 'debug_breakpoint_set' or 'debug.breakpointSet')"},
					"tools": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional list of tool names to inspect together"},
				},
			},
			"annotations": map[string]any{
				"readOnlyHint":    true,
				"destructiveHint": false,
				"idempotentHint":  true,
				"openWorldHint":   false,
			},
		},
		{
			"name":        "blazium_execute",
			"description": "Execute a JavaScript program inside the embedded Blazium Code-Mode runtime with full access to `blazium.<namespace>.<method>(args)` and `blazium.call(name, args)`. Composes multiple editor queries/edits in a single turn and attaches captured screenshots as native MCP images.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"code"},
				"properties": map[string]any{
					"code":       map[string]any{"type": "string", "description": "JavaScript code to execute. Top-level `return ...` or final expression is returned as JSON."},
					"timeout_ms": map[string]any{"type": "integer", "description": "Execution timeout in milliseconds (default 30000, max 120000)"},
				},
			},
			"annotations": map[string]any{
				"readOnlyHint":    s.Client.Cfg.Policy.ReadOnly,
				"destructiveHint": false,
				"idempotentHint":  false,
				"openWorldHint":   true,
			},
		},
	}
}

func (s *StdioServer) handleToolsCall(ctx context.Context, req rpcRequest) rpcResponse {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32602, Message: "invalid params: " + err.Error()},
		}
	}
	if p.Arguments == nil {
		p.Arguments = map[string]any{}
	}

	switch p.Name {
	case "blazium_search":
		return s.callSearch(ctx, req.ID, p.Arguments)
	case "blazium_inspect":
		return s.callInspect(ctx, req.ID, p.Arguments)
	case "blazium_execute":
		return s.callExecute(ctx, req.ID, p.Arguments)
	default:
		return toolErrorResponse(req.ID, fmt.Sprintf("validation: unknown tool %q (expected blazium_search, blazium_inspect, or blazium_execute)", p.Name))
	}
}

func (s *StdioServer) callSearch(ctx context.Context, id json.RawMessage, args map[string]any) rpcResponse {
	if refresh, _ := args["refresh"].(bool); refresh {
		err := s.Client.EnsureConnected(ctx)
		if err == nil {
			err = s.Client.RefreshCatalog(ctx)
		}
		if isAccessError(err) {
			return toolErrorResponse(id, err.Error())
		}
	}
	query, _ := args["query"].(string)
	ns, _ := args["namespace"].(string)
	readOnly, _ := args["read_only"].(bool)
	limit := asInt(args["limit"])
	if limit <= 0 {
		limit = 20
	}
	results := s.Client.Catalog.Search(query, ns, readOnly, limit)
	payload := map[string]any{
		"results":    results,
		"count":      len(results),
		"namespaces": s.Client.Catalog.Namespaces(),
		"catalog":    s.Client.Catalog.Meta(),
	}
	return toolJSONResponse(id, payload, nil, false)
}

func (s *StdioServer) callInspect(ctx context.Context, id json.RawMessage, args map[string]any) rpcResponse {
	var names []string
	if single, ok := args["tool"].(string); ok && strings.TrimSpace(single) != "" {
		names = append(names, single)
	}
	if list, ok := args["tools"].([]any); ok {
		for _, item := range list {
			if str, ok := item.(string); ok && strings.TrimSpace(str) != "" {
				names = append(names, str)
			}
		}
	}
	if len(names) == 0 {
		return toolErrorResponse(id, "validation: blazium_inspect requires 'tool' or 'tools'")
	}

	found := make([]InspectResult, 0, len(names))
	missing := make([]string, 0)
	for _, n := range names {
		if info, ok := s.Client.Catalog.Inspect(n); ok {
			found = append(found, info)
		} else {
			missing = append(missing, n)
		}
	}
	// If anything was missing and editor hasn't been synced yet, try live sync once.
	if len(missing) > 0 {
		if err := s.Client.EnsureConnected(ctx); err == nil {
			stillMissing := make([]string, 0)
			for _, n := range missing {
				if info, ok := s.Client.Catalog.Inspect(n); ok {
					found = append(found, info)
				} else {
					stillMissing = append(stillMissing, n)
				}
			}
			missing = stillMissing
		} else if isAccessError(err) {
			return toolErrorResponse(id, err.Error())
		}
	}

	payload := map[string]any{
		"tools":   found,
		"missing": missing,
	}
	return toolJSONResponse(id, payload, nil, false)
}

func (s *StdioServer) callExecute(ctx context.Context, id json.RawMessage, args map[string]any) rpcResponse {
	code, _ := args["code"].(string)
	if strings.TrimSpace(code) == "" {
		return toolErrorResponse(id, "validation: blazium_execute requires non-empty 'code'")
	}
	timeoutMS := asInt(args["timeout_ms"])
	if timeoutMS <= 0 {
		timeoutMS = 30000
	}
	if timeoutMS > 120000 {
		timeoutMS = 120000
	}

	res, err := s.Runtime.Execute(ctx, code, time.Duration(timeoutMS)*time.Millisecond)
	if err != nil {
		errPayload := map[string]any{
			"error": err.Error(),
		}
		if res != nil {
			if len(res.Logs) > 0 {
				errPayload["logs"] = res.Logs
			}
			errPayload["duration_ms"] = res.DurationMS
		}
		return toolJSONResponse(id, errPayload, nil, true)
	}
	return toolJSONResponse(id, res, res.Images, false)
}

func toolJSONResponse(id json.RawMessage, payload any, images []StoredImage, isError bool) rpcResponse {
	b, _ := json.MarshalIndent(payload, "", "  ")
	content := []any{
		map[string]any{
			"type": "text",
			"text": string(b),
		},
	}
	for _, img := range images {
		if img.DataBase64 == "" {
			continue
		}
		content = append(content, MCPImageContent{
			Type:     "image",
			Data:     img.DataBase64,
			MimeType: img.MimeType,
		})
	}
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result: map[string]any{
			"content": content,
			"isError": isError,
		},
	}
}

func toolErrorResponse(id json.RawMessage, message string) rpcResponse {
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result: map[string]any{
			"content": []any{
				map[string]any{
					"type": "text",
					"text": message,
				},
			},
			"isError": true,
		},
	}
}
