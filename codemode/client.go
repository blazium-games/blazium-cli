package codemode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Policy configures client-side tool execution guardrails.
type Policy struct {
	ReadOnly   bool
	NoEval     bool
	AllowQuit  bool
	AllowTools []string // glob patterns; if non-empty, tool must match at least one
	DenyTools  []string // glob patterns; takes precedence over AllowTools
}

// Check verifies whether tool may be executed under this policy.
func (p Policy) Check(toolName string, toolDef ToolDef, known bool) error {
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(toolName)), "blazium_")

	for _, pat := range p.DenyTools {
		if matchGlob(pat, toolName) || matchGlob(pat, clean) {
			return fmt.Errorf("denied: tool %q is blocked by --deny-tool %q", toolName, pat)
		}
	}
	if len(p.AllowTools) > 0 {
		allowed := false
		for _, pat := range p.AllowTools {
			if matchGlob(pat, toolName) || matchGlob(pat, clean) {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("denied: tool %q is not permitted by --allow-tool policy", toolName)
		}
	}
	if !p.AllowQuit && isQuitTool(clean) {
		return fmt.Errorf("denied: %q requires --allow-quit", toolName)
	}
	if p.NoEval && isEvalTool(clean) {
		return fmt.Errorf("denied: %q is disabled by --no-eval", toolName)
	}
	if p.ReadOnly {
		if known {
			if !toolDef.IsReadOnly() {
				return fmt.Errorf("denied: %q is not read-only (--read-only active)", toolName)
			}
		} else {
			if !(ToolDef{Name: toolName}).IsReadOnly() {
				return fmt.Errorf("denied: %q is not known to be read-only (--read-only active)", toolName)
			}
		}
	}
	return nil
}

func isQuitTool(clean string) bool {
	return clean == "editor_quit" || clean == "quit_editor" || clean == "quit" || strings.HasSuffix(clean, "_quit")
}

func isEvalTool(clean string) bool {
	return clean == "eval" || clean == "debug_eval" || clean == "runtime_eval" ||
		strings.Contains(clean, "_eval") || clean == "execute_gdscript"
}

func matchGlob(pattern, name string) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	n := strings.ToLower(strings.TrimSpace(name))
	if p == "" {
		return false
	}
	if p == "*" {
		return true
	}
	if ok, err := path.Match(p, n); err == nil && ok {
		return true
	}
	return p == n
}

// ClientConfig configures the HTTP MCP connection to a running Blazium Editor.
type ClientConfig struct {
	Endpoint   string        // e.g. http://127.0.0.1:6506/mcp
	Token      string        // optional bearer token
	Timeout    time.Duration // per-request HTTP timeout
	MaxRetries int           // retries for idempotent read-only tools on transient errors
	CachePath  string        // offline catalog cache path
	Policy     Policy
}

// DefaultClientConfig returns localhost defaults for JustAMCPServer.
func DefaultClientConfig() ClientConfig {
	return ClientConfig{
		Endpoint:   "http://127.0.0.1:6506/mcp",
		Timeout:    30 * time.Second,
		MaxRetries: 2,
		CachePath:  DefaultCachePath(),
	}
}

// CallResult is the normalized result of invoking a Blazium MCP tool.
type CallResult struct {
	Data    any           `json:"data"`
	Images  []StoredImage `json:"images,omitempty"`
	IsError bool          `json:"is_error,omitempty"`
	RawText string        `json:"raw_text,omitempty"`
}

// MCPClient manages lazy connection, catalog sync, policy checks, image redaction,
// cancellation propagation, and safe read-only retries against JustAMCPServer.
type MCPClient struct {
	Cfg     ClientConfig
	Catalog *Catalog
	Images  *ImageStore
	HTTP    *http.Client

	mu          sync.Mutex
	initialized bool
	sessionID   string
	reqID       atomic.Int64
}

