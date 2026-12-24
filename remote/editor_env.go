package remote

import (
	"os"
	"regexp"
)

var unexpandedReference = regexp.MustCompile(`^\$\{[^}]*\}$`)

// ClearUnexpandedEditorEnv drops editor variables that hold a config reference
// such as ${BLAZIUM_MCP_URL}. Some coding clients pass the text through when the
// variable is not set, and it must not be used as an address or a token.
func ClearUnexpandedEditorEnv() {
	for _, name := range []string{"BLAZIUM_MCP_URL", "BLAZIUM_MCP_TOKEN"} {
		if unexpandedReference.MatchString(os.Getenv(name)) {
			_ = os.Unsetenv(name)
		}
	}
}
