package skill

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// StripJSONCComments removes // line comments, /* block comments */, and trailing commas
// outside of quoted strings so standard encoding/json can parse JSONC files cleanly.
func StripJSONCComments(input string) string {
	var out strings.Builder
	out.Grow(len(input))
	inString := false
	escaped := false
	n := len(input)

	for i := 0; i < n; i++ {
		ch := input[i]
		if inString {
			out.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			out.WriteByte(ch)
			continue
		}
		if ch == '/' && i+1 < n && input[i+1] == '/' {
			i += 2
			for i < n && input[i] != '\n' {
				i++
			}
			if i < n {
				out.WriteByte('\n')
			}
			continue
		}
		if ch == '/' && i+1 < n && input[i+1] == '*' {
			i += 2
			for i+1 < n && !(input[i] == '*' && input[i+1] == '/') {
				if input[i] == '\n' {
					out.WriteByte('\n')
				}
				i++
			}
			i++ // skip '/'
			continue
		}
		out.WriteByte(ch)
	}
	return stripTrailingCommas(out.String())
}

func stripTrailingCommas(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	inString := false
	escaped := false
	n := len(s)

	for i := 0; i < n; i++ {
		ch := s[i]
		if inString {
			out.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			out.WriteByte(ch)
			continue
		}
		if ch == ',' {
			j := i + 1
			for j < n && (s[j] == ' ' || s[j] == '\t' || s[j] == '\r' || s[j] == '\n') {
				j++
			}
			if j < n && (s[j] == '}' || s[j] == ']') {
				continue
			}
		}
		out.WriteByte(ch)
	}
	return out.String()
}

// UpsertJSONEntry surgically inserts or replaces entryKey inside rootKey of a JSON/JSONC file,
// preserving existing comments whenever possible.
func UpsertJSONEntry(filePath, rootKey, entryKey string, entryValue any) error {
	var raw string
	if b, err := os.ReadFile(filePath); err == nil {
		raw = string(b)
	} else if !os.IsNotExist(err) {
		return err
	}

	entryBytes, err := json.MarshalIndent(entryValue, "    ", "  ")
	if err != nil {
		return err
	}
	entrySnippet := fmt.Sprintf("%q: %s", entryKey, string(entryBytes))

	if strings.TrimSpace(raw) == "" {
		doc := map[string]any{
			rootKey: map[string]any{
				entryKey: entryValue,
			},
		}
		b, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		return atomicWriteFile(filePath, append(b, '\n'))
	}

	// If file has comments (JSONC), apply surgical brace-aware splicing to preserve all comments!
	if hasJSONCComments(raw) {
		updated, ok := spliceJSONCObjectEntry(raw, rootKey, entryKey, entrySnippet, false)
		if ok {
			return atomicWriteFile(filePath, []byte(updated))
		}
	}

	// Standard JSON merge path.
	cleaned := StripJSONCComments(raw)
	var doc map[string]any
	if err := json.Unmarshal([]byte(cleaned), &doc); err != nil {
		return fmt.Errorf("parse JSON config %q: %w", filePath, err)
	}
	if doc == nil {
		doc = map[string]any{}
	}
	sub, _ := doc[rootKey].(map[string]any)
	if sub == nil {
		sub = map[string]any{}
	}
	sub[entryKey] = entryValue
	doc[rootKey] = sub

	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(filePath, append(b, '\n'))
}

// RemoveJSONEntry removes entryKey from rootKey of a JSON/JSONC config file,
// preserving comments in JSONC files.
func RemoveJSONEntry(filePath, rootKey, entryKey string) (bool, error) {
	b, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	raw := string(b)
	cleaned := StripJSONCComments(raw)
	var doc map[string]any
	if err := json.Unmarshal([]byte(cleaned), &doc); err != nil {
		return false, fmt.Errorf("parse JSON config %q: %w", filePath, err)
	}
	sub, _ := doc[rootKey].(map[string]any)
	if sub == nil {
		return false, nil
	}
	if _, exists := sub[entryKey]; !exists {
		return false, nil
	}

	if hasJSONCComments(raw) {
		if updated, ok := spliceJSONCObjectEntry(raw, rootKey, entryKey, "", true); ok {
			return true, atomicWriteFile(filePath, []byte(updated))
		}
	}

	delete(sub, entryKey)
	doc[rootKey] = sub
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return false, err
	}
	return true, atomicWriteFile(filePath, append(out, '\n'))
}

// HasJSONEntry reports whether rootKey.entryKey exists in a JSON/JSONC file.
func HasJSONEntry(filePath, rootKey, entryKey string) bool {
	b, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(StripJSONCComments(string(b))), &doc); err != nil {
		return false
	}
	sub, _ := doc[rootKey].(map[string]any)
	if sub == nil {
		return false
	}
	_, ok := sub[entryKey]
	return ok
}

