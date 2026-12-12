package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

// ExecResult is returned by Runtime.Execute after evaluating a JS Code-Mode script.
type ExecResult struct {
	Value      any           `json:"value"`
	Logs       []string      `json:"logs,omitempty"`
	Images     []StoredImage `json:"images,omitempty"`
	DurationMS int64         `json:"duration_ms"`
}

// Runtime wraps the pure-Go goja JavaScript engine bound to an MCPClient.
type Runtime struct {
	Client         *MCPClient
	DefaultTimeout time.Duration
}

// NewRuntime creates a goja Code-Mode runtime backed by client.
func NewRuntime(client *MCPClient) *Runtime {
	return &Runtime{
		Client:         client,
		DefaultTimeout: 30 * time.Second,
	}
}

// Execute runs JS code inside an isolated goja VM with `blazium.*` tool proxies,
// `console.log`/`warn`/`error`, and deterministic timeout/context interruption.
func (r *Runtime) Execute(ctx context.Context, code string, timeout time.Duration) (*ExecResult, error) {
	if strings.TrimSpace(code) == "" {
		return nil, fmt.Errorf("validation: code must not be empty")
	}
	if timeout <= 0 {
		timeout = r.DefaultTimeout
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}

	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	vm := goja.New()

	// Cancel/interrupt VM safely when execCtx expires or is cancelled.
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-execCtx.Done():
			if errors.Is(execCtx.Err(), context.DeadlineExceeded) {
				vm.Interrupt("timeout: JavaScript execution exceeded time limit")
			} else {
				vm.Interrupt("cancelled: JavaScript execution cancelled")
			}
		case <-done:
		}
	}()

	var (
		logsMu   sync.Mutex
		logs     []string
		attached []StoredImage
	)
	appendLog := func(level string, args ...any) {
		parts := make([]string, 0, len(args))
		for _, a := range args {
			switch v := a.(type) {
			case string:
				parts = append(parts, v)
			default:
				if b, err := json.Marshal(SanitizeForJSON(v)); err == nil {
					parts = append(parts, string(b))
				} else {
					parts = append(parts, fmt.Sprint(v))
				}
			}
		}
		line := strings.Join(parts, " ")
		if level != "" && level != "log" {
			line = "[" + level + "] " + line
		}
		logsMu.Lock()
		logs = append(logs, line)
		logsMu.Unlock()
	}

	// Bind console object.
	consoleObj := vm.NewObject()
	_ = consoleObj.Set("log", func(call goja.FunctionCall) goja.Value {
		appendLog("log", exportArgs(call.Arguments)...)
		return goja.Undefined()
	})
	_ = consoleObj.Set("info", func(call goja.FunctionCall) goja.Value {
		appendLog("info", exportArgs(call.Arguments)...)
		return goja.Undefined()
	})
	_ = consoleObj.Set("warn", func(call goja.FunctionCall) goja.Value {
		appendLog("warn", exportArgs(call.Arguments)...)
		return goja.Undefined()
	})
	_ = consoleObj.Set("error", func(call goja.FunctionCall) goja.Value {
		appendLog("error", exportArgs(call.Arguments)...)
		return goja.Undefined()
	})
	_ = vm.Set("console", consoleObj)

	// Helper invoking an MCP tool from JS.
	invokeTool := func(toolName string, argVal goja.Value) goja.Value {
		argsMap := map[string]any{}
		if argVal != nil && !goja.IsUndefined(argVal) && !goja.IsNull(argVal) {
			exported := argVal.Export()
			m, ok := exported.(map[string]any)
			if !ok {
				panic(vm.NewTypeError("validation: tool %q expects an object argument", toolName))
			}
			argsMap = m
		}
		res, err := r.Client.CallTool(execCtx, toolName, argsMap)
		if err != nil {
			panic(vm.NewGoError(err))
		}
		for _, img := range res.Images {
			appendAttached(&attached, img)
		}
		if res.IsError {
			msg := res.RawText
			if msg == "" {
				if b, err := json.Marshal(res.Data); err == nil {
					msg = string(b)
				}
			}
			panic(vm.NewGoError(fmt.Errorf("remote_error: %s", msg)))
		}
		return vm.ToValue(res.Data)
	}

	// Build root `blazium` helper object with built-in helpers + dynamic namespace proxies.
	blaziumObj := vm.NewObject()
	_ = blaziumObj.Set("call", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("validation: blazium.call(toolName, args?) requires toolName"))
		}
		name := call.Argument(0).String()
		var arg goja.Value
		if len(call.Arguments) >= 2 {
			arg = call.Argument(1)
		}
		return invokeTool(name, arg)
	})
	_ = blaziumObj.Set("search", func(call goja.FunctionCall) goja.Value {
		q := ""
		ns := ""
		limit := 20
		if len(call.Arguments) >= 1 && !goja.IsUndefined(call.Argument(0)) {
			q = call.Argument(0).String()
		}
		if len(call.Arguments) >= 2 && !goja.IsUndefined(call.Argument(1)) {
			ns = call.Argument(1).String()
		}
		if len(call.Arguments) >= 3 && !goja.IsUndefined(call.Argument(2)) {
			limit = int(call.Argument(2).ToInteger())
		}
		return vm.ToValue(r.Client.Catalog.Search(q, ns, false, limit))
	})
	_ = blaziumObj.Set("inspect", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			panic(vm.NewTypeError("validation: blazium.inspect(name) requires a tool name"))
		}
		info, ok := r.Client.Catalog.Inspect(call.Argument(0).String())
		if !ok {
			return goja.Null()
		}
		return vm.ToValue(info)
	})
	_ = blaziumObj.Set("sleep", func(call goja.FunctionCall) goja.Value {
		ms := int64(0)
		if len(call.Arguments) >= 1 {
			ms = call.Argument(0).ToInteger()
		}
		if ms < 0 {
			ms = 0
		}
		if ms > 10000 {
			ms = 10000
		}
		select {
		case <-execCtx.Done():
			panic(vm.NewGoError(fmt.Errorf("cancelled: sleep interrupted")))
		case <-time.After(time.Duration(ms) * time.Millisecond):
		}
		return goja.Undefined()
	})

	// Image handle helpers inside JS.
	imagesObj := vm.NewObject()
	_ = imagesObj.Set("list", func(call goja.FunctionCall) goja.Value {
		return vm.ToValue(r.Client.Images.List())
	})
	_ = imagesObj.Set("attach", func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 1 {
			return goja.Undefined()
		}
		id := call.Argument(0).String()
		if img, ok := r.Client.Images.Get(id); ok {
			appendAttached(&attached, img)
			return vm.ToValue(true)
		}
		return vm.ToValue(false)
	})
	_ = blaziumObj.Set("images", imagesObj)

	// Bind namespace proxy generator so `blazium.debug.pause()`, `blazium.scene.getTree()`,
	// `blazium.spriteframes.addFrame({...})`, etc. all work cleanly even for dynamically added tools!
	_ = vm.Set("__blazium_invoke", func(call goja.FunctionCall) goja.Value {
		ns := call.Argument(0).String()
		method := call.Argument(1).String()
		var arg goja.Value
		if len(call.Arguments) >= 3 {
			arg = call.Argument(2)
		}
		toolName := resolveNamespaceTool(r.Client.Catalog, ns, method)
		return invokeTool(toolName, arg)
	})
	_ = vm.Set("__blazium_root", blaziumObj)

	const proxyBootstrap = `
const blazium = new Proxy(__blazium_root, {
  get(target, prop) {
    if (prop in target) return target[prop];
    if (typeof prop !== 'string') return undefined;
    const ns = prop;
    return new Proxy({}, {
      get(_, method) {
        if (typeof method !== 'string') return undefined;
        return function(args) {
          return __blazium_invoke(ns, method, args);
        };
      }
    });
  }
});
`
	if _, err := vm.RunString(proxyBootstrap); err != nil {
		return nil, fmt.Errorf("internal: proxy bootstrap failed: %w", err)
	}

	// Execute user script: allow top-level `return ...` or bare expression.
	val, err := runScript(vm, code)
	if err != nil {
		if ie, ok := err.(*goja.InterruptedError); ok {
			return &ExecResult{
				Logs:       logs,
				Images:     attached,
				DurationMS: time.Since(start).Milliseconds(),
			}, fmt.Errorf("%v", ie.Value())
		}
		return &ExecResult{
			Logs:       logs,
			Images:     attached,
			DurationMS: time.Since(start).Milliseconds(),
		}, unwrapGojaError(err)
	}

	var exported any
	if val != nil && !goja.IsUndefined(val) && !goja.IsNull(val) {
		exported = SanitizeForJSON(val.Export())
	}

	return &ExecResult{
		Value:      exported,
		Logs:       logs,
		Images:     attached,
		DurationMS: time.Since(start).Milliseconds(),
	}, nil
}

