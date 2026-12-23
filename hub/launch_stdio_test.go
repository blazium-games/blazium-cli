package hub

import (
	"os"
	"testing"
)

func TestEditorOutput(t *testing.T) {
	t.Run("captured CLI streams end when the CLI exits", func(t *testing.T) {
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		defer writer.Close()
		if editorOutput(writer) != nil {
			t.Fatal("editor would keep the capture pipe open")
		}
	})
	t.Run("regular output files are preserved", func(t *testing.T) {
		f, err := os.CreateTemp(t.TempDir(), "out")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if editorOutput(f) != f {
			t.Fatal("file redirection lost")
		}
	})
	t.Run("unavailable streams are detached", func(t *testing.T) {
		if editorOutput(nil) != nil {
			t.Fatal("nil stream")
		}
		f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if editorOutput(f) != f {
			f.Close()
			t.Fatal("character device redirection lost")
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if editorOutput(f) != nil {
			t.Fatal("closed stream")
		}
	})
}
