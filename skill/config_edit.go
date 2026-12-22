package skill

import (
	"os"
	"path/filepath"
	"strings"
)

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
				if strings.HasPrefix(t, "[") && strings.Contains(t, "]") {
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
				if strings.HasPrefix(t, "[") && strings.Contains(t, "]") {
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
	// The same file may already contain unrelated API credentials.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".blazium-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
