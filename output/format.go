package output

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// ResolveFormat applies --json over --format. When jsonFlag is true, returns
// format "json" and quiet=true; otherwise returns format unchanged and quiet=false.
func ResolveFormat(format string, jsonFlag bool) (resolved string, quiet bool) {
	if jsonFlag {
		return "json", true
	}
	if strings.TrimSpace(format) == "" {
		return "human", false
	}
	return format, false
}

// Write encodes data in human, json, tsv, table, or markdown form to stdout.
func Write(format string, data any) error {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(data)
	case "tsv":
		return writeTSV(data)
	case "table":
		return writeTable(data)
	case "markdown", "md":
		return writeMarkdown(data)
	case "human", "":
		return writeHuman(data)
	default:
		return fmt.Errorf("validation: unsupported format %q (use human, json, tsv, table, or markdown)", format)
	}
}

func extractRows(data any) ([]string, [][]string, bool) {
	// Normalize via JSON round-trip so structs and typed slices render cleanly.
	b, err := json.Marshal(data)
	if err != nil {
		return nil, nil, false
	}
	var generic any
	if err := json.Unmarshal(b, &generic); err != nil {
		return nil, nil, false
	}

	var slice []any
	switch v := generic.(type) {
	case []any:
		slice = v
	case map[string]any:
		// If a map holds a single primary array field (e.g. agents, instances, results, checks, presets), render that table.
		for _, k := range []string{"agents", "instances", "results", "checks", "presets", "commands", "tools"} {
			if arr, ok := v[k].([]any); ok && len(arr) > 0 {
				slice = arr
				break
			}
		}
		if slice == nil {
			keys := sortedKeys(v)
			rows := make([][]string, 0, len(keys))
			for _, k := range keys {
				rows = append(rows, []string{k, compactCell(v[k])})
			}
			return []string{"key", "value"}, rows, true
		}
	default:
		return nil, nil, false
	}

	if len(slice) == 0 {
		return []string{"empty"}, nil, true
	}
	colSet := map[string]bool{}
	var cols []string
	for _, item := range slice {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for _, k := range sortedKeys(m) {
			if !colSet[k] {
				colSet[k] = true
				cols = append(cols, k)
			}
		}
	}
	if len(cols) == 0 {
		rows := make([][]string, 0, len(slice))
		for _, item := range slice {
			rows = append(rows, []string{compactCell(item)})
		}
		return []string{"value"}, rows, true
	}
	rows := make([][]string, 0, len(slice))
	for _, item := range slice {
		m, _ := item.(map[string]any)
		row := make([]string, len(cols))
		for i, c := range cols {
			row[i] = compactCell(m[c])
		}
		rows = append(rows, row)
	}
	return cols, rows, true
}

func compactCell(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.ReplaceAll(strings.ReplaceAll(x, "\n", " "), "|", "\\|")
	case bool, float64, int, int64:
		return fmt.Sprint(x)
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		s := string(b)
		if len(s) > 80 {
			return s[:77] + "..."
		}
		return s
	}
}

func writeTable(data any) error {
	cols, rows, ok := extractRows(data)
	if !ok {
		return writeHuman(data)
	}
	widths := make([]int, len(cols))
	for i, c := range cols {
		widths[i] = len(c)
	}
	for _, r := range rows {
		for i, cell := range r {
			if len(cell) > widths[i] {
				widths[i] = len(cell)
			}
		}
	}
	printRow := func(cells []string) {
		var parts []string
		for i, cell := range cells {
			pad := widths[i] - len(cell)
			if pad < 0 {
				pad = 0
			}
			parts = append(parts, cell+strings.Repeat(" ", pad))
		}
		fmt.Println(strings.Join(parts, "  "))
	}
	printRow(cols)
	sep := make([]string, len(cols))
	for i, w := range widths {
		sep[i] = strings.Repeat("-", w)
	}
	printRow(sep)
	for _, r := range rows {
		printRow(r)
	}
	return nil
}

func writeMarkdown(data any) error {
	cols, rows, ok := extractRows(data)
	if !ok {
		return writeHuman(data)
	}
	fmt.Println("| " + strings.Join(cols, " | ") + " |")
	seps := make([]string, len(cols))
	for i := range cols {
		seps[i] = "---"
	}
	fmt.Println("| " + strings.Join(seps, " | ") + " |")
	for _, r := range rows {
		fmt.Println("| " + strings.Join(r, " | ") + " |")
	}
	return nil
}

func writeHuman(data any) error {
	switch v := data.(type) {
	case map[string]any:
		keys := sortedKeys(v)
		for _, k := range keys {
			fmt.Printf("%s: %v\n", k, v[k])
		}
		return nil
	case []any:
		for i, item := range v {
			fmt.Printf("[%d] %v\n", i, item)
		}
		return nil
	default:
		b, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(b))
		return nil
	}
}

func writeTSV(data any) error {
	switch v := data.(type) {
	case map[string]any:
		if cmds, ok := v["commands"].([]any); ok {
			fmt.Println("name\tdescription")
			for _, c := range cmds {
				m, ok := c.(map[string]any)
				if !ok {
					continue
				}
				fmt.Printf("%v\t%v\n", m["name"], m["description"])
			}
			return nil
		}
		keys := sortedKeys(v)
		var vals []string
		for _, k := range keys {
			vals = append(vals, fmt.Sprint(v[k]))
		}
		fmt.Println(strings.Join(keys, "\t"))
		fmt.Println(strings.Join(vals, "\t"))
		return nil
	default:
		b, err := json.Marshal(data)
		if err != nil {
			return err
		}
		fmt.Println(string(b))
		return nil
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	return keys
}

// errorWritten is true after ErrorJSON writes to stderr (avoids double-print in main).
var errorWritten bool

// ResetErrorWritten clears the ErrorJSON written flag (call from root PersistentPreRun).
func ResetErrorWritten() {
	errorWritten = false
}

// ErrorWritten reports whether ErrorJSON already wrote an error for this command.
func ErrorWritten() bool {
	return errorWritten
}

// ErrorJSON writes {"error":"..."} to stderr when format is json.
func ErrorJSON(format string, err error) {
	errorWritten = true
	if strings.EqualFold(format, "json") {
		fmt.Fprintf(os.Stderr, "{\"error\":%q}\n", err.Error())
		return
	}
	fmt.Fprintln(os.Stderr, err.Error())
}