// NewMCPClient creates a lazy MCP client that does not block on startup.
func NewMCPClient(cfg ClientConfig) *MCPClient {
	if cfg.Endpoint == "" {
		cfg.Endpoint = "http://127.0.0.1:6506/mcp"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	client := &MCPClient{
		Cfg:     cfg,
		Catalog: NewCatalog(cfg.CachePath),
		Images:  NewImageStore(),
		HTTP: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
	// Older editors may still be finishing a previous connection's request
	// when another CLI process starts. Avoid reusing the same short sequence.
	client.reqID.Store(rand.Int64N(1 << 30))
	return client
}

// MCPAccessError distinguishes an editor that answered from a missing instance.
// Never include the response body, address or session credentials in this error.
type MCPAccessError struct {
	Status int
}

func (e *MCPAccessError) Error() string {
	if e.Status == http.StatusUnauthorized {
		return "denied: editor MCP returned HTTP 401. Check the current editor token in your client’s private settings."
	}
	return "denied: editor MCP returned HTTP 403. Check access for this editor session."
}

func isAccessError(err error) bool {
	var access *MCPAccessError
	return errors.As(err, &access)
}

// EnsureConnected lazily initializes the MCP HTTP session and refreshes the tool catalog.
func (c *MCPClient) EnsureConnected(ctx context.Context) error {
	return c.connect(ctx, false)
}

// A cold connection already refreshes the catalog. Explicit refreshes require
// a successful sync, while ordinary connections can use cached metadata.
func (c *MCPClient) connect(ctx context.Context, refresh bool) error {
	c.mu.Lock()
	if c.initialized {
		c.mu.Unlock()
		if refresh {
			return c.RefreshCatalog(ctx)
		}
		return nil
	}
	c.mu.Unlock()

	if _, err := c.rpcCall(ctx, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    "blazium-cli-codemode",
			"version": "1.0.0",
		},
	}); err != nil {
		if isAccessError(err) {
			return err
		}
		return fmt.Errorf("no_instance: failed to connect to Blazium MCP at %s: %w", c.Cfg.Endpoint, err)
	}
	if err := c.rpcNotify(ctx, "notifications/initialized", map[string]any{}); isAccessError(err) {
		return err
	}

	// Keep offline catalog fallback for transient failures. An explicit denial
	// must reach the caller before attempting any tool.
	if err := c.RefreshCatalog(ctx); err != nil && (refresh || isAccessError(err)) {
		return err
	}

	c.mu.Lock()
	c.initialized = true
	c.mu.Unlock()
	return nil
}

// RefreshCatalog follows opaque editor cursors and publishes only a complete
// snapshot. A failed later page must not replace a usable offline catalog.
func (c *MCPClient) RefreshCatalog(ctx context.Context) error {
	// Bound the whole refresh, including a server that keeps issuing new cursors.
	const maxPages = 128
	ctx, cancel := context.WithTimeout(ctx, c.Cfg.Timeout)
	defer cancel()

	params := map[string]any{}
	seen := make(map[string]bool)
	var tools []ToolDef
	for range maxPages {
		res, err := c.rpcCall(ctx, "tools/list", params)
		if err != nil {
			return err
		}
		if res["tools"] == nil {
			return errors.New("remote_error: missing tools in editor catalog")
		}
		raw, err := json.Marshal(res["tools"])
		if err != nil {
			return err
		}
		var page []ToolDef
		if err := json.Unmarshal(raw, &page); err != nil {
			return err
		}
		for _, tool := range page {
			if strings.TrimSpace(tool.Name) == "" {
				return errors.New("remote_error: unnamed tool in editor catalog")
			}
		}
		tools = append(tools, page...)
		next, ok := res["nextCursor"].(string)
		if !ok && res["nextCursor"] != nil {
			return errors.New("remote_error: invalid editor catalog cursor")
		}
		if next == "" {
			if err := ctx.Err(); err != nil {
				return err
			}
			if len(tools) > 0 {
				c.Catalog.Update(tools, c.Cfg.Endpoint, true)
			}
			return nil
		}
		if seen[next] {
			return errors.New("remote_error: repeated editor catalog cursor")
		}
		seen[next] = true
		params["cursor"] = next
	}
	return errors.New("remote_error: editor catalog page limit exceeded")
}

