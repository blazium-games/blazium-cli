package stores

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	nexusAPI  = "https://api.nexusmods.com/v3"
	nexusWait = 2 * time.Second
	nexusID   = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
)

// NexusInput describes a new version of a file that is already on a Nexus Mods page.
type NexusInput struct {
	File        string
	FileID      string // Id of the file on the mod page, not of the mod.
	Key         string // Personal API key. Secret.
	Version     string
	Name        string // Empty: the name of the file.
	Description string
	Category    string
	Archive     bool // Archive the version that this one replaces.
	ModVersion  bool // Set the version of the mod page too.
	DryRun      bool
}

type nexusPart struct {
	Number int    `xml:"PartNumber"`
	ETag   string `xml:"ETag"`
}

type nexusUpload struct {
	Data struct {
		ID       string   `json:"id"`
		State    string   `json:"state"`
		PartSize int64    `json:"part_size_bytes"`
		Parts    []string `json:"part_presigned_urls"`
		Complete string   `json:"complete_presigned_url"`
	} `json:"data"`
}

// Nexus adds a version to a file on Nexus Mods. The version is public at once when the mod page is public.
func Nexus(ctx context.Context, in NexusInput) (*UploadResult, error) {
	if !nexusID.MatchString(in.FileID) {
		return nil, fmt.Errorf("validation: --file-id must be the id of the file, from the Files tab of the mod page with Advanced switched on")
	}
	if in.Version = strings.TrimSpace(in.Version); in.Version == "" {
		return nil, fmt.Errorf("validation: --version is required")
	}
	if in.Category == "" {
		in.Category = "main"
	}
	if !slices.Contains([]string{"main", "optional", "miscellaneous"}, in.Category) {
		return nil, fmt.Errorf("validation: --category must be main, optional or miscellaneous")
	}
	if utf8.RuneCountInString(in.Description) > 255 {
		return nil, fmt.Errorf("validation: --description can have 255 characters")
	}
	if !slices.Contains([]string{".zip", ".7z", ".rar"}, strings.ToLower(filepath.Ext(in.File))) {
		return nil, fmt.Errorf("validation: %s must be a .zip, .7z or .rar archive", in.File)
	}
	info, err := os.Stat(in.File)
	if err != nil {
		return nil, fmt.Errorf("validation: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, fmt.Errorf("validation: %s is empty or not a file", in.File)
	}
	if in.Name == "" {
		in.Name = filepath.Base(in.File)
	}
	res := &UploadResult{Store: "nexus-mods", App: in.FileID, File: in.File, Bytes: info.Size(), Version: in.Version, DryRun: in.DryRun}
	if in.DryRun {
		return res, nil
	}
	key := strings.TrimSpace(in.Key)
	if key == "" {
		return nil, fmt.Errorf("validation: set BLAZIUM_NEXUS_API_KEY to your personal API key from Nexus Mods")
	}
	api := &storeAPI{base: nexusAPI, header: func() (http.Header, error) {
		return http.Header{"Apikey": {key}, "User-Agent": {"blazium-cli"}}, nil
	}}

	var up nexusUpload
	if _, err := api.call(ctx, http.MethodPost, "/uploads/multipart", map[string]any{
		"filename": filepath.Base(in.File), "size_bytes": info.Size(),
	}, &up); err != nil {
		return nil, fmt.Errorf("start the upload: %w", err)
	}
	if err := nexusSend(ctx, in.File, info.Size(), &up); err != nil {
		return nil, err
	}
	path := "/uploads/" + up.Data.ID
	if _, err := api.call(ctx, http.MethodPost, path+"/finalise", nil, nil); err != nil {
		return nil, fmt.Errorf("finish the upload: %w", err)
	}
	for try := 0; ; try++ {
		var now nexusUpload
		if _, err := api.call(ctx, http.MethodGet, path, nil, &now); err != nil && !unclear(err) {
			return nil, fmt.Errorf("wait for the upload: %w", err)
		}
		if now.Data.State == "available" {
			break
		}
		if try == 60 {
			return nil, fmt.Errorf("timeout: Nexus Mods is still working on the upload. No version was added")
		}
		if err := pause(ctx, min(nexusWait<<min(try, 4), 30*time.Second)); err != nil {
			return nil, err
		}
	}

	body := map[string]any{
		"upload_id": up.Data.ID, "name": in.Name, "version": in.Version, "file_category": in.Category,
		"archive_existing_file": in.Archive, "update_mod_version": in.ModVersion,
	}
	if in.Description != "" {
		body["description"] = in.Description
	}
	var made struct {
		Data struct {
			Version struct {
				ID string `json:"id"`
			} `json:"version"`
		} `json:"data"`
	}
	if _, err := api.call(ctx, http.MethodPost, "/mod-files/"+in.FileID+"/versions", body, &made); err != nil {
		if unclear(err) {
			return nil, fmt.Errorf("outcome_unknown: the version may be on Nexus Mods. Look at the Files tab before you try again: %w", err)
		}
		return nil, fmt.Errorf("add the version: %w", err)
	}
	res.ID, res.Submitted = made.Data.Version.ID, true
	return res, nil
}

// nexusSend sends the parts of the file to the signed addresses and joins them.
func nexusSend(ctx context.Context, path string, size int64, up *nexusUpload) error {
	d := &up.Data
	if !nexusID.MatchString(d.ID) || d.PartSize <= 0 || int64(len(d.Parts)) != (size-1)/d.PartSize+1 || !sameScheme(d.Complete, nexusAPI) {
		return fmt.Errorf("Nexus Mods sent an upload that cannot be used")
	}
	data, err := os.Open(path)
	if err != nil {
		return err
	}
	defer data.Close()
	list := struct {
		XMLName xml.Name    `xml:"CompleteMultipartUpload"`
		Parts   []nexusPart `xml:"Part"`
	}{}
	for i, address := range d.Parts {
		if !sameScheme(address, nexusAPI) {
			return fmt.Errorf("Nexus Mods sent an upload part that cannot be used")
		}
		offset := int64(i) * d.PartSize
		length := min(d.PartSize, size-offset)
		var head http.Header
		for try := 0; try < 4; try++ {
			if try > 0 && pause(ctx, playBackoff<<try) != nil {
				break
			}
			head, err = send(ctx, http.MethodPut, address, io.NewSectionReader(data, offset, length), length,
				http.Header{"Content-Type": {"application/octet-stream"}}, nil)
			if err == nil || !unclear(err) {
				break
			}
		}
		if err != nil {
			return fmt.Errorf("upload part %d of %d: %w", i+1, len(d.Parts), err)
		}
		tag := strings.Trim(head.Get("ETag"), `"`)
		if tag == "" {
			return fmt.Errorf("upload part %d of %d: the answer has no ETag", i+1, len(d.Parts))
		}
		list.Parts = append(list.Parts, nexusPart{i + 1, tag})
	}
	raw, err := xml.Marshal(list)
	if err != nil {
		return err
	}
	if _, err := send(ctx, http.MethodPost, d.Complete, strings.NewReader(string(raw)), int64(len(raw)),
		http.Header{"Content-Type": {"application/xml"}}, nil); err != nil {
		return fmt.Errorf("join the parts: %w", err)
	}
	return nil
}
