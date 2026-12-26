package stores

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func msixGame(t *testing.T) MSIXInput {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "my build")
	_ = os.MkdirAll(filepath.Join(dir, "data"), 0o700)
	_ = os.WriteFile(filepath.Join(dir, "game.exe"), []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "data", "Größe 日本.pck"), []byte("y"), 0o600)
	picture := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	for i := range 256 * 256 {
		picture.Set(i%256, i/256, color.NRGBA{R: 200, G: 100, B: 50, A: 128})
	}
	logo := filepath.Join(t.TempDir(), "logo.png")
	file, err := os.Create(logo)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, picture); err != nil {
		t.Fatal(err)
	}
	return MSIXInput{Dir: dir, Launch: "game.exe", Version: "1.2", Logo: logo, Title: `Cats & "Dogs"`, Name: "12345Studio.Cats",
		Publisher: "CN=01234567-89AB-CDEF-0123-456789ABCDEF", PublisherName: "Studio <One>", Arch: "x64",
		Out: filepath.Join(t.TempDir(), "game.msix"), Progress: io.Discard}
}

func TestPackMSIX(t *testing.T) {
	tool, args := fakeTool(t)
	in := msixGame(t)
	in.Tool, in.DryRun = tool, true
	if res, err := PackMSIX(context.Background(), in); err != nil || !res.DryRun || args() != nil {
		t.Fatal(res, err)
	}
	in.DryRun = false
	if _, err := PackMSIX(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	got := args()
	if len(got) != 6 || got[0] != "pack" || got[5] != in.Out {
		t.Fatal(got)
	}
	if _, err := os.Stat(got[3]); !os.IsNotExist(err) {
		t.Fatal("the list of files is still there")
	}
	var manifest struct {
		Identity struct {
			Version string `xml:"Version,attr"`
		}
		Properties struct{ DisplayName, PublisherDisplayName string }
	}
	if err := xml.Unmarshal(msixManifest(in, "1.2.0.0", in.Launch), &manifest); err != nil || manifest.Identity.Version != "1.2.0.0" ||
		manifest.Properties.DisplayName != in.Title || manifest.Properties.PublisherDisplayName != in.PublisherName {
		t.Fatal(manifest, err)
	}
	picture, err := squarePNG(in.Logo)
	if err != nil {
		t.Fatal(err)
	}
	if small := shrink(picture, 44); small.Bounds().Dx() != 44 || small.At(43, 43) != color.RGBA64Model.Convert(picture.At(0, 0)) {
		t.Fatal(small.Bounds(), small.At(43, 43))
	}
	for name, change := range map[string]func(*MSIXInput){
		"identity":  func(in *MSIXInput) { in.Name = "my game" },
		"publisher": func(in *MSIXInput) { in.Publisher = "Studio" },
		"title":     func(in *MSIXInput) { in.Title = "" },
		"zero":      func(in *MSIXInput) { in.Version = "0.9.0" },
		"parts":     func(in *MSIXInput) { in.Version = "1.2.3.4" },
		"big":       func(in *MSIXInput) { in.Version = "1.65536" },
		"arch":      func(in *MSIXInput) { in.Arch = "x86_64" },
		"out":       func(in *MSIXInput) { in.Out = "game.zip" },
		"launch":    func(in *MSIXInput) { in.Launch = "../game.exe" },
		"logo":      func(in *MSIXInput) { in.Logo = in.Dir },
		"reserved": func(in *MSIXInput) {
			_ = os.WriteFile(filepath.Join(in.Dir, "appxmanifest.xml"), nil, 0o600)
		},
	} {
		bad := in
		change(&bad)
		if _, err := PackMSIX(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestPackMSIXWithTheRealTool runs where the Windows SDK is installed.
func TestPackMSIXWithTheRealTool(t *testing.T) {
	if _, err := os.Stat(findMakeAppx()); err != nil {
		t.Skip("no Windows SDK")
	}
	in := msixGame(t)
	if _, err := PackMSIX(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	pack, err := zip.OpenReader(in.Out)
	if err != nil {
		t.Fatal(err)
	}
	defer pack.Close()
	var names []string
	for _, file := range pack.File {
		names = append(names, file.Name)
	}
	all := strings.Join(names, "\n")
	for _, name := range []string{"game.exe", "AppxManifest.xml", msixAssets + "/StoreLogo.png", "Gr%C3%B6%C3%9Fe%20%E6%97%A5%E6%9C%AC.pck"} {
		if !strings.Contains(all, name) {
			t.Errorf("%s is not in\n%s", name, all)
		}
	}
}
