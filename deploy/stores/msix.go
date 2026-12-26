package stores

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// msixAssets is the folder for the logos inside the package.
const msixAssets = "BlaziumStoreAssets"

var (
	msixName    = regexp.MustCompile(`^[A-Za-z0-9.-]{3,50}$`)
	msixVersion = regexp.MustCompile(`^[1-9][0-9]{0,4}(\.[0-9]{1,5}){0,2}$`)
	msixLogos   = map[string]int{"Square150x150Logo.png": 150, "Square44x44Logo.png": 44, "StoreLogo.png": 50}
)

// MSIXInput describes a Windows export that becomes one package for the Microsoft Store.
type MSIXInput struct {
	Dir           string
	Launch        string // Program inside Dir.
	Version       string
	Logo          string
	Title         string
	Name          string
	Publisher     string
	PublisherName string
	Arch          string
	Out           string
	Tool          string // Path of makeappx.exe.
	DryRun        bool
	Progress      io.Writer
}

// PackMSIX packs a folder with makeappx from the Windows SDK. The package is not signed, the Store signs it.
func PackMSIX(ctx context.Context, in MSIXInput) (*ToolResult, error) {
	if !msixName.MatchString(in.Name) || !strings.HasPrefix(in.Publisher, "CN=") || strings.TrimSpace(in.PublisherName) == "" {
		return nil, fmt.Errorf("validation: copy --identity-name, --publisher (starts with CN=) and --publisher-name from Product identity in Partner Center")
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, fmt.Errorf("validation: --title must be the name that you reserved in Partner Center")
	}
	version, err := msixNumber(in.Version)
	if err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"x64", "x86", "arm64"}, in.Arch) {
		return nil, fmt.Errorf("validation: --arch must be x64, x86 or arm64")
	}
	if !strings.EqualFold(filepath.Ext(in.Out), ".msix") {
		return nil, fmt.Errorf("validation: --out must end in .msix")
	}
	dir, err := filepath.Abs(in.Dir)
	if err != nil {
		return nil, err
	}
	out, err := filepath.Abs(in.Out)
	if err != nil {
		return nil, err
	}
	launch := filepath.FromSlash(in.Launch)
	if info, err := os.Stat(filepath.Join(dir, launch)); !filepath.IsLocal(launch) || err != nil || info.IsDir() || !strings.EqualFold(filepath.Ext(launch), ".exe") {
		return nil, fmt.Errorf("validation: --launch must be the .exe inside %s that players start", in.Dir)
	}
	logo, err := squarePNG(in.Logo)
	if err != nil {
		return nil, err
	}
	mapping := "[Files]\r\n"
	err = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || path == out {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("validation: %s is a link. Put the file itself into the folder", name)
		}
		top, _, _ := strings.Cut(filepath.ToSlash(name), "/")
		if slices.ContainsFunc([]string{"AppxManifest.xml", "AppxBlockMap.xml", "AppxSignature.p7x", "[Content_Types].xml", "AppxMetadata", msixAssets},
			func(used string) bool { return strings.EqualFold(top, used) }) {
			return fmt.Errorf("validation: %s has a name that the package needs itself", name)
		}
		mapping += mappingLine(path, name)
		return nil
	})
	if err != nil {
		return nil, err
	}
	tool := in.Tool
	if tool == "" {
		tool = findMakeAppx()
	}
	res := &ToolResult{Command: []string{tool, "pack", "/o", "/f", "(list of files)", "/p", out}, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	work, err := os.MkdirTemp("", "blazium-msix-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	files := map[string][]byte{"AppxManifest.xml": msixManifest(in, version, launch)}
	for name, size := range msixLogos {
		var picture bytes.Buffer
		if err := png.Encode(&picture, shrink(logo, size)); err != nil {
			return nil, err
		}
		files[name] = picture.Bytes()
	}
	for name, data := range files {
		target := name
		if name != "AppxManifest.xml" {
			target = msixAssets + `\` + name
		}
		path := filepath.Join(work, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return nil, err
		}
		mapping += mappingLine(path, target)
	}
	list := filepath.Join(work, "files.txt")
	// The mark at the start tells makeappx that the list is UTF-8.
	if err := os.WriteFile(list, []byte("\ufeff"+mapping), 0o600); err != nil {
		return nil, err
	}
	real := slices.Clone(res.Command)
	real[4] = list
	if _, err := run(ctx, in.Progress, nil, nil, real); err != nil {
		return nil, fmt.Errorf("%w. makeappx.exe is part of the Windows SDK. BLAZIUM_MAKEAPPX can hold its path", err)
	}
	res.Answer = map[string]string{"package": out, "version": version, "next": "The package is not signed, the Store signs it. Upload it with: deploy microsoft-store upload"}
	return res, nil
}

func mappingLine(source, target string) string {
	return `"` + source + `" "` + strings.ReplaceAll(target, "/", `\`) + "\"\r\n"
}

// msixNumber makes the version with four parts. The Store keeps the last one for itself, so it is 0.
func msixNumber(version string) (string, error) {
	bad := fmt.Errorf("validation: --version needs up to three numbers from 0 to 65535, the first not 0, such as 1.2.0")
	if !msixVersion.MatchString(version) {
		return "", bad
	}
	parts := strings.Split(version, ".")
	for len(parts) < 4 {
		parts = append(parts, "0")
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return "", bad
		}
		parts[i] = strconv.FormatUint(n, 10)
	}
	return strings.Join(parts, "."), nil
}

func msixManifest(in MSIXInput, version, launch string) []byte {
	x := func(text string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(text))
		return b.String()
	}
	return []byte(`<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
  xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
  xmlns:rescap="http://schemas.microsoft.com/appx/manifest/foundation/windows10/restrictedcapabilities"
  IgnorableNamespaces="uap rescap">
  <Identity Name="` + x(in.Name) + `" Publisher="` + x(in.Publisher) + `" Version="` + version + `" ProcessorArchitecture="` + in.Arch + `" />
  <Properties>
    <DisplayName>` + x(in.Title) + `</DisplayName>
    <PublisherDisplayName>` + x(in.PublisherName) + `</PublisherDisplayName>
    <Logo>` + msixAssets + `\StoreLogo.png</Logo>
  </Properties>
  <Dependencies>
    <TargetDeviceFamily Name="Windows.Desktop" MinVersion="10.0.17763.0" MaxVersionTested="10.0.26100.0" />
  </Dependencies>
  <Resources>
    <Resource Language="en-us" />
  </Resources>
  <Applications>
    <Application Id="Game" Executable="` + x(strings.ReplaceAll(launch, "/", `\`)) + `" EntryPoint="Windows.FullTrustApplication">
      <uap:VisualElements DisplayName="` + x(in.Title) + `" Description="` + x(in.Title) + `" BackgroundColor="transparent"
        Square150x150Logo="` + msixAssets + `\Square150x150Logo.png" Square44x44Logo="` + msixAssets + `\Square44x44Logo.png" />
    </Application>
  </Applications>
  <Capabilities>
    <rescap:Capability Name="runFullTrust" />
  </Capabilities>
</Package>
`)
}

func squarePNG(path string) (image.Image, error) {
	bad := fmt.Errorf("validation: --logo must be a square PNG of 150x150 to 4096x4096")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, bad
	}
	size, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || size.Width != size.Height || size.Width < 150 || size.Width > 4096 {
		return nil, bad
	}
	picture, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, bad
	}
	return picture, nil
}

// shrink makes a smaller square picture. Every new pixel is the average of the old ones under it.
func shrink(from image.Image, size int) image.Image {
	to, b := image.NewRGBA64(image.Rect(0, 0, size, size)), from.Bounds()
	for y := range size {
		for x := range size {
			var sum [4]uint64
			var n uint64
			for v := y * b.Dy() / size; v < (y+1)*b.Dy()/size; v++ {
				for u := x * b.Dx() / size; u < (x+1)*b.Dx()/size; u++ {
					r, g, bl, a := from.At(b.Min.X+u, b.Min.Y+v).RGBA()
					sum[0], sum[1], sum[2], sum[3], n = sum[0]+uint64(r), sum[1]+uint64(g), sum[2]+uint64(bl), sum[3]+uint64(a), n+1
				}
			}
			to.SetRGBA64(x, y, color.RGBA64{R: uint16(sum[0] / n), G: uint16(sum[1] / n), B: uint16(sum[2] / n), A: uint16(sum[3] / n)})
		}
	}
	return to
}

// findMakeAppx looks in PATH and then in the newest Windows SDK.
func findMakeAppx() string {
	const name = "makeappx.exe"
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	found, _ := filepath.Glob(filepath.Join(os.Getenv("ProgramFiles(x86)"), "Windows Kits", "10", "bin", "10.*", "x64", name))
	if len(found) == 0 {
		return name
	}
	slices.Sort(found)
	return found[len(found)-1]
}