func hasJSONCComments(s string) bool {
	inString := false
	escaped := false
	for i := 0; i < len(s)-1; i++ {
		ch := s[i]
		if inString {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			continue
		}
		if ch == '/' && (s[i+1] == '/' || s[i+1] == '*') {
			return true
		}
	}
	return false
}

// spliceJSONCObjectEntry performs comment-preserving key insertion/replacement/removal
// inside a top-level object property `rootKey`.
func spliceJSONCObjectEntry(raw, rootKey, entryKey, entrySnippet string, remove bool) (string, bool) {
	rootStart, rootEnd, foundRoot := findJSONObjectMemberSpan(raw, 0, len(raw), rootKey)
	if !foundRoot {
		if remove {
			return raw, false
		}
		// Insert `"rootKey": { entrySnippet }` before final `}` of the root object.
		lastBrace := strings.LastIndex(raw, "}")
		if lastBrace < 0 {
			return raw, false
		}
		before := strings.TrimRight(raw[:lastBrace], " \t\r\n")
		comma := ""
		if len(before) > 0 && before[len(before)-1] != '{' && before[len(before)-1] != ',' {
			comma = ","
		}
		insertion := fmt.Sprintf("%s\n  %q: {\n    %s\n  }\n", comma, rootKey, entrySnippet)
		return before + insertion + raw[lastBrace:], true
	}

	// Find opening '{' of rootKey's value.
	objOpen := strings.Index(raw[rootStart:rootEnd], "{")
	if objOpen < 0 {
		return raw, false
	}
	objOpen += rootStart
	objClose := findMatchingBrace(raw, objOpen)
	if objClose < 0 {
		return raw, false
	}

	// Check if entryKey already exists inside rootKey's object.
	eStart, eEnd, foundEntry := findJSONObjectMemberSpan(raw, objOpen+1, objClose, entryKey)
	if foundEntry {
		if remove {
			// Also eat one trailing or leading comma cleanly.
			after := eEnd
			for after < objClose && (raw[after] == ' ' || raw[after] == '\t' || raw[after] == '\r' || raw[after] == '\n') {
				after++
			}
			if after < objClose && raw[after] == ',' {
				after++
			} else {
				// Look backward for preceding comma.
				before := eStart - 1
				for before > objOpen && (raw[before] == ' ' || raw[before] == '\t' || raw[before] == '\r' || raw[before] == '\n') {
					before--
				}
				if before > objOpen && raw[before] == ',' {
					eStart = before
				}
			}
			return raw[:eStart] + raw[after:], true
		}
		return raw[:eStart] + entrySnippet + raw[eEnd:], true
	}

	if remove {
		return raw, false
	}
	// Insert new entry before objClose.
	before := strings.TrimRight(raw[:objClose], " \t\r\n")
	comma := ""
	if len(before) > 0 && before[len(before)-1] != '{' && before[len(before)-1] != ',' {
		comma = ","
	}
	return before + comma + "\n    " + entrySnippet + "\n  " + raw[objClose:], true
}

