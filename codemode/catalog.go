package codemode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ToolAnnotations mirrors MCP ToolAnnotations metadata emitted by JustAMCP.
type ToolAnnotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    *bool  `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool  `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool  `json:"idempotentHint,omitempty"`
	OpenWorldHint   *bool  `json:"openWorldHint,omitempty"`
}

// ToolDef represents one Blazium MCP tool definition.
type ToolDef struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	InputSchema map[string]any   `json:"inputSchema,omitempty"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
	Category    string           `json:"category,omitempty"`
}

// IsReadOnly reports whether the tool is annotated or heuristically known as read-only.
func (t ToolDef) IsReadOnly() bool {
	if t.Annotations != nil && t.Annotations.ReadOnlyHint != nil {
		return *t.Annotations.ReadOnlyHint
	}
	name := strings.TrimPrefix(strings.ToLower(t.Name), "blazium_")
	readPrefixes := []string{
		"get_", "list_", "read_", "find_", "search_", "inspect", "status",
		"info", "outline", "validate_", "check_", "query_",
	}
	for _, p := range readPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	readSuffixes := []string{
		"_list", "_get", "_info", "_status", "_current", "_stack", "_vars",
		"_errors", "_find", "_inspect", "_outline", "_patterns",
	}
	for _, s := range readSuffixes {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	return false
}

// IsDestructive reports whether the tool carries destructiveHint=true.
func (t ToolDef) IsDestructive() bool {
	return t.Annotations != nil && t.Annotations.DestructiveHint != nil && *t.Annotations.DestructiveHint
}

// NamespaceAndMethod splits a tool name like "spriteframes_add_frame" or "blazium_debug_pause"
// into a JS namespace ("spriteframes" / "debug") and camelCase method ("addFrame" / "pause").
func NamespaceAndMethod(toolName string) (string, string) {
	clean := strings.TrimPrefix(strings.TrimSpace(toolName), "blazium_")
	if clean == "" {
		return "core", "call"
	}
	parts := strings.Split(clean, "_")
	if len(parts) == 1 {
		return "core", snakeToCamel(parts[0])
	}
	ns := parts[0]
	method := snakeToCamel(strings.Join(parts[1:], "_"))
	return ns, method
}

func snakeToCamel(s string) string {
	parts := strings.Split(s, "_")
	if len(parts) == 0 {
		return s
	}
	var b strings.Builder
	for i, p := range parts {
		if p == "" {
			continue
		}
		if i == 0 {
			b.WriteString(strings.ToLower(p))
		} else {
			b.WriteString(strings.ToUpper(p[:1]))
			b.WriteString(strings.ToLower(p[1:]))
		}
	}
	return b.String()
}

// CatalogCacheFile is persisted to disk for offline blazium_search / blazium_inspect.
type CatalogCacheFile struct {
	UpdatedAt time.Time `json:"updated_at"`
	SourceURL string    `json:"source_url,omitempty"`
	Tools     []ToolDef `json:"tools"`
}

// Catalog indexes Blazium MCP tools and supports ranked search, inspect, and disk caching.
type Catalog struct {
	mu        sync.RWMutex
	tools     map[string]ToolDef
	byNS      map[string][]ToolDef
	source    string
	updatedAt time.Time
	cachePath string
}

// DefaultCachePath returns the platform config path for the offline MCP catalog cache.
func DefaultCachePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "blazium", "mcp-catalog-cache.json")
}

// NewCatalog initializes a catalog seeded from cachePath if present, falling back to built-in descriptors.
func NewCatalog(cachePath string) *Catalog {
	if cachePath == "" {
		cachePath = DefaultCachePath()
	}
	c := &Catalog{
		tools:     make(map[string]ToolDef),
		byNS:      make(map[string][]ToolDef),
		cachePath: cachePath,
	}
	if err := c.LoadCache(); err != nil || len(c.tools) == 0 {
		c.Update(builtinFallbackTools(), "builtin-fallback", false)
	}
	return c
}

// Update replaces the indexed tool set and optionally writes it to the disk cache.
func (c *Catalog) Update(tools []ToolDef, source string, persist bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.tools = make(map[string]ToolDef, len(tools))
	c.byNS = make(map[string][]ToolDef)
	for _, t := range tools {
		if t.Name == "" {
			continue
		}
		ns, _ := NamespaceAndMethod(t.Name)
		if t.Category == "" {
			t.Category = ns
		}
		c.tools[t.Name] = t
		c.byNS[ns] = append(c.byNS[ns], t)
	}
	for ns := range c.byNS {
		sort.Slice(c.byNS[ns], func(i, j int) bool {
			return c.byNS[ns][i].Name < c.byNS[ns][j].Name
		})
	}
	c.source = source
	c.updatedAt = time.Now().UTC()

	if persist && c.cachePath != "" {
		_ = c.saveCacheLocked()
	}
}

func (c *Catalog) saveCacheLocked() error {
	if err := os.MkdirAll(filepath.Dir(c.cachePath), 0o755); err != nil {
		return err
	}
	all := make([]ToolDef, 0, len(c.tools))
	for _, t := range c.tools {
		all = append(all, t)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	payload := CatalogCacheFile{
		UpdatedAt: c.updatedAt,
		SourceURL: c.source,
		Tools:     all,
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.cachePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.cachePath)
}

// LoadCache loads cached tool definitions from disk if present.
func (c *Catalog) LoadCache() error {
	if c.cachePath == "" {
		return os.ErrNotExist
	}
	b, err := os.ReadFile(c.cachePath)
	if err != nil {
		return err
	}
	var payload CatalogCacheFile
	if err := json.Unmarshal(b, &payload); err != nil {
		return err
	}
	if len(payload.Tools) == 0 {
		return os.ErrNotExist
	}
	c.Update(payload.Tools, "cache:"+payload.SourceURL, false)
	c.mu.Lock()
	c.updatedAt = payload.UpdatedAt
	c.mu.Unlock()
	return nil
}

// Get retrieves a single tool by exact name (also tolerating missing/present "blazium_" prefix).
func (c *Catalog) Get(name string) (ToolDef, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if t, ok := c.tools[name]; ok {
		return t, true
	}
	if strings.HasPrefix(name, "blazium_") {
		if t, ok := c.tools[strings.TrimPrefix(name, "blazium_")]; ok {
			return t, true
		}
	} else {
		if t, ok := c.tools["blazium_"+name]; ok {
			return t, true
		}
	}
	return ToolDef{}, false
}

// Namespaces returns sorted namespace names with tool counts.
func (c *Catalog) Namespaces() map[string]int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make(map[string]int, len(c.byNS))
	for ns, list := range c.byNS {
		out[ns] = len(list)
	}
	return out
}

// All returns all known tools sorted by name.
func (c *Catalog) All() []ToolDef {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]ToolDef, 0, len(c.tools))
	for _, t := range c.tools {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// SearchResult is a compact search entry returned by blazium_search.
type SearchResult struct {
	Name        string `json:"name"`
	Namespace   string `json:"namespace"`
	JSCall      string `json:"js_call"`
	Description string `json:"description"`
	ReadOnly    bool   `json:"read_only"`
	Destructive bool   `json:"destructive,omitempty"`
	Score       int    `json:"score,omitempty"`
}

// Search finds tools matching query, optional namespace/category, and optional readOnly filter.
func (c *Catalog) Search(query, namespace string, readOnlyOnly bool, limit int) []SearchResult {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	q := strings.ToLower(strings.TrimSpace(query))
	nsFilter := strings.ToLower(strings.TrimSpace(namespace))
	tokens := strings.Fields(q)

	c.mu.RLock()
	defer c.mu.RUnlock()

	var results []SearchResult
	for _, t := range c.tools {
		ns, method := NamespaceAndMethod(t.Name)
		if nsFilter != "" && strings.ToLower(ns) != nsFilter && strings.ToLower(t.Category) != nsFilter {
			continue
		}
		if readOnlyOnly && !t.IsReadOnly() {
			continue
		}
		score := scoreTool(t, ns, method, q, tokens)
		if q != "" && score == 0 {
			continue
		}
		results = append(results, SearchResult{
			Name:        t.Name,
			Namespace:   ns,
			JSCall:      "blazium." + ns + "." + method + "(args)",
			Description: t.Description,
			ReadOnly:    t.IsReadOnly(),
			Destructive: t.IsDestructive(),
			Score:       score,
		})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return results[i].Name < results[j].Name
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}

func scoreTool(t ToolDef, ns, method, fullQuery string, tokens []string) int {
	if fullQuery == "" {
		return 1
	}
	nameLower := strings.ToLower(t.Name)
	descLower := strings.ToLower(t.Description)
	nsLower := strings.ToLower(ns)
	methodLower := strings.ToLower(method)

	score := 0
	if nameLower == fullQuery || nameLower == "blazium_"+fullQuery {
		score += 100
	}
	if strings.Contains(nameLower, fullQuery) {
		score += 40
	}
	if nsLower == fullQuery {
		score += 35
	}
	if strings.Contains(descLower, fullQuery) {
		score += 15
	}
	matchedTokens := 0
	for _, tok := range tokens {
		hit := false
		if strings.Contains(nameLower, tok) {
			score += 20
			hit = true
		}
		if strings.Contains(nsLower, tok) || strings.Contains(methodLower, tok) {
			score += 10
			hit = true
		}
		if strings.Contains(descLower, tok) {
			score += 5
			hit = true
		}
		if hit {
			matchedTokens++
		}
	}
	if len(tokens) > 1 && matchedTokens == len(tokens) {
		score += 25
	}
	return score
}

// InspectResult describes a tool's full contract for blazium_inspect.
type InspectResult struct {
	Name        string           `json:"name"`
	Namespace   string           `json:"namespace"`
	Method      string           `json:"method"`
	JSSignature string           `json:"js_signature"`
	Description string           `json:"description"`
	ReadOnly    bool             `json:"read_only"`
	Destructive bool             `json:"destructive"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
	InputSchema map[string]any   `json:"input_schema"`
}