func runScript(vm *goja.Runtime, code string) (goja.Value, error) {
	// If the script uses top-level `return`, wrap in an IIFE immediately.
	if strings.Contains(code, "return ") || strings.Contains(code, "return;") || strings.Contains(code, "return\n") {
		return vm.RunString("(function(){\n" + code + "\n})()")
	}
	// Otherwise run directly so expression scripts like `blazium.editor.state()` return their value naturally.
	return vm.RunString(code)
}

func resolveNamespaceTool(cat *Catalog, ns, method string) string {
	snake := camelToSnake(method)
	candidates := []string{
		ns + "_" + snake,
		"blazium_" + ns + "_" + snake,
		ns + "_" + method,
		"blazium_" + ns + "_" + method,
	}
	if ns == "core" {
		candidates = append([]string{snake, "blazium_" + snake, method}, candidates...)
	}
	for _, cand := range candidates {
		if t, ok := cat.Get(cand); ok {
			return t.Name
		}
	}
	return ns + "_" + snake
}

func camelToSnake(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r + ('a' - 'A'))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func exportArgs(args []goja.Value) []any {
	out := make([]any, len(args))
	for i, a := range args {
		if a == nil || goja.IsUndefined(a) {
			out[i] = "undefined"
			continue
		}
		out[i] = a.Export()
	}
	return out
}

func unwrapGojaError(err error) error {
	if ex, ok := err.(*goja.Exception); ok {
		if v := ex.Value(); v != nil {
			if obj := v.Export(); obj != nil {
				if goErr, ok := obj.(error); ok {
					return goErr
				}
			}
		}
		return fmt.Errorf("%s", ex.String())
	}
	return err
}
