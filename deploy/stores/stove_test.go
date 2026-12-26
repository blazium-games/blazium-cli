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

	"gopkg.in/yaml.v3"
)

func TestStove(t *testing.T) {
	tool, args := fakeTool(t)
	dir := filepath.Join(t.TempDir(), "my build")
	_ = os.MkdirAll(dir, 0o700)
	_ = os.WriteFile(filepath.Join(dir, "game.exe"), []byte("x"), 0o600)
	var said bytes.Buffer
	in := StoveInput{Dir: dir, Game: "GM-1_IND", Description: "Version 1.2.0", Tool: tool, DryRun: true, Progress: &said}
	if res, err := Stove(context.Background(), in); err != nil || !res.DryRun || args() != nil {
		t.Fatal(res, err)
	}
	in.DryRun = false
	in.User, in.CallerDetail = "studio@example.com", "caller-key"
	if _, err := Stove(context.Background(), in); err == nil || !strings.HasPrefix(err.Error(), "validation: set ") || args() != nil {
		t.Fatal(err)
	}
	in.Password = `very: "secret" $1 #x`
	res, err := Stove(context.Background(), in)
	if err != nil || strings.Contains(fmt.Sprint(res.Command), "secret") || strings.Contains(fmt.Sprint(res.Command), "caller-key") {
		t.Fatal(res, err)
	}
	got := args()
	if len(got) != 11 {
		t.Fatalf("%q", got)
	}
	file := got[7]
	got[7] = "FILE"
	want := []string{"--game-id", "GM-1_IND", "--source", dir, "--description", "Version 1.2.0", "--config", "FILE",
		"--caller-detail", "caller-key", "--hide-progress"}
	if !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	if _, err := os.Stat(filepath.Dir(file)); !os.IsNotExist(err) {
		t.Fatal("the file with the password is still there", file)
	}
	raw, _ := os.ReadFile(os.Getenv("FAKE_STORE_TOOL") + ".config")
	var config struct {
		Credential struct {
			User     string `yaml:"user_id"`
			Password string `yaml:"password"`
		} `yaml:"credential"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil || config.Credential.User != in.User || config.Credential.Password != in.Password {
		t.Fatalf("%v %q", err, raw)
	}
	t.Setenv("FAKE_STORE_FAIL", "1")
	if _, err := Stove(context.Background(), in); err == nil || strings.Contains(err.Error()+said.String(), in.Password) {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*StoveInput){
		"id":    func(in *StoveInput) { in.Game = "--help" },
		"empty": func(in *StoveInput) { in.Description = " " },
		"long":  func(in *StoveInput) { in.Description = strings.Repeat("é", 61) },
		"dir":   func(in *StoveInput) { in.Dir = t.TempDir() },
	} {
		bad := in
		change(&bad)
		if _, err := Stove(context.Background(), bad); err == nil || !strings.HasPrefix(err.Error(), "validation:") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
