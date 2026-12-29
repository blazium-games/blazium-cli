// Package safezip checks every entry of a zip before the first file of it is
// written: the name, the number of files, the total size and the free space.
package safezip

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Limits bounds what one archive may unpack.
type Limits struct {
	Files int
	Bytes uint64
}

// Engine is for editors and export templates, far above what they need.
var Engine = Limits{Files: 100_000, Bytes: 16 << 30}

// Entry is a checked entry. Name is relative and uses slashes.
type Entry struct {
	Name string
	Dir  bool
	file *zip.File
}

// ErrDamaged is an entry whose content does not match what the archive says.
var ErrDamaged = errors.New("the archive is damaged")

// freeBytes is replaced by tests.
var freeBytes = diskFree

// Check returns the entries to write below dest, or says why the archive is
// refused. It writes nothing. Folders that macOS adds for itself are left out.
func Check(files []*zip.File, dest string, lim Limits) ([]Entry, error) {
	if len(files) > lim.Files {
		return nil, fmt.Errorf("the archive has more than %d files", lim.Files)
	}
	entries := make([]Entry, 0, len(files))
	seen := make(map[string]bool, len(files))
	var total uint64
	for _, f := range files {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		if err := CheckName(name); err != nil {
			return nil, err
		}
		e := Entry{Name: path.Clean(name), Dir: strings.HasSuffix(name, "/") || f.Mode().IsDir(), file: f}
		if e.Name == "." {
			continue
		}
		entries = append(entries, e)
		if e.Dir {
			continue
		}
		key := e.Name
		if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return nil, fmt.Errorf("the archive has two files with the same name: %q", f.Name)
		}
		seen[key] = true
		if f.UncompressedSize64 > lim.Bytes-total {
			return nil, fmt.Errorf("the archive unpacks to something larger than %d MiB", lim.Bytes>>20)
		}
		total += f.UncompressedSize64
	}
	if free, ok := freeBytes(dest); ok && total > free {
		return nil, fmt.Errorf("unpacking needs %d MiB, but only %d MiB are free in %s", total>>20, free>>20, dest)
	}
	return entries, nil
}

// CheckName refuses a slash-separated name that would not stay below the
// folder it is unpacked into, or that Windows would store as something else.
func CheckName(name string) error {
	if name == "" || strings.HasPrefix(name, "/") {
		return fmt.Errorf("the archive has an entry that is not a relative path: %q", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return fmt.Errorf("the archive has an entry that leaves the folder: %q", name)
		}
		if part == "" || part == "." {
			continue
		}
		if strings.ContainsAny(part, ":\x00") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || isDevice(part) {
			return fmt.Errorf("the archive has a name that cannot be used on Windows: %q", name)
		}
	}
	return nil
}

// CheckFileName is CheckName for the name of one file, such as a download.
func CheckFileName(name string) error {
	if strings.ContainsAny(name, `/\`) || name == "." || CheckName(name) != nil {
		return fmt.Errorf("%q is not a plain file name", name)
	}
	return nil
}

// isDevice reports names that Windows opens as a device, whatever their ending.
func isDevice(part string) bool {
	stem, _, _ := strings.Cut(part, ".")
	stem = strings.ToUpper(strings.TrimRight(stem, " "))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	port, ok := strings.CutPrefix(stem, "COM")
	if !ok {
		port, ok = strings.CutPrefix(stem, "LPT")
	}
	return ok && len([]rune(port)) == 1 && strings.Contains("123456789\u00b9\u00b2\u00b3", port)
}

// Mode is the file mode in the archive.
func (e Entry) Mode() fs.FileMode { return e.file.Mode() }

// Write unpacks the entry below root. It never writes more than the archive
// said, and a file that turns out different is removed again.
func (e Entry) Write(root string, perm fs.FileMode) error {
	return e.WriteAs(filepath.Join(root, filepath.FromSlash(e.Name)), perm)
}

// WriteAs is Write with the full path of the file.
func (e Entry) WriteAs(target string, perm fs.FileMode) error {
	if e.Dir {
		return os.MkdirAll(target, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	in, err := e.file.Open()
	if err != nil {
		return fmt.Errorf("%s: %w: %v", e.Name, ErrDamaged, err)
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	size := e.file.UncompressedSize64
	n, err := io.Copy(out, io.LimitReader(in, int64(min(size, math.MaxInt64-1))+1))
	if errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrChecksum) || errors.Is(err, io.ErrUnexpectedEOF) || (err == nil && uint64(n) != size) {
		err = fmt.Errorf("%s: %w", e.Name, ErrDamaged)
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(target)
	}
	return err
}
