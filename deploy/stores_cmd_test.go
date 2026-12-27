package deploy

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestNewStoreCommands(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{
		"index.html": "x", "game.js": "x", "devvit.json": "{}", "app-config.json": "{}",
		"game.json": `{"appId":"biligame01","version":"1.2.0"}`, "project.config.json": `{"appid":"app1"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files := t.TempDir()
	archive := func(name string, entries ...string) string {
		path := filepath.Join(files, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		w := zip.NewWriter(f)
		for _, entry := range entries {
			_, _ = w.Create(entry)
		}
		_ = w.Close()
		_ = f.Close()
		return path
	}
	web := archive("web.zip", "index.html", "fbapp-config.json")
	config := filepath.Join(files, "blazium-deploy.yml")
	// The ids come from the file, and no secret is set.
	text := `
xbox: {product: 9NBLGGH4R315}
gumroad: {product: game}
fourthwall: {product: p-1}
game_jolt: {game: "1", package: "2"}
viverse: {app_id: app1}
facebook_instant: {app_id: "123"}
line: {liff_id: 1234567890-AbcdEfgh}
wechat: {app_id: app1}
douyin: {app_id: app1}
tiktok: {client_key: app1}
meituan: {app_id: app1}
alipay: {app_id: app1}
bilibili: {user: "42"}
zalo: {app_id: "123"}
oppo: {package: com.example.game}
`
	if err := os.WriteFile(config, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"snap", "upload", archive("game.snap", "x")},
		{"xbox", "upload", archive("game.msixvc", "x"), "--branch", "Main"},
		{"gumroad", "upload", dir},
		{"fourthwall", "upload", web},
		{"indiegala", "upload", dir},
		{"game-jolt", "upload", web, "--version", "1.2.0"},
		{"viverse", "upload", dir},
		{"reddit", "upload", dir},
		{"facebook-instant", "upload", web},
		{"telegram", "set-url", "https://games.example/"},
		{"line", "set-url", "https://games.example/"},
		{"wechat", "upload", dir, "--version", "1.2.0", "--notes", "New"},
		{"douyin", "upload", dir, "--version", "1.2.0", "--notes", "New"},
		{"tiktok", "upload", dir, "--notes", "New"},
		{"meituan", "upload", dir, "--notes", "New"},
		{"alipay", "upload", dir, "--version", "1.2.0"},
		{"bilibili", "upload", dir, "--notes", "New"},
		{"zalo", "upload", dir, "--notes", "New"},
		{"oppo", "upload", archive("game.apk", "AndroidManifest.xml", "classes.dex")},
	} {
		format := "json"
		cmd := NewCommand(Options{Format: &format})
		cmd.SetArgs(append(args, "--dry-run", "--config", config))
		if err := cmd.Execute(); err != nil {
			t.Errorf("%s: %v", args[0], err)
		}
	}
}

// Every command that sends something to a store can show its plan first.
func TestStoreCommandsHaveADryRun(t *testing.T) {
	var walk func(*cobra.Command)
	count := 0
	walk = func(cmd *cobra.Command) {
		for _, sub := range cmd.Commands() {
			walk(sub)
		}
		switch strings.Fields(cmd.Use)[0] {
		case "upload", "set-url", "push", "notify":
			count++
			if cmd.Flags().Lookup("dry-run") == nil {
				t.Errorf("%s has no --dry-run", cmd.CommandPath())
			}
		}
	}
	walk(NewCommand(Options{}))
	if count != 36 {
		t.Errorf("%d commands", count)
	}
}