// CallTool validates policy & arguments, invokes tools/call with safe read-only retry
// and cancellation propagation, and redacts any inline base64 images into ImageStore.
func (c *MCPClient) CallTool(ctx context.Context, toolName string, args map[string]any) (*CallResult, error) {
	toolDef, known := c.Catalog.Get(toolName)
	resolvedName := toolName
	if known {
		resolvedName = toolDef.Name
	}

	if err := c.Cfg.Policy.Check(resolvedName, toolDef, known); err != nil {
		return nil, err
	}

	if err := c.EnsureConnected(ctx); err != nil {
		return nil, err
	}
	// Re-resolve after live catalog sync if not previously known.
	if !known {
		if t, ok := c.Catalog.Get(toolName); ok {
			toolDef = t
			known = true
			resolvedName = t.Name
			if err := c.Cfg.Policy.Check(resolvedName, toolDef, true); err != nil {
				return nil, err
			}
		}
	}

	normalized, err := ValidateAndNormalizeArgs(toolDef, args)
	if err != nil {
		return nil, err
	}

	readOnly := toolDef.IsReadOnly()
	maxAttempts := 1
	if readOnly && c.Cfg.MaxRetries > 0 {
		maxAttempts = 1 + c.Cfg.MaxRetries
	}

	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("cancelled: %w", err)
		}
		res, err := c.rpcCall(ctx, "tools/call", map[string]any{
			"name":      resolvedName,
			"arguments": normalized,
		})
		if err == nil {
			return c.parseToolCallResult(res), nil
		}
		lastErr = err
		if !isTransientNetErr(err) {
			return nil, err
		}
		if !readOnly {
			return nil, fmt.Errorf("outcome_unknown: connection interrupted during mutating tool %q (not retried): %w", resolvedName, err)
		}
		// Reset initialized flag so next retry re-establishes session if editor restarted.
		c.mu.Lock()
		c.initialized = false
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("cancelled: %w", ctx.Err())
		case <-time.After(time.Duration(attempt+1) * 150 * time.Millisecond):
		}
	}
	return nil, lastErr
}

func (c *MCPClient) parseToolCallResult(res map[string]any) *CallResult {
	out := &CallResult{}
	if isErr, ok := res["isError"].(bool); ok {
		out.IsError = isErr
	}

	var attached []StoredImage
	var textParts []string

	if content, ok := res["content"].([]any); ok {
		for _, item := range content {
			blk, ok := item.(map[string]any)
			if !ok {
				continue
			}
			btype, _ := blk["type"].(string)
			switch btype {
			case "image":
				data, _ := blk["data"].(string)
				mime, _ := blk["mimeType"].(string)
				if data != "" {
					img := c.Images.Put(mime, data, asInt(blk["width"]), asInt(blk["height"]))
					appendAttached(&attached, img)
				}
			case "text":
				if txt, ok := blk["text"].(string); ok {
					textParts = append(textParts, txt)
				}
			}
		}
	}

	joined := strings.Join(textParts, "\n")
	out.RawText = joined

	if sc, ok := res["structuredContent"]; ok && sc != nil {
		out.Data = c.Images.RedactValue(sc, &attached)
		out.Images = attached
		return out
	}

	if joined != "" {
		var parsed any
		if err := json.Unmarshal([]byte(joined), &parsed); err == nil {
			out.Data = c.Images.RedactValue(parsed, &attached)
			out.Images = attached
			return out
		}
		out.Data = joined
		out.Images = attached
		return out
	}

	out.Data = c.Images.RedactValue(res, &attached)
	out.Images = attached
	return out
}

