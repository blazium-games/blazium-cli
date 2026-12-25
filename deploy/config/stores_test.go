package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreSettings(t *testing.T) {
	t.Setenv("TEST_META_SECRET", "secret-one")
	t.Setenv("BLAZIUM_SIDEQUEST_WEBHOOK", "https://sdq.st/release-webhook/secret-two")
	t.Setenv("BLAZIUM_GOOGLE_PLAY_SERVICE_ACCOUNT", "secret-three")
	path := filepath.Join(t.TempDir(), "blazium-deploy.yml")
	text := "google_play:\n  package: com.example.game\n  track: beta\nmeta:\n  app_id: \"12\"\n  app_secret: ${TEST_META_SECRET}\npoki:\n  game: abc\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Stores
	if s.GooglePlay.Package != "com.example.game" || s.GooglePlay.Track != "beta" || s.GooglePlay.ServiceAccount != "secret-three" ||
		s.Meta.AppID != "12" || s.Meta.AppSecret != "secret-one" || s.Poki.Game != "abc" || !strings.HasSuffix(s.SideQuest.Webhook, "secret-two") {
		t.Fatalf("%+v", s)
	}
	if shown := fmt.Sprint(cfg.Redacted()); strings.Contains(shown, "secret-") {
		t.Fatal(shown)
	}
	if FromEnv().Stores.GooglePlay.ServiceAccount != "secret-three" {
		t.Fatal("a project without a file does not read the environment")
	}
}
