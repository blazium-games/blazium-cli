package main

import (
	"os"
	"path/filepath"
)

func main() {
	exe, _ := os.Executable()
	inside := os.WriteFile(filepath.Join(filepath.Dir(exe), "x.txt"), nil, 0o600)
	text := exe
	if inside != nil {
		text += "\nown folder is read-only"
	}
	_ = os.WriteFile(filepath.Join(os.Getenv("PUBLIC"), "msix-trial.txt"), []byte(text), 0o600)
}