func (c *MCPClient) checkAccess(status int) error {
	if status != http.StatusUnauthorized && status != http.StatusForbidden {
		return nil
	}
	c.mu.Lock()
	c.initialized = false
	c.sessionID = ""
	c.mu.Unlock()
	return &MCPAccessError{Status: status}
}

func (c *MCPClient) rpcCall(ctx context.Context, method string, params map[string]any) (map[string]any, error) {
	id := c.reqID.Add(1)
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Cfg.Endpoint, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Close = true
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if c.Cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Cfg.Token)
	}
	c.mu.Lock()
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}
	c.mu.Unlock()

	resp, err := c.HTTP.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			go c.sendCancelledNotification(id, "client cancelled request")
			return nil, fmt.Errorf("cancelled: %w", err)
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			go c.sendCancelledNotification(id, "request timed out")
			return nil, fmt.Errorf("timeout: %w", err)
		}
		return nil, err
	}
	defer resp.Body.Close()
	if err := c.checkAccess(resp.StatusCode); err != nil {
		return nil, err
	}

	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		c.mu.Lock()
		c.sessionID = sid
		c.mu.Unlock()
	}

	var body []byte
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/event-stream") {
		body, err = readFirstSSEResponse(resp.Body)
	} else {
		body, err = io.ReadAll(resp.Body)
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 500 {
		return nil, &transientHTTPError{status: resp.StatusCode, body: string(body)}
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("remote_error: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	// Handle SSE wrapper ("data: {...}") if returned by Streamable HTTP transport.
	jsonBody := extractJSONFromResponse(body)
	var rpcResp struct {
		Result map[string]any `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(jsonBody, &rpcResp); err != nil {
		return nil, fmt.Errorf("remote_error: invalid JSON-RPC response: %w", err)
	}
	if rpcResp.Error != nil {
		return nil, fmt.Errorf("remote_error: [%d] %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	if rpcResp.Result == nil {
		rpcResp.Result = map[string]any{}
	}
	return rpcResp.Result, nil
}

func (c *MCPClient) rpcNotify(ctx context.Context, method string, params map[string]any) error {
	payload := map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Cfg.Endpoint, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Close = true
	req.Header.Set("Content-Type", "application/json")
	if c.Cfg.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Cfg.Token)
	}
	c.mu.Lock()
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}
	c.mu.Unlock()
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	return c.checkAccess(resp.StatusCode)
}

func (c *MCPClient) sendCancelledNotification(requestID int64, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = c.rpcNotify(ctx, "notifications/cancelled", map[string]any{
		"requestId": requestID,
		"reason":    reason,
	})
}

func readFirstSSEResponse(r io.Reader) ([]byte, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if !bytes.HasPrefix(line, []byte("data:")) {
			continue
		}
		cand := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
		if len(cand) == 0 || cand[0] != '{' {
			continue
		}
		cp := append([]byte(nil), cand...)
		var probe struct {
			ID     any            `json:"id"`
			Result map[string]any `json:"result"`
			Error  any            `json:"error"`
		}
		if json.Unmarshal(cp, &probe) == nil && (probe.Result != nil || probe.Error != nil) {
			return cp, nil
		}
	}
	// A progress notification is not a result, even if it was the last frame.
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return nil, io.EOF
}

func extractJSONFromResponse(body []byte) []byte {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		return trimmed
	}
	// Parse SSE lines, taking the last non-empty "data: {...}" JSON frame.
	var last []byte
	for _, line := range bytes.Split(trimmed, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte("data:")) {
			cand := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:")))
			if len(cand) > 0 && cand[0] == '{' {
				last = cand
			}
		}
	}
	if len(last) > 0 {
		return last
	}
	return trimmed
}

type transientHTTPError struct {
	status int
	body   string
}

func (e *transientHTTPError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.status, strings.TrimSpace(e.body))
}

func isTransientNetErr(err error) bool {
	if err == nil {
		return false
	}
	var te *transientHTTPError
	if errors.As(err, &te) {
		return te.status == 502 || te.status == 503 || te.status == 504
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe")
}
