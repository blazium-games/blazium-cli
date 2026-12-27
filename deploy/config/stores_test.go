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
	secrets := map[string]*string{}
	env := func(name string, get func(*Config) *string) {
		t.Setenv(name, "secret-"+name)
		secrets[name] = get(FromEnv())
	}
	env("BLAZIUM_APP_STORE_KEY", func(c *Config) *string { return &c.Stores.AppStore.Key })
	env("BLAZIUM_GALAXY_STORE_KEY", func(c *Config) *string { return &c.Stores.Galaxy.Key })
	env("BLAZIUM_APPGALLERY_SERVICE_ACCOUNT", func(c *Config) *string { return &c.Stores.AppGallery.ServiceAccount })
	env("BLAZIUM_EPIC_CLIENT_SECRET", func(c *Config) *string { return &c.Stores.Epic.ClientSecret })
	env("BLAZIUM_GOG_PASSWORD", func(c *Config) *string { return &c.Stores.GOG.Password })
	env("BLAZIUM_GOG_BRANCH_PASSWORD", func(c *Config) *string { return &c.Stores.GOG.BranchPassword })
	env("BLAZIUM_AMAZON_CLIENT_SECRET", func(c *Config) *string { return &c.Stores.Amazon.ClientSecret })
	env("BLAZIUM_NEXUS_API_KEY", func(c *Config) *string { return &c.Stores.Nexus.Key })
	env("BLAZIUM_STOVE_USER", func(c *Config) *string { return &c.Stores.Stove.User })
	env("BLAZIUM_STOVE_PASSWORD", func(c *Config) *string { return &c.Stores.Stove.Password })
	env("BLAZIUM_STOVE_CALLER_DETAIL", func(c *Config) *string { return &c.Stores.Stove.CallerDetail })
	env("BLAZIUM_APTOIDE_API_KEY", func(c *Config) *string { return &c.Stores.Aptoide.Key })
	env("BLAZIUM_SNAPCRAFT_CREDENTIALS", func(c *Config) *string { return &c.Stores.Snap.Credentials })
	env("BLAZIUM_XBOX_CLIENT_SECRET", func(c *Config) *string { return &c.Stores.Xbox.ClientSecret })
	env("BLAZIUM_GUMROAD_TOKEN", func(c *Config) *string { return &c.Stores.Gumroad.Token })
	env("BLAZIUM_FOURTHWALL_USERNAME", func(c *Config) *string { return &c.Stores.Fourthwall.Username })
	env("BLAZIUM_FOURTHWALL_PASSWORD", func(c *Config) *string { return &c.Stores.Fourthwall.Password })
	env("BLAZIUM_INDIEGALA_EMAIL", func(c *Config) *string { return &c.Stores.IndieGala.Email })
	env("BLAZIUM_INDIEGALA_TOKEN", func(c *Config) *string { return &c.Stores.IndieGala.Token })
	env("BLAZIUM_GAMEJOLT_TOKEN", func(c *Config) *string { return &c.Stores.GameJolt.Token })
	env("BLAZIUM_VIVERSE_EMAIL", func(c *Config) *string { return &c.Stores.Viverse.Email })
	env("BLAZIUM_VIVERSE_PASSWORD", func(c *Config) *string { return &c.Stores.Viverse.Password })
	env("BLAZIUM_REDDIT_TOKEN", func(c *Config) *string { return &c.Stores.Reddit.Token })
	env("BLAZIUM_FACEBOOK_TOKEN", func(c *Config) *string { return &c.Stores.Facebook.Token })
	env("BLAZIUM_TELEGRAM_BOT_TOKEN", func(c *Config) *string { return &c.Stores.Telegram.Token })
	env("BLAZIUM_LINE_CHANNEL_SECRET", func(c *Config) *string { return &c.Stores.Line.ChannelSecret })
	env("BLAZIUM_WECHAT_KEY", func(c *Config) *string { return &c.Stores.WeChat.Key })
	env("BLAZIUM_DOUYIN_TOKEN", func(c *Config) *string { return &c.Stores.Douyin.Token })
	env("BLAZIUM_TIKTOK_EMAIL", func(c *Config) *string { return &c.Stores.TikTok.Email })
	env("BLAZIUM_TIKTOK_PASSWORD", func(c *Config) *string { return &c.Stores.TikTok.Password })
	env("BLAZIUM_MEITUAN_APP_SECRET", func(c *Config) *string { return &c.Stores.Meituan.AppSecret })
	env("BLAZIUM_ALIPAY_IDENTITY_KEY", func(c *Config) *string { return &c.Stores.Alipay.IdentityKey })
	env("BLAZIUM_BILIBILI_TOKEN", func(c *Config) *string { return &c.Stores.Bilibili.Token })
	env("BLAZIUM_ZALO_TOKEN", func(c *Config) *string { return &c.Stores.Zalo.Token })
	env("BLAZIUM_OPPO_CLIENT_SECRET", func(c *Config) *string { return &c.Stores.Oppo.ClientSecret })
	for name, got := range secrets {
		if *got != "secret-"+name {
			t.Errorf("%s is not read", name)
		}
	}
	if shown := fmt.Sprint(FromEnv().Redacted()); strings.Contains(shown, "secret-") {
		t.Fatal(shown)
	}
	if FromEnv().Stores.GooglePlay.ServiceAccount != "secret-three" {
		t.Fatal("a project without a file does not read the environment")
	}
}
