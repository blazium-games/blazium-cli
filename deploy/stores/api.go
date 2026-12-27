package stores

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// UploadResult is what was, or would be, sent to a store.
type UploadResult struct {
	Store     string `json:"store"`
	App       string `json:"app"`
	File      string `json:"file"`
	Bytes     int64  `json:"bytes"`
	Version   string `json:"version,omitempty"`
	Build     string `json:"build,omitempty"`
	ID        string `json:"id,omitempty"`
	State     string `json:"state,omitempty"`
	Submitted bool   `json:"submitted"`
	Next      string `json:"next,omitempty"`
	Answer    any    `json:"answer,omitempty"`
	DryRun    bool   `json:"dry_run"`
}

// httpError is a clear refusal: the server got the request and answered.
type httpError struct {
	status int
	text   string
}

func (e *httpError) Error() string { return e.text }

// unclear reports whether a failed last step may have worked on the server.
func unclear(err error) bool {
	var refused *httpError
	return !errors.As(err, &refused) || refused.status >= 500
}

// hideIn takes secrets out of the text that a server sent back.
func hideIn(err error, secrets ...string) error {
	var refused *httpError
	if !errors.As(err, &refused) {
		return err
	}
	return &httpError{refused.status, hideAll(refused.text, secrets)}
}

func readAnswer(resp *http.Response, answer any) error {
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		text := strings.Join(strings.Fields(string(body)), " ")
		return &httpError{resp.StatusCode, fmt.Sprintf("HTTP %d: %.2000s", resp.StatusCode, text)}
	}
	if err != nil || answer == nil || len(bytes.TrimSpace(body)) == 0 {
		return err
	}
	return json.Unmarshal(body, answer)
}

// storeAPI talks to the JSON API of one store.
type storeAPI struct {
	base   string
	header func() (http.Header, error) // Called for each request, so a token can be renewed.
}

var storeHTTP = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func bearer(token string, more ...string) func() (http.Header, error) {
	return func() (http.Header, error) {
		h := http.Header{"Authorization": {"Bearer " + token}}
		for i := 0; i+1 < len(more); i += 2 {
			h.Set(more[i], more[i+1])
		}
		return h, nil
	}
}

// call sends JSON and reads JSON. It returns the headers of the answer.
func (a *storeAPI) call(ctx context.Context, method, path string, body, answer any, more ...string) (http.Header, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	header, err := a.header()
	if err != nil {
		return nil, err
	}
	if body != nil || method == http.MethodPost {
		header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(more); i += 2 {
		header.Set(more[i], more[i+1])
	}
	return send(ctx, method, a.base+path, reader, -1, header, answer)
}

// send makes one request. Its errors never hold the address, because upload addresses are signed.
func send(ctx context.Context, method, address string, body io.Reader, size int64, header http.Header, answer any) (http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return nil, fmt.Errorf("the store sent an address that cannot be used")
	}
	if size >= 0 {
		req.ContentLength = size
	}
	req.Header = header
	if host := header.Get("Host"); host != "" {
		req.Host = host
		header.Del("Host")
	}
	resp, err := storeHTTP.Do(req)
	if err != nil {
		var hidden *url.Error
		if errors.As(err, &hidden) {
			err = hidden.Err
		}
		return nil, err
	}
	defer resp.Body.Close()
	return resp.Header, readAnswer(resp, answer)
}

// sameScheme keeps an upload on https when the API is on https.
func sameScheme(address, base string) bool {
	a, err := url.Parse(address)
	b, _ := url.Parse(base)
	return err == nil && a.Host != "" && a.Scheme == b.Scheme
}

// secretText returns a secret, or the content of the file that it names.
func secretText(value, prefix, name string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("validation: set %s to the key, or to the path of its file", name)
	}
	if strings.HasPrefix(value, prefix) {
		return value, nil
	}
	raw, err := os.ReadFile(value)
	if err != nil {
		// A key that was pasted incompletely must not end up in the output.
		return "", fmt.Errorf("validation: the file in %s cannot be read", name)
	}
	return strings.TrimSpace(string(raw)), nil
}

func parseKey[K crypto.Signer](text string) (K, error) {
	var none K
	// Some CI systems keep a key in one line, with \n in it.
	block, _ := pem.Decode([]byte(strings.ReplaceAll(text, `\n`, "\n")))
	if block == nil {
		return none, fmt.Errorf("it is not a PEM key")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		if key, err = x509.ParsePKCS1PrivateKey(block.Bytes); err != nil {
			return none, fmt.Errorf("it is not a private key")
		}
	}
	signer, ok := key.(K)
	if !ok {
		return none, fmt.Errorf("it is a key of the wrong type")
	}
	return signer, nil
}

// signToken makes a JSON Web Token.
func signToken(key crypto.Signer, alg, keyID string, claims map[string]any) (string, error) {
	head := map[string]string{"alg": alg, "typ": "JWT"}
	if keyID != "" {
		head["kid"] = keyID
	}
	header, _ := json.Marshal(head)
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	text := encode(header) + "." + encode(payload)
	sum := sha256.Sum256([]byte(text))
	var signature []byte
	switch alg {
	case "ES256":
		private, ok := key.(*ecdsa.PrivateKey)
		if !ok || private.Curve.Params().BitSize != 256 {
			return "", fmt.Errorf("the key is not a P-256 key")
		}
		r, s, err := ecdsa.Sign(rand.Reader, private, sum[:])
		if err != nil {
			return "", err
		}
		signature = make([]byte, 64)
		r.FillBytes(signature[:32])
		s.FillBytes(signature[32:])
	case "PS256":
		signature, err = key.Sign(rand.Reader, sum[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256})
	default:
		signature, err = key.Sign(rand.Reader, sum[:], crypto.SHA256)
	}
	if err != nil {
		return "", err
	}
	return text + "." + encode(signature), nil
}

// checkPackage opens an APK or AAB and returns its size.
func checkPackage(path string, kinds ...string) (int64, error) {
	kind := ""
	if i := strings.LastIndex(path, "."); i >= 0 {
		kind = strings.ToLower(path[i:])
	}
	if !slices.Contains(kinds, kind) {
		return 0, fmt.Errorf("validation: %s must be a file of the type %s", path, strings.Join(kinds, " or "))
	}
	if kind == ".aab" {
		return checkBundle(path)
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		return 0, fmt.Errorf("validation: %s is not an APK: %w", path, err)
	}
	defer archive.Close()
	if !slices.ContainsFunc(archive.File, func(f *zip.File) bool { return f.Name == "AndroidManifest.xml" }) {
		return 0, fmt.Errorf("validation: %s is not an APK", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
