package hub

import (
	"bytes"
	"io"
	"os"
	"strings"
)

// EditorTokenEnv is the environment variable in which newer editors read the remote_control token.
const EditorTokenEnv = "BLAZIUM_REMOTE_CONTROL_TOKEN"

// editorReadsTokenFromEnv reports whether the editor program knows EditorTokenEnv.
// Version numbers cannot tell, because both release lines share them. An older editor
// ignores the variable and would run without a token, so every doubt answers false.
func editorReadsTokenFromEnv(editorPath string) bool {
	if strings.HasSuffix(strings.ToLower(editorPath), ".app") {
		return false // Started through "open", which does not hand over the environment.
	}
	f, err := os.Open(editorPath)
	if err != nil {
		return false
	}
	defer f.Close()
	return readerContains(f, []byte(EditorTokenEnv))
}

func readerContains(r io.Reader, want []byte) bool {
	buf := make([]byte, 1<<20)
	kept := 0
	for {
		n, err := io.ReadFull(r, buf[kept:])
		filled := kept + n
		if bytes.Contains(buf[:filled], want) {
			return true
		}
		if err != nil {
			return false
		}
		kept = copy(buf, buf[filled-len(want)+1:filled])
	}
}

// environWithToken returns env with the token set, replacing an inherited one.
func environWithToken(env []string, token string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !strings.EqualFold(name, EditorTokenEnv) {
			out = append(out, kv)
		}
	}
	return append(out, EditorTokenEnv+"="+token)
}
