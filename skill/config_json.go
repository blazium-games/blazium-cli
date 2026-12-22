package skill

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/tailscale/hujson"
)

// StripJSONCComments converts JSON with comments and trailing commas to strict JSON.
func StripJSONCComments(input string) string {
	v, err := hujson.Parse([]byte(input))
	if err != nil {
		return input
	}
	v.Standardize()
	return string(v.Pack())
}

// Amp uses a literal dotted key, whereas OpenCode v2 and OpenClaw use two levels.
func configRoot(key string) string {
	if key == "mcp.servers" {
		return "/mcp/servers"
	}
	return "/" + pointerKey(key)
}

func pointerKey(s string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(s)
}

func upsertOrRemove(filePath, rootKey, entryKey string, value any, remove bool) (bool, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if strings.TrimSpace(string(raw)) == "" {
		raw = []byte("{}")
	}
	doc, err := hujson.Parse(raw)
	if err != nil {
		return false, fmt.Errorf("parse JSON config %q: %w", filePath, err)
	}
	if _, ok := doc.Value.(*hujson.Object); !ok {
		return false, fmt.Errorf("expected object in %q", filePath)
	}
	change := func(op, path string, item any) error {
		patch := map[string]any{"op": op, "path": path}
		if op != "remove" {
			patch["value"] = item
		}
		data, err := json.Marshal([]any{patch})
		if err != nil {
			return err
		}
		return doc.Patch(data)
	}
	root := configRoot(rootKey)
	sub := ""
	for _, segment := range strings.Split(root[1:], "/") {
		sub += "/" + segment
		child := doc.Find(sub)
		if child == nil {
			if remove {
				return false, nil
			}
			if err := change("add", sub, map[string]any{}); err != nil {
				return false, err
			}
		} else if _, ok := child.Value.(*hujson.Object); !ok {
			return false, fmt.Errorf("expected an object at %s in %q", sub, filePath)
		}
	}
	path := root + "/" + pointerKey(entryKey)
	op := "add"
	if remove {
		if doc.Find(path) == nil {
			return false, nil
		}
		op = "remove"
	}
	if err := change(op, path, value); err != nil {
		return false, err
	}
	if remove && rootKey == "mcp.servers" {
		if node := doc.Find(root); node != nil {
			if object, ok := node.Value.(*hujson.Object); ok && len(object.Members) == 0 && len(strings.TrimSpace(string(object.AfterExtra))) == 0 {
				if err := change("remove", root, nil); err != nil {
					return false, err
				}
			}
		}
	}
	doc.Format()
	return true, atomicWriteFile(filePath, doc.Pack())
}

// UpsertJSONEntry updates one named server without discarding comments or adjacent settings.
func UpsertJSONEntry(filePath, rootKey, entryKey string, value any) error {
	_, err := upsertOrRemove(filePath, rootKey, entryKey, value, false)
	return err
}

// RemoveJSONEntry removes only the specified server.
func RemoveJSONEntry(filePath, rootKey, entryKey string) (bool, error) {
	return upsertOrRemove(filePath, rootKey, entryKey, nil, true)
}

func HasJSONEntry(filePath, rootKey, entryKey string) bool {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	doc, err := hujson.Parse(raw)
	return err == nil && doc.Find(configRoot(rootKey)+"/"+pointerKey(entryKey)) != nil
}
