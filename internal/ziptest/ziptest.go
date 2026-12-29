// Package ziptest builds small archives with names, sizes and links that no
// honest tool would write, for the tests of everything that unpacks a zip.
package ziptest

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"hash/crc32"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Entry is one entry. Size, when set, is the size the archive claims.
type Entry struct {
	Name string
	Body string
	Mode os.FileMode
	Size uint64
}

// Case is one archive. Reason is part of the refusal, or "" when it is fine.
type Case struct {
	Name    string
	Entries []Entry
	Reason  string
}

// Cases are the archives that must never be unpacked, next to a few harmless
// ones that must keep working.
func Cases() []Case {
	twice := "two files with the same name"
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		twice = ""
	}
	return []Case{
		{"parent folder", []Entry{{Name: "../escape.txt"}}, "leaves the folder"},
		{"parent folder further in", []Entry{{Name: "a/../../escape.txt"}}, "leaves the folder"},
		{"parent folder with backslashes", []Entry{{Name: `..\escape.txt`}}, "leaves the folder"},
		{"absolute path", []Entry{{Name: "/escape.txt"}}, "not a relative path"},
		{"network path", []Entry{{Name: `\\host\share\escape.txt`}}, "not a relative path"},
		{"drive letter", []Entry{{Name: `C:\escape.txt`}}, "cannot be used on Windows"},
		{"drive letter without a slash", []Entry{{Name: "C:escape.txt"}}, "cannot be used on Windows"},
		{"second stream", []Entry{{Name: "a.txt:hidden"}}, "cannot be used on Windows"},
		{"device name", []Entry{{Name: "CON"}}, "cannot be used on Windows"},
		{"device name with an ending", []Entry{{Name: "a/nul.txt"}}, "cannot be used on Windows"},
		{"dot at the end", []Entry{{Name: "a.txt."}}, "cannot be used on Windows"},
		{"space at the end", []Entry{{Name: "a.txt "}}, "cannot be used on Windows"},
		{"same name twice", []Entry{{Name: "a.txt", Body: "1"}, {Name: "a.txt", Body: "2"}}, "two files with the same name"},
		{"same name in other letters", []Entry{{Name: "a.txt", Body: "1"}, {Name: "A.TXT", Body: "2"}}, twice},
		{"larger than it says", []Entry{{Name: "a.txt", Body: strings.Repeat("x", 5000), Size: 5}}, "damaged"},
		{"smaller than it says", []Entry{{Name: "a.txt", Body: "x", Size: 5000}}, "damaged"},
		{"sizes that overflow", []Entry{{Name: "a.txt", Body: "x"}, {Name: "b.txt", Body: "x", Size: 1<<64 - 1}}, "larger than"},
		{"folders and dots", []Entry{{Name: "a/"}, {Name: "a/b..c/.hidden"}, {Name: "./d.txt"}, {Name: "Con sole.txt"}}, ""},
	}
}

// Write puts an archive with these entries at path.
func Write(t testing.TB, path string, entries []Entry) {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, e := range entries {
		if strings.HasSuffix(e.Name, "/") {
			if _, err := w.Create(e.Name); err != nil {
				t.Fatal(err)
			}
			continue
		}
		var packed bytes.Buffer
		fw, _ := flate.NewWriter(&packed, flate.BestCompression)
		_, _ = fw.Write([]byte(e.Body))
		_ = fw.Close()
		h := &zip.FileHeader{Name: e.Name, Method: zip.Deflate, CRC32: crc32.ChecksumIEEE([]byte(e.Body)),
			CompressedSize64: uint64(packed.Len()), UncompressedSize64: uint64(len(e.Body))}
		if e.Size != 0 {
			h.UncompressedSize64 = e.Size
		}
		if e.Mode != 0 {
			h.SetMode(e.Mode)
		}
		out, err := w.CreateRaw(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(packed.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Outside lists what lies in dir besides the names in keep.
func Outside(t testing.TB, dir string, keep ...string) []string {
	t.Helper()
	var found []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		known := false
		for _, k := range keep {
			known = known || k == e.Name()
		}
		if !known {
			found = append(found, filepath.Join(dir, e.Name()))
		}
	}
	return found
}
