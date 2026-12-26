package stores

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGOG(t *testing.T) {
	tool, args := fakeTool(t)
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		_ = os.WriteFile(path, []byte(text), 0o600)
		return path
	}
	project := write("project.json", `{"project":{"baseProductId":"1234567890","clientSecret":"client-hush","versionName":"1.0"}}`)
	var said bytes.Buffer
	in := GOGInput{Project: project, Version: "1.2.0", Branch: "beta", BranchPassword: "branch-hush", Username: "dev-hush", Password: "pass-hush",
		Tool: tool, DryRun: true, Progress: &said}
	res, err := GOG(context.Background(), in)
	if err != nil || args() != nil || strings.Contains(fmt.Sprint(res), "hush") {
		t.Fatal(res, err)
	}
	in.DryRun = false
	res, err = GOG(context.Background(), in)
	want := []string{"build-game", project, "--silent", "--version", "1.2.0", "--branch", "beta", "--branch_password", "branch-hush",
		"--username", "dev-hush", "--password", "pass-hush"}
	if err != nil || !slices.Equal(args(), want) {
		t.Fatal(args(), err)
	}
	t.Setenv("FAKE_STORE_FAIL", "1")
	_, err = GOG(context.Background(), in)
	if err == nil || !strings.Contains(err.Error(), "refused") || strings.Contains(fmt.Sprint(res, err, said.String()), "hush") {
		t.Fatal(err, said.String())
	}
	t.Setenv("FAKE_STORE_FAIL", "")
	plain := GOGInput{Project: write("number.json", "\ufeff"+`{"project":{"baseProductId":1234567890,"versionName":"1.0"}}`), Tool: tool, Progress: &said}
	if _, err = GOG(context.Background(), plain); err != nil || !slices.Equal(args(), []string{"build-game", plain.Project, "--silent"}) {
		t.Fatal(args(), err)
	}
	for name, change := range map[string]func(*GOGInput){
		"missing": func(in *GOGInput) { in.Project = filepath.Join(dir, "none.json") },
		"other":   func(in *GOGInput) { in.Project = write("other.json", `{"name":"x"}`) },
		"version": func(in *GOGInput) { in.Version = "--help" },
		"none": func(in *GOGInput) {
			in.Version, in.Project = "", write("bare.json", `{"project":{"baseProductId":"1"}}`)
		},
		"branch":   func(in *GOGInput) { in.Branch = "--help" },
		"master":   func(in *GOGInput) { in.Branch = "Master" },
		"password": func(in *GOGInput) { in.Password = "" },
	} {
		bad := in
		change(&bad)
		if _, err := GOG(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
