package exporttemplates

import (
	"errors"
	"testing"
)

func TestBundleSHA256(t *testing.T) {
	old := HTTPGet
	defer func() { HTTPGet = old }()
	const catalog = `{"base":{"filename":"a.tpz","checksum":{"256":"aa"}},"mono":{"filename":"b.tpz","checksum":{"256":"bb"}}}`
	const repeated = `{"base":{"filename":"a.tpz","checksum":{"256":"aa"}},"mono":{"filename":"b.tpz","checksum":{"256":"aa"}}}`
	for _, c := range []struct {
		body, file, want string
		err              error
		fails            bool
	}{
		{body: catalog, file: "a.tpz", want: "aa"},
		{body: catalog, file: "b.tpz", want: "bb"},
		{body: catalog, file: "c.tpz"},
		{body: repeated, file: "a.tpz", want: "aa"},
		{body: repeated, file: "b.tpz"},
		{err: errors.New("HTTP 404 Not Found"), file: "a.tpz"},
		{err: errors.New("HTTP 500"), file: "a.tpz", fails: true},
	} {
		HTTPGet = func(string) ([]byte, error) { return []byte(c.body), c.err }
		got, err := bundleSHA256("1.2.3", c.file == "b.tpz", false, c.file)
		if got != c.want || (err != nil) != c.fails {
			t.Errorf("%+v: %q, %v", c, got, err)
		}
	}
}
