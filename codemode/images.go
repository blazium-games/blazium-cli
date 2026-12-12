package codemode

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
)

const (
	MaxStoredImages  = 128
	MaxImagesPerCall = 8
)

// StoredImage keeps binary image payloads out of JS/LLM text buffers while allowing
// them to be emitted as native MCP ImageContent blocks.
type StoredImage struct {
	ID         string `json:"id"`
	MimeType   string `json:"mime_type"`
	DataBase64 string `json:"-"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	ByteLength int    `json:"byte_length"`
}

// MCPImageContent matches the MCP ContentBlock image wire format.
type MCPImageContent struct {
	Type     string `json:"type"`
	Data     string `json:"data"`
	MimeType string `json:"mimeType"`
}

// ImageStore is a bounded, thread-safe store of redacted image handles.
type ImageStore struct {
	mu    sync.RWMutex
	order []string
	items map[string]StoredImage
	seq   uint64
}

// NewImageStore constructs an empty ImageStore.
func NewImageStore() *ImageStore {
	return &ImageStore{
		items: make(map[string]StoredImage),
	}
}

// Put stores base64 image data and returns its lightweight handle summary.
func (s *ImageStore) Put(mimeType, dataBase64 string, width, height int) StoredImage {
	if mimeType == "" {
		mimeType = "image/png"
	}
	rawLen := base64.StdEncoding.DecodedLen(len(dataBase64))
	if decoded, err := base64.StdEncoding.DecodeString(dataBase64); err == nil {
		rawLen = len(decoded)
	}
	sum := sha256.Sum256([]byte(mimeType + ":" + dataBase64))
	shortHash := hex.EncodeToString(sum[:6])

	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	id := fmt.Sprintf("img_%d_%s", s.seq, shortHash)
	img := StoredImage{
		ID:         id,
		MimeType:   mimeType,
		DataBase64: dataBase64,
		Width:      width,
		Height:     height,
		ByteLength: rawLen,
	}
	s.items[id] = img
	s.order = append(s.order, id)
	for len(s.order) > MaxStoredImages {
		evict := s.order[0]
		s.order = s.order[1:]
		delete(s.items, evict)
	}
	return img
}

// Get returns a stored image by handle ID.
func (s *ImageStore) Get(id string) (StoredImage, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	img, ok := s.items[id]
	return img, ok
}

// List returns metadata for all currently retained images.
func (s *ImageStore) List() []StoredImage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]StoredImage, 0, len(s.order))
	for _, id := range s.order {
		if img, ok := s.items[id]; ok {
			out = append(out, img)
		}
	}
	return out
}

// RedactValue walks an arbitrary decoded JSON value, moves inline base64 image fields
// into ImageStore, and appends captured image handles to attached (capped at MaxImagesPerCall).
func (s *ImageStore) RedactValue(val any, attached *[]StoredImage) any {
	switch v := val.(type) {
	case map[string]any:
		// Detect MCP image content block {type: "image", data: "...", mimeType: "..."}
		if t, _ := v["type"].(string); t == "image" {
			if data, ok := v["data"].(string); ok && len(data) > 64 {
				mime, _ := v["mimeType"].(string)
				if mime == "" {
					mime, _ = v["mime_type"].(string)
				}
				img := s.Put(mime, data, asInt(v["width"]), asInt(v["height"]))
				appendAttached(attached, img)
				return imageHandleMap(img)
			}
		}
		out := make(map[string]any, len(v))
		mimeHint, _ := v["mime_type"].(string)
		if mimeHint == "" {
			mimeHint, _ = v["mimeType"].(string)
		}
		w := asInt(v["width"])
		h := asInt(v["height"])

		for k, item := range v {
			kl := strings.ToLower(k)
			if str, ok := item.(string); ok && isLikelyBase64ImageKey(kl, str) {
				mime := mimeHint
				if mime == "" {
					mime = sniffImageMime(str)
				}
				data := stripDataURI(str)
				img := s.Put(mime, data, w, h)
				appendAttached(attached, img)
				out[k] = imageHandleMap(img)
				continue
			}
			out[k] = s.RedactValue(item, attached)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = s.RedactValue(item, attached)
		}
		return out
	default:
		return val
	}
}

func appendAttached(attached *[]StoredImage, img StoredImage) {
	if attached == nil || len(*attached) >= MaxImagesPerCall {
		return
	}
	for _, existing := range *attached {
		if existing.ID == img.ID {
			return
		}
	}
	*attached = append(*attached, img)
}

func imageHandleMap(img StoredImage) map[string]any {
	m := map[string]any{
		"__blazium_image_id": img.ID,
		"mime_type":          img.MimeType,
		"byte_length":        img.ByteLength,
	}
	if img.Width > 0 {
		m["width"] = img.Width
	}
	if img.Height > 0 {
		m["height"] = img.Height
	}
	return m
}

func isLikelyBase64ImageKey(keyLower, val string) bool {
	if len(val) < 128 {
		return false
	}
	if strings.HasPrefix(val, "data:image/") {
		return true
	}
	switch keyLower {
	case "image_base64", "png_base64", "jpeg_base64", "webp_base64", "screenshot_base64", "base64_image", "image_data":
		return true
	}
	return false
}

func stripDataURI(s string) string {
	if strings.HasPrefix(s, "data:") {
		if idx := strings.Index(s, ","); idx >= 0 {
			return s[idx+1:]
		}
	}
	return s
}

func sniffImageMime(s string) string {
	if strings.HasPrefix(s, "data:image/jpeg") {
		return "image/jpeg"
	}
	if strings.HasPrefix(s, "data:image/webp") {
		return "image/webp"
	}
	if strings.HasPrefix(s, "/9j/") {
		return "image/jpeg"
	}
	if strings.HasPrefix(s, "UklGR") {
		return "image/webp"
	}
	return "image/png"
}

func asInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}
