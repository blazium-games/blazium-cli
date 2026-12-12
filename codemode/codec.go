package codemode

import (
	"fmt"
	"math"
	"strings"
)

// ValidateAndNormalizeArgs validates args against a tool's JSON inputSchema and
// normalizes common Blazium variant shapes (e.g. Vector2/Vector3/Color).
func ValidateAndNormalizeArgs(tool ToolDef, args map[string]any) (map[string]any, error) {
	if args == nil {
		args = map[string]any{}
	}
	schema := tool.InputSchema
	if len(schema) == 0 {
		return normalizeMap(args), nil
	}

	// Required properties check
	if reqRaw, ok := schema["required"]; ok {
		for _, reqName := range toStringSlice(reqRaw) {
			if _, present := args[reqName]; !present {
				return nil, fmt.Errorf("validation: tool %q missing required parameter %q", tool.Name, reqName)
			}
		}
	}

	props, _ := schema["properties"].(map[string]any)
	out := make(map[string]any, len(args))
	for k, v := range args {
		norm := normalizeValue(v, 0)
		if props != nil {
			if propSchema, ok := props[k].(map[string]any); ok {
				coerced, err := validateProp(tool.Name, k, norm, propSchema)
				if err != nil {
					return nil, err
				}
				norm = coerced
			}
		}
		out[k] = norm
	}
	return out, nil
}

func validateProp(toolName, key string, val any, propSchema map[string]any) (any, error) {
	if val == nil {
		return nil, nil
	}
	expectedType, _ := propSchema["type"].(string)
	switch expectedType {
	case "string":
		if s, ok := val.(string); ok {
			if enumRaw, hasEnum := propSchema["enum"]; hasEnum {
				allowed := toStringSlice(enumRaw)
				if len(allowed) > 0 && !containsString(allowed, s) {
					return nil, fmt.Errorf("validation: %s.%s=%q must be one of [%s]", toolName, key, s, strings.Join(allowed, ", "))
				}
			}
			return s, nil
		}
		return nil, fmt.Errorf("validation: %s.%s expects string, got %T", toolName, key, val)
	case "boolean":
		if b, ok := val.(bool); ok {
			return b, nil
		}
		return nil, fmt.Errorf("validation: %s.%s expects boolean, got %T", toolName, key, val)
	case "integer":
		switch n := val.(type) {
		case int:
			return n, nil
		case int64:
			return n, nil
		case float64:
			if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
				return nil, fmt.Errorf("validation: %s.%s expects integer, got %v", toolName, key, n)
			}
			return int64(n), nil
		default:
			return nil, fmt.Errorf("validation: %s.%s expects integer, got %T", toolName, key, val)
		}
	case "number":
		switch n := val.(type) {
		case int:
			return float64(n), nil
		case int64:
			return float64(n), nil
		case float64:
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return nil, fmt.Errorf("validation: %s.%s must be a finite number", toolName, key)
			}
			return n, nil
		default:
			return nil, fmt.Errorf("validation: %s.%s expects number, got %T", toolName, key, val)
		}
	case "array":
		if arr, ok := val.([]any); ok {
			return arr, nil
		}
		// Allow {x, y} / {x, y, z} / {r, g, b, a} variant objects to coerce cleanly to arrays when schema wants array.
		if m, ok := val.(map[string]any); ok {
			if arr, ok := variantMapToArray(m); ok {
				return arr, nil
			}
		}
		return nil, fmt.Errorf("validation: %s.%s expects array, got %T", toolName, key, val)
	case "object":
		if m, ok := val.(map[string]any); ok {
			return m, nil
		}
		// Allow [x, y] or [x, y, z] arrays to coerce cleanly to {x, y[, z]} when schema expects object with x/y properties.
		if arr, ok := val.([]any); ok {
			if subProps, ok := propSchema["properties"].(map[string]any); ok {
				if _, hasX := subProps["x"]; hasX {
					if m, ok := arrayToVectorMap(arr); ok {
						return m, nil
					}
				}
			}
		}
		return nil, fmt.Errorf("validation: %s.%s expects object, got %T", toolName, key, val)
	default:
		return val, nil
	}
}

func variantMapToArray(m map[string]any) ([]any, bool) {
	if x, okX := m["x"]; okX {
		if y, okY := m["y"]; okY {
			if z, okZ := m["z"]; okZ {
				if w, okW := m["w"]; okW && len(m) == 4 {
					return []any{x, y, z, w}, true
				}
				if len(m) == 3 {
					return []any{x, y, z}, true
				}
			}
			if len(m) == 2 {
				return []any{x, y}, true
			}
		}
	}
	if r, okR := m["r"]; okR {
		if g, okG := m["g"]; okG {
			if b, okB := m["b"]; okB {
				if a, okA := m["a"]; okA && len(m) == 4 {
					return []any{r, g, b, a}, true
				}
				if len(m) == 3 {
					return []any{r, g, b, 1.0}, true
				}
			}
		}
	}
	return nil, false
}

func arrayToVectorMap(arr []any) (map[string]any, bool) {
	switch len(arr) {
	case 2:
		return map[string]any{"x": arr[0], "y": arr[1]}, true
	case 3:
		return map[string]any{"x": arr[0], "y": arr[1], "z": arr[2]}, true
	case 4:
		return map[string]any{"x": arr[0], "y": arr[1], "z": arr[2], "w": arr[3]}, true
	default:
		return nil, false
	}
}

func normalizeMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = normalizeValue(v, 0)
	}
	return out
}

// SanitizeForJSON ensures arbitrary goja-exported values can always be marshaled cleanly to JSON.
func SanitizeForJSON(v any) any {
	return normalizeValue(v, 0)
}

func normalizeValue(v any, depth int) any {
	if depth > 32 || v == nil {
		return nil
	}
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		return x
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		return f
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			out[k] = normalizeValue(item, depth+1)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = normalizeValue(item, depth+1)
		}
		return out
	default:
		return v
	}
}

func toStringSlice(raw any) []string {
	switch v := raw.(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