// findJSONObjectMemberSpan locates `"key" : <value>` at nesting depth 0 within raw[start:end].
func findJSONObjectMemberSpan(raw string, start, end int, key string) (int, int, bool) {
	depth := 0
	inStr := false
	esc := false
	quotedKey := fmt.Sprintf("%q", key)

	for i := start; i < end; i++ {
		ch := raw[i]
		if inStr {
			if esc {
				esc = false
			} else if ch == '\\' {
				esc = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '/' && i+1 < end {
			if raw[i+1] == '/' {
				for i < end && raw[i] != '\n' {
					i++
				}
				continue
			}
			if raw[i+1] == '*' {
				i += 2
				for i+1 < end && !(raw[i] == '*' && raw[i+1] == '/') {
					i++
				}
				i++
				continue
			}
		}
		if ch == '{' || ch == '[' {
			depth++
			continue
		}
		if ch == '}' || ch == ']' {
			depth--
			continue
		}
		if ch == '"' {
			if depth == 0 && strings.HasPrefix(raw[i:], quotedKey) {
				j := i + len(quotedKey)
				for j < end && (raw[j] == ' ' || raw[j] == '\t' || raw[j] == '\r' || raw[j] == '\n') {
					j++
				}
				if j < end && raw[j] == ':' {
					j++
					for j < end && (raw[j] == ' ' || raw[j] == '\t' || raw[j] == '\r' || raw[j] == '\n') {
						j++
					}
					valEnd := scanJSONValueEnd(raw, j, end)
					if valEnd > j {
						return i, valEnd, true
					}
				}
			}
			inStr = true
		}
	}
	return 0, 0, false
}

func scanJSONValueEnd(raw string, start, limit int) int {
	if start >= limit {
		return start
	}
	ch := raw[start]
	if ch == '{' {
		closeIdx := findMatchingBrace(raw, start)
		if closeIdx >= 0 && closeIdx < limit {
			return closeIdx + 1
		}
		return limit
	}
	if ch == '[' {
		depth := 0
		inStr := false
		esc := false
		for i := start; i < limit; i++ {
			c := raw[i]
			if inStr {
				if esc {
					esc = false
				} else if c == '\\' {
					esc = true
				} else if c == '"' {
					inStr = false
				}
				continue
			}
			if c == '"' {
				inStr = true
			} else if c == '[' {
				depth++
			} else if c == ']' {
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
		return limit
	}
	if ch == '"' {
		esc := false
		for i := start + 1; i < limit; i++ {
			if esc {
				esc = false
			} else if raw[i] == '\\' {
				esc = true
			} else if raw[i] == '"' {
				return i + 1
			}
		}
		return limit
	}
	// Primitive token
	i := start
	for i < limit && raw[i] != ',' && raw[i] != '}' && raw[i] != ']' && raw[i] != '\n' && raw[i] != '\r' {
		i++
	}
	for i > start && (raw[i-1] == ' ' || raw[i-1] == '\t') {
		i--
	}
	return i
}

func findMatchingBrace(raw string, openIdx int) int {
	depth := 0
	inStr := false
	esc := false
	for i := openIdx; i < len(raw); i++ {
		c := raw[i]
		if inStr {
			if esc {
				esc = false
			} else if c == '\\' {
				esc = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		if c == '/' && i+1 < len(raw) {
			if raw[i+1] == '/' {
				for i < len(raw) && raw[i] != '\n' {
					i++
				}
				continue
			}
			if raw[i+1] == '*' {
				i += 2
				for i+1 < len(raw) && !(raw[i] == '*' && raw[i+1] == '/') {
					i++
				}
				i++
				continue
			}
		}
		if c == '"' {
			inStr = true
		} else if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// UpsertTOMLSection surgically inserts or replaces `[sectionName]` in a TOML file,
// preserving all comments and unrelated sections.
func UpsertTOMLSection(filePath, sectionName string, bodyLines []string) error {
	var raw string
	if b, err := os.ReadFile(filePath); err == nil {
		raw = string(b)
	} else if !os.IsNotExist(err) {
		return err
	}

	header := "[" + sectionName + "]"
	newBlock := append([]string{header}, bodyLines...)
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")

	startIdx := -1
	endIdx := len(lines)
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == header {
			startIdx = i
			for j := i + 1; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
					endIdx = j
					break
				}
			}
			break
		}
	}

	var outLines []string
	if startIdx >= 0 {
		outLines = append(outLines, lines[:startIdx]...)
		outLines = append(outLines, newBlock...)
		if endIdx < len(lines) {
			outLines = append(outLines, "")
			outLines = append(outLines, lines[endIdx:]...)
		}
	} else {
		trimmedRaw := strings.TrimRight(raw, "\r\n")
		if trimmedRaw != "" {
			outLines = append(outLines, strings.Split(trimmedRaw, "\n")...)
			outLines = append(outLines, "")
		}
		outLines = append(outLines, newBlock...)
	}

	result := strings.TrimRight(strings.Join(outLines, "\n"), "\n") + "\n"
	return atomicWriteFile(filePath, []byte(result))
}

// RemoveTOMLSection removes `[sectionName]` and its keys from a TOML file while preserving everything else.
func RemoveTOMLSection(filePath, sectionName string) (bool, error) {
	b, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	header := "[" + sectionName + "]"
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	startIdx := -1
	endIdx := len(lines)
	for i, line := range lines {
		if strings.TrimSpace(line) == header {
			startIdx = i
			for j := i + 1; j < len(lines); j++ {
				t := strings.TrimSpace(lines[j])
				if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
					endIdx = j
					break
				}
			}
			break
		}
	}
	if startIdx < 0 {
		return false, nil
	}
	var outLines []string
	outLines = append(outLines, lines[:startIdx]...)
	if endIdx < len(lines) {
		outLines = append(outLines, lines[endIdx:]...)
	}
	result := strings.TrimSpace(strings.Join(outLines, "\n"))
	if result != "" {
		result += "\n"
	}
	return true, atomicWriteFile(filePath, []byte(result))
}

// HasTOMLSection reports whether `[sectionName]` exists in a TOML file.
func HasTOMLSection(filePath, sectionName string) bool {
	b, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	header := "[" + sectionName + "]"
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) == header {
			return true
		}
	}
	return false
}

func atomicWriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	if err := os.WriteFile(tmp, bytes.Clone(data), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