// Inspect returns detailed metadata for a tool by exact name or ns.method notation.
func (c *Catalog) Inspect(nameOrJS string) (InspectResult, bool) {
	if t, ok := c.Get(nameOrJS); ok {
		return buildInspectResult(t), true
	}
	// Support "scene.getTree" or "blazium.scene.getTree"
	clean := strings.TrimPrefix(strings.TrimSpace(nameOrJS), "blazium.")
	if parts := strings.Split(clean, "."); len(parts) == 2 {
		targetNS := strings.ToLower(parts[0])
		targetMethod := strings.ToLower(parts[1])
		c.mu.RLock()
		defer c.mu.RUnlock()
		for _, t := range c.byNS[targetNS] {
			_, m := NamespaceAndMethod(t.Name)
			if strings.ToLower(m) == targetMethod {
				return buildInspectResult(t), true
			}
		}
	}
	return InspectResult{}, false
}

func buildInspectResult(t ToolDef) InspectResult {
	ns, method := NamespaceAndMethod(t.Name)
	schema := t.InputSchema
	if schema == nil {
		schema = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	return InspectResult{
		Name:        t.Name,
		Namespace:   ns,
		Method:      method,
		JSSignature: "blazium." + ns + "." + method + "(args)",
		Description: t.Description,
		ReadOnly:    t.IsReadOnly(),
		Destructive: t.IsDestructive(),
		Annotations: t.Annotations,
		InputSchema: schema,
	}
}

// Meta reports current catalog provenance and tool count.
func (c *Catalog) Meta() map[string]any {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return map[string]any{
		"tool_count":      len(c.tools),
		"namespace_count": len(c.byNS),
		"source":          c.source,
		"updated_at":      c.updatedAt.Format(time.RFC3339),
		"cache_path":      c.cachePath,
	}
}

func boolPtr(v bool) *bool { return &v }

// builtinFallbackTools seeds offline search/inspect when no editor has synced yet.
func builtinFallbackTools() []ToolDef {
	ro := &ToolAnnotations{ReadOnlyHint: boolPtr(true)}
	rw := &ToolAnnotations{ReadOnlyHint: boolPtr(false)}
	dest := &ToolAnnotations{ReadOnlyHint: boolPtr(false), DestructiveHint: boolPtr(true)}
	return []ToolDef{
		{Name: "editor_state", Description: "Read editor active scene, selection, play status, and open dialogs", Annotations: ro},
		{Name: "editor_dialog_close", Description: "Dismiss an active modal editor dialog", Annotations: rw},
		{Name: "scene_get_tree", Description: "Inspect the current scene node hierarchy", Annotations: ro},
		{Name: "scene_reload", Description: "Reload a scene from disk with script safety checks", Annotations: rw},
		{Name: "scene_extract", Description: "Extract a subtree into a reusable .tscn scene", Annotations: rw},
		{Name: "node_find", Description: "Search nodes in the active scene by name, class, group, or script", Annotations: ro},
		{Name: "node_fit_shape", Description: "Fit a CollisionShape2D/3D to visual bounds", Annotations: rw},
		{Name: "node_generate_collision", Description: "Generate static/convex/trimesh collision siblings", Annotations: rw},
		{Name: "batch_execute", Description: "Execute a validated multi-step tool batch with dry_run and UndoRedo rollback", Annotations: rw},
		{Name: "validate_shader", Description: "Compile-validate a .gdshader source without writing to disk", Annotations: ro},
		{Name: "create_shader", Description: "Create a compile-validated .gdshader file", Annotations: rw},
		{Name: "edit_shader", Description: "Edit a .gdshader file with compile-before-write validation", Annotations: rw},
		{Name: "visual_shader_edit", Description: "Atomically edit a VisualShader graph in memory before saving", Annotations: rw},
		{Name: "debug_run", Description: "Launch the project under the editor debugger", Annotations: rw},
		{Name: "debug_stop", Description: "Stop the running debug session", Annotations: rw},
		{Name: "debug_status", Description: "Inspect active debug sessions, pause state, and breakpoints", Annotations: ro},
		{Name: "debug_session_list", Description: "List active editor debugger sessions", Annotations: ro},
		{Name: "debug_session_current", Description: "Get the currently selected debugger session", Annotations: ro},
		{Name: "debug_session_select", Description: "Select an active debugger session by index", Annotations: rw},
		{Name: "debug_breakpoint_list", Description: "List all registered script breakpoints", Annotations: ro},
		{Name: "debug_breakpoint_set", Description: "Set a breakpoint at script path and line", Annotations: rw},
		{Name: "debug_breakpoint_clear", Description: "Clear one or all breakpoints", Annotations: rw},
		{Name: "debug_pause", Description: "Pause execution of the active debugged game", Annotations: rw},
		{Name: "debug_resume", Description: "Continue execution of a paused debugged game", Annotations: rw},
		{Name: "debug_step", Description: "Step over one line in the paused debugger", Annotations: rw},
		{Name: "debug_step_into", Description: "Step into the current call in the paused debugger", Annotations: rw},
		{Name: "debug_step_out", Description: "Step out of the current frame in the paused debugger", Annotations: rw},
		{Name: "debug_stack", Description: "Read stack frames of the paused debug session", Annotations: ro},
		{Name: "debug_frame_vars", Description: "Inspect locals, members, and globals for a stack frame", Annotations: ro},
		{Name: "debug_eval", Description: "Evaluate a GDScript expression in the active debug session", Annotations: rw},
		{Name: "debug_errors", Description: "Read captured debugger errors and warnings", Annotations: ro},
		{Name: "spriteframes_info", Description: "Inspect SpriteFrames animations and frames", Annotations: ro},
		{Name: "spriteframes_create", Description: "Create a new SpriteFrames resource", Annotations: rw},
		{Name: "tileset_info", Description: "Inspect TileSet sources, terrains, and patterns", Annotations: ro},
		{Name: "tileset_create", Description: "Create a new TileSet resource", Annotations: rw},
		{Name: "tilemap_flood_fill", Description: "Flood-fill cells on a TileMapLayer", Annotations: rw},
		{Name: "tilemap_convert_legacy", Description: "Convert a legacy TileMap to TileMapLayer nodes", Annotations: rw},
		{Name: "project_shader_global_list", Description: "List project global shader uniforms", Annotations: ro},
		{Name: "resource_inspect", Description: "Inspect a resource graph with deduplicated sub-resources", Annotations: ro},
		{Name: "script_outline", Description: "Extract classes, signals, exports, and functions from a GDScript file", Annotations: ro},
		{Name: "ui_build", Description: "Build a Control hierarchy from a declarative JSON spec", Annotations: rw},
		{Name: "animation_preset", Description: "Generate common animation tracks on an AnimationPlayer", Annotations: rw},
		{Name: "animation_tween", Description: "Generate a keyframed tween animation on an AnimationPlayer", Annotations: rw},
		{Name: "file_send", Description: "Write an inline base64 or text file inside res://", Annotations: rw},
		{Name: "file_get", Description: "Read a file inside res:// as text or base64", Annotations: ro},
		{Name: "editor_quit", Description: "Quit the running Blazium Editor process", Annotations: dest},
	}
}
