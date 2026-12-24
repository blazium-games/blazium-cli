package remote

import (
	"os"
	"testing"
)

func TestClearUnexpandedEditorEnv(t *testing.T) {
	for value, kept := range map[string]bool{
		"${BLAZIUM_MCP_TOKEN}":     false,
		"${env:BLAZIUM_MCP_TOKEN}": false,
		"${BLAZIUM_MCP_TOKEN:-}":   false,
		"a-real-token":             true,
		"token${with}braces":       true,
	} {
		t.Setenv("BLAZIUM_MCP_TOKEN", value)
		t.Setenv("BLAZIUM_MCP_URL", "${BLAZIUM_MCP_URL}")
		ClearUnexpandedEditorEnv()
		if got, ok := os.LookupEnv("BLAZIUM_MCP_TOKEN"); ok != kept || (kept && got != value) {
			t.Errorf("%q: got %q, set %v", value, got, ok)
		}
		res, err := ResolveInstanceDeterministic(ResolveInput{CWD: t.TempDir()}, nil)
		if err != nil || res.Source != "step6_default_localhost" {
			t.Errorf("reference used as an address: %s %v", res.Source, err)
		}
	}
}
