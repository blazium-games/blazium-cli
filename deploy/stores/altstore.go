package stores

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"howett.net/plist"
)

var appleNumber = regexp.MustCompile(`^[0-9]+$`)

// AltStoreInput describes a version of an iOS app for a source file.
type AltStoreInput struct {
	IPA           string
	Source        string // The source file. It is made when it is missing.
	URL           string // Where players download this version.
	Name          string // Name of a new source.
	Developer     string
	Description   string
	Icon          string
	Category      string
	MarketplaceID string // Apple ID of the app, for AltStore PAL.
	Size          int64  // Size of the download, for AltStore PAL.
	Notes         string
	DryRun        bool
}

// AltStoreResult is what the source file now says about the app.
type AltStoreResult struct {
	Source       string            `json:"source"`
	App          string            `json:"app"`
	Version      string            `json:"version"`
	Build        string            `json:"build"`
	Versions     int               `json:"versions"`
	Entitlements []string          `json:"entitlements"`
	Privacy      map[string]string `json:"privacy"`
	DryRun       bool              `json:"dry_run"`
}

type iosApp struct {
	name, id, version, build, minimum string
	entitlements                      []string
	privacy                           map[string]string
}

// AltStore adds a version to a source file for AltStore, SideStore and Feather. It contacts nobody.
func AltStore(in AltStoreInput) (*AltStoreResult, error) {
	for flag, address := range map[string]string{"--url": in.URL, "--icon": in.Icon} {
		if u, err := url.Parse(address); address != "" && (err != nil || u.Scheme != "https" || u.Host == "") {
			return nil, fmt.Errorf("validation: %s must be an https address", flag)
		}
	}
	if in.URL == "" {
		return nil, fmt.Errorf("validation: --url is required: the address where players download this version")
	}
	if in.MarketplaceID != "" && !appleNumber.MatchString(in.MarketplaceID) {
		return nil, fmt.Errorf("validation: --marketplace-id must be the Apple ID of the app, a number from App Store Connect")
	}
	if in.MarketplaceID != "" && in.Size <= 0 {
		return nil, fmt.Errorf("validation: AltStore PAL needs --size: the bytes of one file in the folder variant of Apple's package")
	}
	app, size, err := readIOSApp(in.IPA)
	if err != nil {
		return nil, err
	}
	if in.Size > 0 {
		size = in.Size
	}

	source := map[string]any{}
	raw, err := os.ReadFile(in.Source)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("validation: %w", err)
	default:
		reader := json.NewDecoder(bytes.NewReader(raw))
		reader.UseNumber() // Numbers that this command does not know stay as they are.
		if err := reader.Decode(&source); err != nil || source == nil {
			return nil, fmt.Errorf("validation: %s is not a source file", in.Source)
		}
	}
	apps, ok := source["apps"].([]any)
	if !ok && source["apps"] != nil {
		return nil, fmt.Errorf("validation: %s is not a source file: apps is no list", in.Source)
	}
	var entry map[string]any
	for _, a := range apps {
		if m, _ := a.(map[string]any); m != nil && m["bundleIdentifier"] == app.id {
			entry = m
		}
	}
	if entry == nil {
		if in.Developer == "" || in.Description == "" || in.Icon == "" {
			return nil, fmt.Errorf("validation: %s is new in the source. It needs --developer, --description and --icon", app.id)
		}
		entry = map[string]any{"name": app.name, "bundleIdentifier": app.id, "category": "games"}
		apps = append(apps, entry)
	}
	if source["name"] == nil && in.Name == "" {
		in.Name = in.Developer
	}
	put(source, "name", in.Name)
	if source["name"] == nil {
		return nil, fmt.Errorf("validation: a new source needs --name")
	}
	put(entry, "developerName", in.Developer)
	put(entry, "localizedDescription", in.Description)
	put(entry, "iconURL", in.Icon)
	put(entry, "category", in.Category)
	put(entry, "marketplaceID", in.MarketplaceID)
	entry["appPermissions"] = map[string]any{"entitlements": app.entitlements, "privacy": app.privacy}

	version := map[string]any{
		"version": app.version, "buildVersion": app.build, "date": time.Now().UTC().Format(time.RFC3339),
		"downloadURL": in.URL, "size": size,
	}
	put(version, "localizedDescription", in.Notes)
	put(version, "minOSVersion", app.minimum)
	// The first version in the list is the newest one.
	old, _ := entry["versions"].([]any)
	list := []any{version}
	for _, v := range old {
		if m, _ := v.(map[string]any); m == nil || m["version"] != app.version || m["buildVersion"] != app.build {
			list = append(list, v)
		}
	}
	entry["versions"], source["apps"] = list, apps

	res := &AltStoreResult{Source: in.Source, App: app.id, Version: app.version, Build: app.build, Versions: len(list),
		Entitlements: app.entitlements, Privacy: app.privacy, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	var out bytes.Buffer
	writer := json.NewEncoder(&out)
	writer.SetEscapeHTML(false)
	writer.SetIndent("", "  ")
	if err := writer.Encode(source); err != nil {
		return nil, err
	}
	temp := in.Source + ".new"
	if err := os.WriteFile(temp, out.Bytes(), 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(temp, in.Source); err != nil {
		_ = os.Remove(temp)
		return nil, err
	}
	return res, nil
}

func put(m map[string]any, key, value string) {
	if value != "" {
		m[key] = value
	}
}

// readIOSApp reads what a source file says about an app. AltStore refuses an app that asks for more than its source says.
func readIOSApp(file string) (*iosApp, int64, error) {
	if !strings.EqualFold(filepath.Ext(file), ".ipa") {
		return nil, 0, fmt.Errorf("validation: %s must be an .ipa", file)
	}
	archive, err := zip.OpenReader(file)
	if err != nil {
		return nil, 0, fmt.Errorf("validation: %s is not an .ipa: %w", file, err)
	}
	defer archive.Close()
	files := map[string]*zip.File{}
	for _, f := range archive.File {
		files[f.Name] = f
	}
	app := &iosApp{privacy: map[string]string{}}
	entitlements := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		main, _ := path.Match("Payload/*.app/Info.plist", name)
		plugin, _ := path.Match("Payload/*.app/PlugIns/*.appex/Info.plist", name)
		extension, _ := path.Match("Payload/*.app/Extensions/*.appex/Info.plist", name)
		if !main && !plugin && !extension {
			continue
		}
		raw, err := unzip(files[name], 1<<20)
		if err != nil {
			return nil, 0, err
		}
		info := map[string]any{}
		if _, err := plist.Unmarshal(raw, &info); err != nil {
			return nil, 0, fmt.Errorf("validation: %s in %s cannot be read: %w", name, file, err)
		}
		text := func(keys ...string) string {
			for _, key := range keys {
				if s, _ := info[key].(string); s != "" {
					return s
				}
			}
			return ""
		}
		for key := range info {
			if strings.HasSuffix(key, "UsageDescription") && (main || app.privacy[key] == "") {
				app.privacy[key] = text(key)
			}
		}
		if main {
			app.name, app.id = text("CFBundleDisplayName", "CFBundleName"), text("CFBundleIdentifier")
			app.version, app.build = text("CFBundleShortVersionString"), text("CFBundleVersion")
			app.minimum = text("MinimumOSVersion")
		}
		program := files[path.Join(path.Dir(name), text("CFBundleExecutable"))]
		if program == nil {
			return nil, 0, fmt.Errorf("validation: %s has no program for %s", file, name)
		}
		if raw, err = unzip(program, 2<<30); err != nil {
			return nil, 0, err
		}
		for _, key := range signedEntitlements(raw) {
			// AltStore wants these two left out, because every app has them.
			if key != "com.apple.developer.team-identifier" && key != "application-identifier" {
				entitlements[key] = true
			}
		}
	}
	if app.id == "" || app.name == "" || app.version == "" || app.build == "" {
		return nil, 0, fmt.Errorf("validation: %s has no app with a name, an id and a version", file)
	}
	app.entitlements = slices.AppendSeq([]string{}, maps.Keys(entitlements))
	slices.Sort(app.entitlements)
	info, err := os.Stat(file)
	if err != nil {
		return nil, 0, err
	}
	return app, info.Size(), nil
}

func unzip(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("validation: %s is too large", f.Name)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, limit))
}

// signedEntitlements finds the entitlements in the signature of a program: a mark, the length, and a property list.
func signedEntitlements(program []byte) []string {
	mark := []byte{0xfa, 0xde, 0x71, 0x71}
	keys := []string{}
	for {
		i := bytes.Index(program, mark)
		if i < 0 || len(program) < i+8 {
			return keys
		}
		length := int(binary.BigEndian.Uint32(program[i+4:]))
		if length > 8 && length <= len(program)-i {
			found := map[string]any{}
			if _, err := plist.Unmarshal(program[i+8:i+length], &found); err == nil {
				keys = slices.AppendSeq(keys, maps.Keys(found))
			}
		}
		program = program[i+4:]
	}
}
