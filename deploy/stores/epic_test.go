package stores

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEpic(t *testing.T) {
	tool, args := fakeTool(t)
	dir := filepath.Join(t.TempDir(), "my build")
	_ = os.MkdirAll(filepath.Join(dir, "bin"), 0o700)
	_ = os.WriteFile(filepath.Join(dir, "bin", "game.exe"), []byte("x"), 0o600)
	var said bytes.Buffer
	in := EpicInput{Dir: dir, Organization: "o-1", Product: "p1", Artifact: "a1", Version: "1.2.0-windows", Launch: "bin/game.exe",
		LaunchArgs: "--store epic", Tool: tool, DryRun: true, Progress: &said}
	want := []string{"-mode=UploadBinary", "-OrganizationId=o-1", "-ProductId=p1", "-ArtifactId=a1", "-ClientId=c1",
		"-ClientSecretEnvVar=BLAZIUM_EPIC_CLIENT_SECRET", "-BuildRoot=" + filepath.ToSlash(dir), "-BuildVersion=1.2.0-windows",
		"-AppLaunch=bin/game.exe", "-AppArgs=--store epic"}
	if res, err := Epic(context.Background(), in); err != nil || !res.DryRun || args() != nil {
		t.Fatal(res, err)
	}
	in.DryRun = false
	if _, err := Epic(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "validation: set ") {
		t.Fatal(err)
	}
	in.ClientID, in.Secret = "c1", "very-secret"
	if _, err := Epic(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	got := args()
	if len(got) != len(want)+1 || !slices.Equal(got[:len(want)], want) {
		t.Fatalf("%q", got)
	}
	cloud, ok := strings.CutPrefix(got[len(want)], "-CloudDir=")
	if _, err := os.Stat(cloud); !ok || !os.IsNotExist(err) {
		t.Fatal("the folder for temporary files is still there", cloud)
	}
	t.Setenv("FAKE_STORE_FAIL", "1")
	if _, err := Epic(context.Background(), in); err == nil || strings.Contains(err.Error()+said.String(), "very-secret") {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*EpicInput){
		"id":      func(in *EpicInput) { in.Product = "--help" },
		"version": func(in *EpicInput) { in.Version = "1 2" },
		"launch":  func(in *EpicInput) { in.Launch = "../game.exe" },
		"missing": func(in *EpicInput) { in.Launch = "other.exe" },
		"quotes":  func(in *EpicInput) { in.LaunchArgs = `" -mode=DeleteBinary` },
	} {
		bad := in
		change(&bad)
		if _, err := Epic(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
